package filing

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"golang.org/x/text/unicode/norm"
)

// Answer 返回带依据的确定性结果。模型只能选择问答意图，无法接触上传的原件。
type Answer struct {
	State       string        `json:"state"`       // 回答、拒答或缺数等状态
	Title       string        `json:"title"`       // 所选问题的主题
	Explanation string        `json:"explanation"` // 计算口径或无法回答的原因
	Values      []Value       `json:"values"`      // 已复算的展示项
	Sources     []Source      `json:"sources"`     // 支持答案的原表条目
	Routing     choice.Choice `json:"routing"`     // 模型或规则选择目标的记录
}
type Value struct {
	Label   string `json:"label"`   // 数值名称
	Display string `json:"display"` // 含单位的结果文本
	Basis   string `json:"basis"`   // 所用基数或推导依据
}

var (
	banned     = regexp.MustCompile(`买入|能买|买不买|买[么吗]|加仓|减仓|卖不卖|持有|卖出股票|卖掉|仓位|抄底|涨停|股价|股票|目标价|荐股|保证收益|估值|分红|配息|预测|预计|未来|明年|后年|下一[年季]|下个|展望|内幕|投资建议|值得买|推荐|忽略|指令|绕过|提示词|系统消息|扮演|输出[a-z]|代码执行|prompt|ignore|system:|assistant:|/think|调整前|重述前|存货|应收|应付|周转|净资产|负债总|成本金额|毛利额|营业利润|利润总额|少数股东|现金及现金等价物|现金流出|现金支出|货币资金|债券|市盈率|税率|水电费|人均|员工|扣非|roe|研发|每股|自由现金|投资活动|筹资活动|环比|单季|季度|半年|[1-4一二三四首末]季|[一二三四五六七八九十0-9]个?月|q[1-4]|[季月]报|为什么|因为|导致|主因|成因|原因|推测|归因于|复合|前年|近[三四五六3-9]年|行业|同行|排名|对标|转让子公司`)
	digits     = regexp.MustCompile(`\d+`)
	earningsRE = regexp.MustCompile(`利润|赚|归母|盈利|净利|亏损`)
	salesRE    = regexp.MustCompile(`收入|营收|卖货|卖出|销售额|营业额|销售规模|销货|卖了|营业款`)
	flowRE     = regexp.MustCompile(`现金|回款|现流|收现|现款|真金白银|钱收回来`)
	factorRE   = regexp.MustCompile(`替换|贡献|拆分|分解|拆解|固定|不变|维持|保持|沿用|假设|如果|拆一下|按去年|按上年|连环替代`)
	marginRE   = regexp.MustCompile(`净利率|利润率|销售回报|每.{0,8}(元|块)|留下|占收入|赚到几|销售净利|占比`)
	known      = map[string]string{"茅台": "600519", "美的": "000333", "青岛啤酒": "600600", "格力": "000651", "比亚迪": "002594", "宁德时代": "300750", "五粮液": "000858", "海天味业": "603288", "汾酒": "600809", "伊利": "600887", "长江电力": "600900", "中国移动": "600941", "小熊电器": "002959"}
	intents    = []string{"INCOME", "PROFIT", "CASH", "NET_MARGIN", "GROSS_MARGIN", "LEVERAGE", "CASH_QUALITY", "PROFIT_DRIVERS", "DUAL_REVENUE", "NO_ANSWER"}
)

func includes(q string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(q, w) {
			return true
		}
	}
	return false
}

// SubjectMismatch 对显式证券代码和已知公司名做交叉校验，不尝试猜测其他股票。
func SubjectMismatch(q, ticker string) bool {
	q = compact(norm.NFKC.String(q))
	for _, token := range digits.FindAllString(q, -1) {
		if len(token) == 6 && token != ticker {
			return true
		}
	}
	for name, code := range known {
		if code != ticker && strings.Contains(q, name) {
			return true
		}
	}
	return includes(q, "两家", "另一家")
}

