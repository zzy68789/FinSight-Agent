package agent

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

// 表格位置、原始口径、方向和证据编号一一对应，不能依赖 map 顺序。
var fields = []struct {
	id, key, label string
	prior          bool
}{
	{"revenue", "OPERATING_REVENUE", "营业收入", false},
	{"revenue", "OPERATING_REVENUE_PRIOR", "营业收入", true},
	{"profit", "NET_PROFIT", "归母净利润", false},
	{"profit", "NET_PROFIT_PRIOR", "归母净利润", true},
	{"cash", "OPERATING_CASH_FLOW", "经营活动产生的现金流量净额", false},
	{"cash", "OPERATING_CASH_FLOW_PRIOR", "经营活动产生的现金流量净额", true},
	{"cost", "OPERATING_COST", "营业成本", false},
	{"equity", "BEGINNING_EQUITY", "期初归母权益", true},
	{"equity", "ENDING_EQUITY", "期末归母权益", false},
	{"assets", "TOTAL_ASSETS", "资产总计", false},
	{"liabilities", "TOTAL_LIABILITIES", "负债合计", false},
	{"totalRevenue", "TOTAL_REVENUE", "营业总收入", false},
}

// annualEvidence 以固定顺序展开年度字段，使用同一原件的比较列并换算成元。
func annualEvidence(f *filing.Statement) []Evidence {
	evidence := make([]Evidence, 0, len(fields))
	for _, v := range fields {
		row := f.Rows[v.id]
		year, raw := f.Year, row.Current
		if v.prior {
			year--
			raw = row.Prior
		}
		evidence = append(evidence, Evidence{
			SourceType: "CNINFO_ANNUAL", SourceName: fmt.Sprintf("%s %d 年年度报告", f.Company, f.Year),
			URL: fmt.Sprintf("%s#page=%d", f.URL, row.Page), Page: row.Page, Period: fmt.Sprintf("%d1231", year),
			Key: v.key, Raw: raw, Normalized: f.Yuan(raw).String(), Confidence: 1, AsOf: f.Published + "T00:00:00",
			Excerpt: fmt.Sprintf("%d 年%s %s %s（合并报表，PDF 第 %d 页，%s 披露）", year, v.label, raw, f.Unit, row.Page, f.Published),
		})
	}
	return evidence
}

func amount(s State, key string) (decimal.Decimal, bool) {
	for _, e := range s.Evidence {
		if e.Key == key && e.Issue == "" {
			d, err := decimal.NewFromString(e.Normalized)
			return d, err == nil
		}
	}
	return decimal.Zero, false
}

// measure 将计算精度与展示精度分开，输入缺失时保留计算口径。
func measure(name, formula, unit string, refs []string, value *decimal.Decimal) Metric {
	m := Metric{Name: name, Formula: formula, Refs: refs, Version: "v1", Status: "MISSING_INPUT", Reason: "缺少输入或分母不适用", Display: "—"}
	if value != nil {
		v := value.Round(2)
		m.Value = &v
		m.Display = v.StringFixed(2) + unit
		m.Status = "OK"
		m.Reason = ""
	}
	return m
}

// 输入统一为元，分母不为正时不生成比率，展示时才保留两位。
func calculate(s State) []Metric {
	if s.ETF {
		return marketMetrics(s)
	}
	m := []Metric{}
	add := func(name, formula string, unit string, op string, ids ...int) {
		refs := []string{}
		values := []decimal.Decimal{}
		for _, i := range ids {
			key := fields[i-1].key
			refs = append(refs, key)
			if v, ok := amount(s, key); ok {
				values = append(values, v)
			}
		}
		var result *decimal.Decimal
		if len(values) == len(ids) {
			n, d := values[0], values[1]
			switch op {
			case "growth":
				n = n.Sub(d)
			case "gross":
				n = d.Sub(n)
			case "roe":
				n = n.Mul(decimal.NewFromInt(2))
				d = d.Add(values[2])
			}
			if d.IsPositive() {
				if unit == "%" {
					n = n.Shift(2)
				}
				v := n.DivRound(d, 2)
				result = &v
			}
		}
		m = append(m, measure(name, formula, unit, refs, result))
	}
	add("营收同比", "（本期营业收入 − 上期营业收入）÷ 上期营业收入", "%", "growth", 1, 2)
	add("毛利率", "（营业收入 − 营业成本）÷ 营业收入", "%", "gross", 7, 1)
	add("净利率", "归母净利润 ÷ 营业收入", "%", "", 3, 1)
	add("ROE", "归母净利润 ÷ 期初期末归母权益均值", "%", "roe", 3, 8, 9)
	add("资产负债率", "负债合计 ÷ 总资产", "%", "", 11, 10)
	add("经营现金流 / 净利润", "经营活动产生的现金流量净额 ÷ 归母净利润", "", "", 5, 3)
	add("归母净利润同比", "归母净利润差额 ÷ 上期归母净利润", "%", "growth", 3, 4)
	add("经营现金流净额同比", "经营现金流净额差额 ÷ 上期经营现金流净额", "%", "growth", 5, 6)
	if s.Decision.Selected == "BRIDGE" && s.Filing != nil {
		b := filing.ProfitBridge(filing.Compute(*s.Filing, nil))
		if b != nil {
			effect := func(name, formula, v string, ids ...int) {
				refs := []string{}
				for _, i := range ids {
					refs = append(refs, fields[i-1].key)
				}
				d, _ := decimal.NewFromString(v)
				m = append(m, measure(name, formula, " 亿元", refs, &d))
			}
			effect("归母净利润变动额", "本期归母净利润 − 上期归母净利润", b.Difference, 3, 4)
			effect("先换收入的收入项", "收入差额 × 上期归母净利率", b.IncomeFirst.IncomeEffect, 1, 2, 4)
			effect("先换收入的利润率项", "本期营业收入 × 归母净利率差额", b.IncomeFirst.MarginEffect, 1, 2, 3, 4)
			effect("先换利润率的收入项", "收入差额 × 本期归母净利率", b.MarginFirst.IncomeEffect, 1, 2, 3)
			effect("先换利润率的利润率项", "上期营业收入 × 归母净利率差额", b.MarginFirst.MarginEffect, 1, 2, 3, 4)
		}
	}
	return m
}

