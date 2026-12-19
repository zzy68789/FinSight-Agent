package agent

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// Condition 保留提出条件所用的指标、方向、解读和原始字段。仅用于说明复核要点。
type Condition struct {
	Metric  string   `json:"metric"`       // 对应指标名
	Side    string   `json:"side"`         // 支持条件或待核风险
	Finding string   `json:"finding"`      // 从历史值复算的观察
	Refs    []string `json:"evidenceRefs"` // 本条件依赖的证据键
}

// wantsConditions 只在问题明确要求时补充正反条件。
func wantsConditions(question string) bool {
	return mentions(question, "多空", "正反", "支持与反证", "有利和不利", "有利与不利", "风险条件")
}

// conditions 只陈述已复算指标直接支持的现象。缺失值和零变动不产生方向，单侧证据不足时不补写另一侧。
func conditions(s State) []Condition {
	var result []Condition
	for _, m := range s.Metrics {
		if m.Value == nil || m.Status != "OK" || len(m.Refs) == 0 {
			continue
		}
		supported := true
		for _, key := range m.Refs {
			if refs(s, key) == "" {
				supported = false
			}
		}
		if !supported {
			continue
		}
		side, text := "支持条件", ""
		switch m.Name {
		case "营收同比", "归母净利润同比", "经营现金流净额同比":
			if m.Value.IsPositive() {
				text = "高于上年比较数"
			} else if m.Value.IsNegative() {
				side, text = "待核风险", "低于上年比较数"
			}
		case "经营现金流 / 净利润":
			if m.Value.GreaterThanOrEqual(decimal.NewFromInt(1)) {
				text = "经营现金流净额不低于归母净利润，两项合并范围仍有差别"
			} else {
				side, text = "待核风险", "经营现金流净额低于归母净利润，需核查应收、存货及付款节奏"
			}
		case "资产负债率":
			if m.Value.GreaterThanOrEqual(decimal.NewFromInt(60)) {
				side, text = "待核风险", "达到本工具的六成复核线，需另查债务期限与行业口径"
			}
		case "净利率":
			if m.Value.IsPositive() {
				text = "本期营业收入和归母净利润均为正，不能据此推断后期盈利"
			}
			if m.Value.IsNegative() {
				side, text = "待核风险", "归母净利润为负，需核查成本和非经常性项目"
			}
		case "区间涨跌幅":
			if m.Value.IsPositive() {
				text = "区间末日收盘高于首日，未校正分红与拆分"
			}
			if m.Value.IsNegative() {
				side, text = "待核风险", "区间末日收盘低于首日，未校正分红与拆分"
			}
		case "同日折溢价率":
			if m.Value.Abs().GreaterThan(decimal.NewFromInt(1)) {
				side, text = "待核风险", "绝对值超过一个百分点，需另核净值公告时间与估值口径"
			}
		}
		if text != "" {
			result = append(result, Condition{Metric: m.Name, Side: side, Finding: fmt.Sprintf("%s为 %s，%s。", m.Name, m.Display, text), Refs: m.Refs})
		}
	}
	return result
}

// renderConditions 逐项回指同一组证据，缺少某一侧时保留缺口说明。
func renderConditions(b *strings.Builder, s State) {
	b.WriteString("## 正反条件复核\n\n")
	b.WriteString("按展示精度检查同一份快照。下列条件只说明历史数据的方向和待核事项，不能据此预测收益。\n\n")
	for _, side := range []string{"支持条件", "待核风险"} {
		n := 0
		for _, v := range s.Conditions {
			if v.Side != side {
				continue
			}
			fmt.Fprintf(b, "- %s · %s%s\n", side, v.Finding, refs(s, v.Refs...))
			n++
		}
		if n == 0 {
			fmt.Fprintf(b, "- %s · 缺少符合当前规则的证据。\n", side)
		}
	}
	b.WriteString("\n")
}