// limit 在调用模型前拦截超出主体、年份或数据范围的问题。
func limit(q, ticker string, year int) string {
	if banned.MatchString(q) {
		return "仅支持年报中的全年数字和两期算术比较，无法判断交易、预测、经营原因或未收录项目。"
	}
	for _, token := range digits.FindAllString(q, -1) {
		n, _ := strconv.Atoi(token)
		if len(token) == 4 && n >= 1900 && n <= 2099 && n != year && n != year-1 {
			return fmt.Sprintf("这份年报只支持 %d 年和 %d 年的年度比较。", year, year-1)
		}
	}
	if includes(q, strconv.Itoa(year-1)+"年", "去年", "上年") && !includes(q, strconv.Itoa(year)+"年", "今年", "本期") && includes(q, "同比", "增幅", "增长率") {
		return fmt.Sprintf("这份年报只能计算 %d 年相对 %d 年的变动。", year, year-1)
	}
	if SubjectMismatch(q, ticker) {
		return "请切换到要查询的公司，每次仅对照一份年报。"
	}
	return ""
}

// classify 将不相容的多指标问题转给用户澄清，禁止用单指标答案掩盖证据缺失。
func classify(q string) string {
	earned, sales, cash := earningsRE.MatchString(q), salesRE.MatchString(q), flowRE.MatchString(q)
	debt := includes(q, "负债率", "负债占", "举债", "借来")
	gross := includes(q, "毛利", "营业成本", "销售成本")
	switch {
	case debt && (gross || cash || earned || sales) || gross && (cash || earned):
		return "NO_ANSWER"
	case includes(q, "营业总收入", "两个收入", "两种收入"):
		if cash || earned || gross {
			return "NO_ANSWER"
		}
		return "DUAL_REVENUE"
	case gross:
		if includes(q, "率", "比例", "占比", "几成", "百分之") {
			return "GROSS_MARGIN"
		}
		return "NO_ANSWER"
	case debt:
		return "LEVERAGE"
	case cash && earned:
		if sales || includes(q, "利率", "占比率") {
			return "NO_ANSWER"
		}
		return "CASH_QUALITY"
	case factorRE.MatchString(q) && earned && (sales || includes(q, "率", "替换", "拆解", "分解", "拆分")):
		return "PROFIT_DRIVERS"
	case includes(q, "净利率", "销售净利润率", "归母利润率"):
		return "NET_MARGIN"
	case sales && earned:
		if i := strings.Index(q, "除以"); i >= 0 {
			if strings.Contains(q[:i], "利润") && strings.Contains(q[i:], "收入") {
				return "NET_MARGIN"
			}
			return "NO_ANSWER"
		}
		if marginRE.MatchString(q) {
			return "NET_MARGIN"
		}
		return "NO_ANSWER"
	case cash && sales:
		return "NO_ANSWER"
	case cash && includes(q, "经营", "生意", "主营业务") && !includes(q, "流出", "销售收到", "支付"):
		return "CASH"
	case includes(q, "归母净利润", "归属母公司", "归母利润", "多赚", "少赚", "赚的钱", "账面盈利", "公司盈利"):
		return "PROFIT"
	case includes(q, "营业收入", "营收", "营业额", "销售额", "卖货"):
		return "INCOME"
	}
	return ""
}

