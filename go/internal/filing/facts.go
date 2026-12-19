package filing

import (
	"fmt"
	"github.com/shopspring/decimal"
)

// Source 的页码是从 1 开始的物理页，Raw 保留原表单位和小数位。
type Source struct {
	Name          string  `json:"name"`          // 原表科目名
	Year          int     `json:"year"`          // 来源年报的会计年度
	Page          int     `json:"page"`          // 从一开始的物理页码
	URL           string  `json:"url"`           // 可定位的原件地址
	Raw           string  `json:"raw"`           // 本期金额原文
	PriorRaw      *string `json:"priorRaw"`      // 同表比较列，缺失时为空
	Unit          string  `json:"unit"`          // 原表金额单位
	OriginalPrior *string `json:"originalPrior"` // 披露的调整前基数
}

// Fact 分开展示与计算数值，空指针表示无基准或不可比较。Quarter 为零表示全年。
type Fact struct {
	ID         string           `json:"id"`         // 跨期稳定的指标键
	Name       string           `json:"name"`       // 展示名称
	Quarter    int              `json:"quarter"`    // 单季编号，全年为零
	Value      *string          `json:"value"`      // 本期展示数
	Previous   *string          `json:"previous"`   // 同期比较数
	Unit       string           `json:"unit"`       // 展示单位
	Change     *string          `json:"change"`     // 同比变动，不能比较时为空
	ChangeUnit string           `json:"changeUnit"` // 区分百分比与百分点
	Formula    string           `json:"formula"`    // 复算公式或取数说明
	Sources    []Source         `json:"sources"`    // 构成该项的原始行
	Exact      *decimal.Decimal `json:"-"`          // 本期原精度数，仅计算使用
	Prior      *decimal.Decimal `json:"-"`          // 比较期原精度数
	Delta      *decimal.Decimal `json:"-"`          // 内部未格式化的相对或绝对变动
}

func ref[T any](v T) *T { return &v }
func show(v *decimal.Decimal, places, shift int32) *string {
	if v == nil {
		return nil
	}
	return ref(v.Shift(-shift).StringFixed(places))
}
func pct(num, base decimal.Decimal) *decimal.Decimal {
	if !base.IsPositive() {
		return nil
	}
	return ref(num.Shift(2).DivRound(base, 16))
}

// Lookup 唯一定位某一指标的年度或单季值。
func Lookup(facts []Fact, id string, q int) *Fact {
	for i := range facts {
		if facts[i].ID == id && facts[i].Quarter == q {
			return &facts[i]
		}
	}
	return nil
}

// source 按年度或单季选择正确的物理页与原始金额。
func source(s Statement, id string, q int) Source {
	r := s.Rows[id]
	name := rowNames[id]
	if name == "" {
		name = labels[id]
	}
	if id == "profit" && s.ProfitLabel != "" {
		name = s.ProfitLabel
	}
	v := Source{Name: name, Year: s.Year, Page: r.Page, Raw: r.Current, PriorRaw: ref(r.Prior), Unit: s.Unit}
	if before, ok := s.OriginalPrior[id]; ok {
		v.OriginalPrior = &before
	}
	if q > 0 {
		v.Page = s.QuarterPage
		v.Raw = r.Quarters[q-1]
		v.PriorRaw = nil
	}
	v.URL = fmt.Sprintf("%s#page=%d", s.URL, v.Page)
	return v
}

// build 按同一单位计算指标和变化，原始精度保留到格式化之前。
func build(id string, q int, a, b *decimal.Decimal, ratio bool, formula string, sources ...Source) Fact {
	f := Fact{ID: id, Name: labels[id], Quarter: q, Unit: "亿元", ChangeUnit: "%", Formula: formula, Sources: sources, Exact: a, Prior: b}
	shift := int32(8)
	if ratio {
		f.Unit = "%"
		f.ChangeUnit = "个百分点"
		shift = 0
	}
	if a != nil && b != nil {
		diff := a.Sub(*b)
		if ratio {
			f.Delta = &diff
		} else {
			f.Delta = pct(diff, *b)
		}
	}
	f.Value = show(a, 2, shift)
	f.Previous = show(b, 2, shift)
	f.Change = show(f.Delta, 2, 0)
	return f
}