// 只比较同一交易日的收盘价和单位净值。观察区间仅取实际有记录的交易日。
func marketMetrics(s State) []Metric {
	if len(s.Quotes) == 0 {
		return []Metric{}
	}
	last := s.Quotes[len(s.Quotes)-1]
	closePrice, _ := decimal.NewFromString(last.Close)
	change := func(base string) *decimal.Decimal {
		n, e := decimal.NewFromString(base)
		if e != nil || !n.IsPositive() || !closePrice.IsPositive() {
			return nil
		}
		ratio := closePrice.Sub(n).Shift(2).DivRound(n, 2)
		return &ratio
	}
	var move *decimal.Decimal
	if len(s.Quotes) > 1 {
		move = change(s.Quotes[0].Close)
	}
	out := []Metric{measure("区间涨跌幅", "（末日收盘价 − 首日收盘价）÷ 首日收盘价，未复权", "%", []string{"PRICE_SERIES"}, move)}
	if s.ETF {
		out = append(out, measure("同日折溢价率", "（收盘价 − 同日单位净值）÷ 同日单位净值", "%", []string{"PRICE_SERIES", "UNIT_NAV"}, change(last.NAV)))
	}
	return out
}

// 延续 Java 五个维度的权重与阈值。缺证据的维度单列警示，绝不伪装成有效信号。
func risk(metrics []Metric) *Risk {
	base := 5
	reasons := []string{}
	have := false
	for _, m := range metrics {
		if m.Value == nil || m.Status != "OK" {
			continue
		}
		v := m.Value
		switch m.Name {
		case "资产负债率":
			have = true
			if v.GreaterThan(decimal.NewFromInt(60)) {
				base += 3
				reasons = append(reasons, "资产负债率高于 60%")
			} else if v.GreaterThan(decimal.NewFromInt(40)) {
				base++
				reasons = append(reasons, "资产负债率处于中位")
			} else {
				base--
				reasons = append(reasons, "资产负债率不高于 40%")
			}
		case "ROE":
			have = true
			if v.GreaterThanOrEqual(decimal.NewFromInt(15)) {
				base--
				reasons = append(reasons, "ROE 不低于 15%")
			} else if v.IsNegative() {
				base += 3
				reasons = append(reasons, "ROE 为负")
			}
		case "经营现金流 / 净利润":
			have = true
			if v.GreaterThanOrEqual(decimal.NewFromInt(1)) {
				base--
				reasons = append(reasons, "经营现金流覆盖归母净利润")
			} else if v.IsNegative() {
				base += 2
				reasons = append(reasons, "经营现金流为负")
			}
		}
	}
	if !have {
		base = 6
		reasons = []string{"缺少核心财务指标"}
	} else if len(reasons) == 0 {
		reasons = []string{"部分财务指标可用，信号有限"}
	}
	dims := []Dimension{
		{"基本面风险", max(1, min(10, base)), 30, strings.Join(reasons, "；"), "ROE,资产负债率,经营现金流 / 净利润"},
		{"技术面风险", 6, 25, "缺少技术指标证据", "TECHNICAL_SIGNAL"},
		{"情绪面风险", 6, 20, "缺少情绪信号", "SENTIMENT_SIGNAL"},
		{"消息面风险", 6, 15, "缺少经核验的新闻信号", "NEWS_SUMMARY"},
		{"市场环境风险", 6, 10, "缺少市场环境证据", "MARKET_REGIME"},
	}
	out := &Risk{Dimensions: dims}
	score := 0
	for _, d := range dims {
		score += d.Weight * d.Score
		if strings.HasPrefix(d.Reason, "缺少") {
			out.Warnings = append(out.Warnings, d.Name+"："+d.Reason+"，用 6 分占位")
		}
	}
	out.Score = decimal.New(int64(score), -2)
	switch {
	case score <= 300:
		out.Level = "低风险"
	case score <= 600:
		out.Level = "中等风险"
	case score <= 800:
		out.Level = "高风险"
	default:
		out.Level = "极高风险"
	}
	return out
}