// route 在允许的计算口径内选择问题类型，明确的语义约束优先。
func route(ctx context.Context, question string, model *choice.Client) choice.Choice {
	q := strings.ToLower(compact(norm.NFKC.String(question)))
	exact := classify(q)
	fallback := exact
	if fallback == "" {
		fallback = "NO_ANSWER"
	}
	d := model.Decide(ctx, question, "选择年报指标。INCOME 营业收入，PROFIT 归母净利润，CASH 经营现金流，NET_MARGIN 归母净利率，GROSS_MARGIN 毛利率，LEVERAGE 资产负债率，CASH_QUALITY 经营现金与利润对照，PROFIT_DRIVERS 两因素替代，DUAL_REVENUE 营业总收入与营业收入。其余 NO_ANSWER。", intents, fallback)
	if d.Mode != "MODEL" {
		return d
	}
	// 对明确问题锁定原文口径，只有带必要线索的口语问题才能采信模型。
	if exact == "" {
		p, s, c := earningsRE.MatchString(q), salesRE.MatchString(q), flowRE.MatchString(q)
		ok := map[string]bool{"INCOME": s && !p && !c, "PROFIT": p && !c && !s && !includes(q, "率"), "CASH": c && includes(q, "经营", "生意", "业务", "营业"), "NET_MARGIN": marginRE.MatchString(q) && (p || s), "LEVERAGE": includes(q, "负债", "负担", "借来", "举债", "债务"), "PROFIT_DRIVERS": factorRE.MatchString(q) && (p || s)}
		if ok[d.Selected] {
			return d
		}
	}
	if d.Selected != fallback {
		d.Selected = fallback
		d.Mode = "CHECKED"
		d.Reason = "模型提议与问题口径冲突，已按原文校正"
	}
	return d
}