// Compute 将定点金额从原表转换为元后再计算同比，上传摘要不补目录行。
func Compute(s Statement, prev *Statement) []Fact {
	facts := []Fact{}
	for _, id := range amountOrder {
		r, ok := s.Rows[id]
		if !ok {
			continue
		}
		scale := map[string]string{"元": "1", "千元": "1,000", "百万元": "1,000,000"}[s.Unit]
		facts = append(facts, build(id, 0, ref(s.Yuan(r.Current)), ref(s.Yuan(r.Prior)), false, "原表金额 × "+scale+" ÷ 100,000,000", source(s, id, 0)))
		for i, v := range r.Quarters {
			q := i + 1
			src := []Source{source(s, id, q)}
			var prior *decimal.Decimal
			if prev != nil && len(prev.Rows[id].Quarters) >= q {
				src = append(src, source(*prev, id, q))
				prior = ref(prev.Yuan(src[1].Raw))
			}
			facts = append(facts, build(id, q, ref(s.Yuan(v)), prior, false, fmt.Sprintf("分季度表第 %d 季度单季金额，统一换算为亿元", q), src...))
		}
	}
	if len(s.Rows) == len(amountOrder) {
		add := func(id, base, field, formula string) {
			d, n := s.Rows[base], s.Rows[field]
			ratio := func(x, y string) *decimal.Decimal {
				a, b := s.Yuan(x), s.Yuan(y)
				if id == "grossMargin" {
					b = a.Sub(b)
				}
				return pct(b, a)
			}
			facts = append(facts, build(id, 0, ratio(d.Current, n.Current), ratio(d.Prior, n.Prior), true, formula, source(s, base, 0), source(s, field, 0)))
		}
		add("grossMargin", "revenue", "cost", "（营业收入 − 营业成本）÷ 营业收入 × 100%")
		add("debtRatio", "assets", "liabilities", "负债合计 ÷ 总资产 × 100%")
		add("cashRatio", "profit", "cash", "经营现金流净额 ÷ 归母净利润 × 100%")
	}
	return facts
}

// Path 表示固定一个因素、替换另一个因素的假设中间值与展示舍入尾差（亿元）。
type Path struct {
	Intermediate string `json:"intermediate"` // 只替换第一项后的假设利润
	IncomeEffect string `json:"incomeEffect"` // 收入变化的算术贡献
	MarginEffect string `json:"marginEffect"` // 净利率变化的算术贡献
	Rounding     string `json:"rounding"`     // 展示精度产生的尾差
}
type Bridge struct {
	Previous    string `json:"previous"`    // 上期归母净利润
	Current     string `json:"current"`     // 本期归母净利润
	PriorRate   string `json:"priorRate"`   // 上期归母净利率
	CurrentRate string `json:"currentRate"` // 本期归母净利率
	Difference  string `json:"difference"`  // 两期利润变动总额
	IncomeFirst Path   `json:"incomeFirst"` // 先换收入的拆解路径
	MarginFirst Path   `json:"marginFirst"` // 先换净利率的拆解路径
}

// ProfitBridge 两条替换路径从同一个精确中间金额求差，禁止用展示值反推财务原值。
func ProfitBridge(facts []Fact) *Bridge {
	r, p := Lookup(facts, "revenue", 0), Lookup(facts, "profit", 0)
	if r == nil || p == nil || p.Exact == nil || p.Prior == nil || r.Exact == nil || r.Prior == nil || !r.Exact.IsPositive() || !r.Prior.IsPositive() {
		return nil
	}
	a, b, x, y := *r.Prior, *r.Exact, *p.Prior, *p.Exact
	first, second := b.Mul(x).DivRound(a, 2), a.Mul(y).DivRound(b, 2)
	money := func(d decimal.Decimal) string { return d.Shift(-8).StringFixed(2) }
	path := func(mid, income, margin decimal.Decimal) Path {
		total := income.Add(margin).Shift(-8).Round(2)
		tail := total.Sub(income.Shift(-8).Round(2)).Sub(margin.Shift(-8).Round(2))
		return Path{money(mid), money(income), money(margin), tail.StringFixed(2)}
	}
	return &Bridge{money(x), money(y), x.Shift(2).DivRound(a, 2).StringFixed(2), y.Shift(2).DivRound(b, 2).StringFixed(2), money(y.Sub(x)), path(first, first.Sub(x), y.Sub(first)), path(second, y.Sub(second), second.Sub(x))}
}