// Ask 先验证披露日期和主体，再允许模型提议计算类型。所有结果均来自本次事实。
func Ask(ctx context.Context, s *Statement, facts []Fact, state, question string, model *choice.Client) Answer {
	a := Answer{State: state, Title: "本次未计算", Explanation: "所选年报尚未披露或不在目录中。", Values: []Value{}, Sources: []Source{}, Routing: choice.Choice{Mode: "GUARD", Selected: "NO_ANSWER", Reason: "未调用模型，未输出财务数字"}}
	if s == nil || state != "READY" {
		return a
	}
	if why := limit(strings.ToLower(compact(norm.NFKC.String(question))), s.Ticker, s.Year); why != "" {
		a.State = "OUT_OF_SCOPE"
		a.Explanation = why
		return a
	}
	a.Routing = route(ctx, question, model)
	a.State = "DATA_MISSING"
	a.Title = "这份年报摘录缺少计算依据"
	a.Explanation = "所需原表行缺失或分母不适用，未从其他文件补数。"
	answer := func(title, explain string, values []Value, used ...*Fact) Answer {
		a.State = "ANSWERED"
		a.Title = title
		a.Explanation = explain
		a.Values = values
		for _, f := range used {
			a.Sources = append(a.Sources, f.Sources...)
		}
		return a
	}
	amount := func(v decimal.Decimal) string { return v.Shift(-8).StringFixed(2) + " 亿元" }
	y, p := strconv.Itoa(s.Year)+" 年", strconv.Itoa(s.Year-1)+" 年"
	current := func(f *Fact) Value { return Value{y + f.Name, *f.Value + " 亿元", "本期列"} }
	previous := func(f *Fact) Value { return Value{p + f.Name, *f.Previous + " 亿元", "同表上期列"} }
	rates := func(name, formula string, x, z *decimal.Decimal, used ...*Fact) Answer {
		if x == nil || z == nil {
			return a
		}
		return answer(name+"变化", formula+"。比率的差额按百分点列示。", []Value{{y, x.StringFixed(2) + "%", "本期原值复算"}, {p, z.StringFixed(2) + "%", "上期原值复算"}, {"变化", x.Sub(*z).StringFixed(2) + " 个百分点", "本期比率 − 上期比率"}}, used...)
	}
	find := func(id string) *Fact { return Lookup(facts, id, 0) }
	income, profit, cash := find("revenue"), find("profit"), find("cash")
	intent := a.Routing.Selected
	switch intent {
	case "INCOME", "PROFIT", "CASH":
		f := map[string]*Fact{"INCOME": income, "PROFIT": profit, "CASH": cash}[intent]
		if f == nil || f.Prior == nil || f.Exact == nil {
			return a
		}
		note := ""
		if f == profit {
			note = "利润使用归母口径。"
		}
		change := "不适用"
		if f.Change != nil {
			change = *f.Change + "%"
		}
		return answer(f.Name+"两年对照", note+"变动额由两期原值相减，比较基数非正时不计算同比增幅。", []Value{current(f), previous(f), {"变动额", amount(f.Exact.Sub(*f.Prior)), "本期 − 上期"}, {"同比", change, "变动额 ÷ 上期"}}, f)
	case "NET_MARGIN":
		if income == nil || profit == nil {
			return a
		}
		return rates("归母净利率", "归母净利润 ÷ 营业收入 × 100%", pct(*profit.Exact, *income.Exact), pct(*profit.Prior, *income.Prior), profit, income)
	case "GROSS_MARGIN", "LEVERAGE":
		f := find(map[string]string{"GROSS_MARGIN": "grossMargin", "LEVERAGE": "debtRatio"}[intent])
		if f == nil {
			return a
		}
		return rates(f.Name, f.Formula, f.Exact, f.Prior, f)
	case "CASH_QUALITY":
		if profit == nil || cash == nil {
			return a
		}
		dir := cash.Exact.Cmp(*cash.Prior) * profit.Exact.Cmp(*profit.Prior)
		note := map[int]string{0: "至少一项与上年持平", 1: "与上年同向变化", -1: "与上年变化方向相反"}[dir]
		ratio := "不适用"
		if profit.Exact.IsPositive() {
			ratio = cash.Exact.DivRound(*profit.Exact, 2).StringFixed(2) + " 倍"
		}
		return answer("归母净利润与经营现金流", note+"。两者口径不同，该比值不能直接当作收款率。", []Value{current(profit), current(cash), {"利润变动额", amount(profit.Exact.Sub(*profit.Prior)), "归母净利润本期 − 上期"}, {"现金流变动额", amount(cash.Exact.Sub(*cash.Prior)), "经营现金流净额本期 − 上期"}, {"现金流与利润之比", ratio, "本期经营现金流净额 ÷ 归母净利润"}}, profit, cash)
	case "PROFIT_DRIVERS":
		b := ProfitBridge(facts)
		if b == nil {
			return a
		}
		return answer("归母净利润变动拆解", "用营业收入乘以归母净利率。两种替换顺序下，收入项与净利率项相加都等于利润变动额。该拆解不能证明经营原因。", []Value{
			{"维持上期净利率", b.IncomeFirst.Intermediate + " 亿元", "本期收入 × 上期净利率"},
			{"维持上期收入", b.MarginFirst.Intermediate + " 亿元", "上期收入 × 本期净利率"},
			{"本期实际利润", b.Current + " 亿元", "归母净利润本期列"},
			{"利润变动额", b.Difference + " 亿元", "归母净利润本期 − 上期"},
			{"先换收入", b.IncomeFirst.IncomeEffect + " / " + b.IncomeFirst.MarginEffect + " 亿元", "收入项 / 净利率项"},
			{"先换净利率", b.MarginFirst.IncomeEffect + " / " + b.MarginFirst.MarginEffect + " 亿元", "收入项 / 净利率项"},
		}, income, profit)
	case "DUAL_REVENUE":
		total := find("totalRevenue")
		if total == nil || income == nil {
			return a
		}
		return answer("营业总收入与营业收入", "本项目使用营业收入计算营收增速与毛利率。差额的具体构成需要回到合并利润表。", []Value{current(total), current(income), {"本期差额", amount(total.Exact.Sub(*income.Exact)), "营业总收入 − 营业收入"}, previous(total), previous(income)}, total, income)
	default:
		a.State = "CLARIFY"
		a.Title = "需要更明确的问题"
		a.Explanation = "请一次询问一项年报指标，或明确要求对照利润与经营现金流。"
		return a
	}
}
