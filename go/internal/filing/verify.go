package filing

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/shopspring/decimal"
)

// Check 的范围为原稿 UTF-16 的左闭右开区间，可直接用于浏览器 slice。
type Check struct {
	Status    string  `json:"status"`    // 一致、差异或无法核验
	Metric    *string `json:"metric"`    // 识别到的指标键
	Quarter   int     `json:"quarter"`   // 单季编号，全年为零
	Dimension *string `json:"dimension"` // 所核对的数值口径
	Start     int     `json:"start"`     // 原稿 UTF-16 起始下标
	End       int     `json:"end"`       // 原稿 UTF-16 结束下标，不含此位
	Actual    string  `json:"actual"`    // 在原稿中的实际表述
	Expected  *string `json:"expected"`  // 可确认时的正确数值
	Reason    string  `json:"reason"`    // 差异或拒判的原因
}

// Verification 仅在已披露时带回原表。上传件使用独立主体，不填充外部链接。
type Verification struct {
	State   string  `json:"state"`             // 原件或披露状态
	URL     *string `json:"url"`               // 公开来源，上传件不返回
	SHA256  *string `json:"sha256"`            // 原件内容摘要
	Unit    *string `json:"unit"`              // 原表金额单位
	Facts   []Fact  `json:"facts"`             // 可复核的指标及来源
	Checks  []Check `json:"checks"`            // 按原稿顺序排列的核验项
	Bridge  *Bridge `json:"profitBridge"`      // 原始数据充分时的利润拆解
	Ticker  string  `json:"ticker,omitempty"`  // 已识别的证券代码
	Company string  `json:"company,omitempty"` // 已识别的披露主体
	Year    int     `json:"year,omitempty"`    // 报告年度
}

// Verify 将未披露、无原件与明确不符分开；无法识别的内容不参与通过计数。
func Verify(s *Statement, facts []Fact, state, text string) (Verification, error) {
	out := Verification{State: state, Facts: []Fact{}, Checks: []Check{}}
	if UTF16Len(text) > 2000 {
		return out, errors.New("核验文本最多 2000 字")
	}
	if state != "READY" || s == nil {
		return out, nil
	}
	out.URL = &s.URL
	out.SHA256 = &s.SHA256
	out.Unit = &s.Unit
	out.Facts = facts
	out.Bridge = ProfitBridge(facts)
	if s.URL == "" {
		out.Ticker = s.Ticker
		out.Company = s.Company
		out.Year = s.Year
	}
	// 一段文字一旦明确出现其他主体，后续省略主语的数字也不能自动改成当前公司的数值。
	for name, code := range known {
		if code != s.Ticker && strings.Contains(text, name) {
			out.Checks = []Check{unknown(text, 0, "原文包含其他公司，请按证券分开核验")}
			return out, nil
		}
	}
	for _, m := range sentenceRE.FindAllStringIndex(text, -1) {
		line := text[m[0]:m[1]]
		if strings.TrimSpace(line) == "" {
			continue
		}
		out.Checks = append(out.Checks, scan(line, UTF16Len(text[:m[0]]), *s, facts)...)
		if len(out.Checks) > 64 {
			return Verification{}, errors.New("一次最多核验 64 项，请分段提交")
		}
	}
	if len(out.Checks) == 0 && strings.TrimSpace(text) != "" {
		out.Checks = append(out.Checks, unknown(text, 0, "请输入带有指标、数字和单位的句子"))
	}
	return out, nil
}

var (
	aliases = map[string]string{
		"营业收入": "revenue", "营收": "revenue", "营业总收入": "totalRevenue", "归母净利润": "profit", "归属于上市公司股东的净利润": "profit", "归属于母公司股东的净利润": "profit", "归母净利": "profit", "经营活动产生的现金流量净额": "cash", "经营现金流净额": "cash", "经营性现金流净额": "cash", "经营活动现金流净额": "cash", "经营现金流": "cash", "营业成本": "cost", "总资产": "assets", "资产总计": "assets", "负债合计": "liabilities", "总负债": "liabilities", "归母净资产": "equity", "资产负债率": "debtRatio", "经营现金流与归母净利润之比": "cashRatio", "毛利率": "grossMargin"}
	places     = map[string]int32{"元": 0, "千元": 3, "百万元": 6, "万元": 4, "万": 4, "亿元": 8, "亿": 8}
	sentenceRE = regexp.MustCompile(`[^。；;！？!?\r\n]+`)
	headingRE  = regexp.MustCompile(`^(?:(?:19|20)\d{2}|[012356]\d{5})(?:[\s，、,：:]|[\p{Han}])`)
	yearRE     = regexp.MustCompile(`((?:19|20)\d{2})\s*年度?`)
	quarterRE  = regexp.MustCompile(`(?i)q[1-4]|第?[一二三四1-4]季度`)
	numberRE   = regexp.MustCompile(`([+\-−]?(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?)[\t \p{Zs}]*(个百分点|亿元|百万元|万元|千元|元|[%％]|亿|万)?`)
	noActual   = regexp.MustCompile(`预测|预估|预计|预期|预算|目标|区间|不超过|不低于|至多|至少|约在|上下限|[<>≤≥~～]|(?:元|[%％点])\s*(?:到|至|[-—–])\s*[-+−]?\d`)
	ending     = regexp.MustCompile(`^\s*(?:$|[，,、]|\.$|同比|较上年)`)
	negative   = regexp.MustCompile(`下降|减少|下滑|降低|下跌`)
	grammar    = makeGrammar()
)

// makeGrammar 组合支持的科目、期间、金额和方向表达。
func makeGrammar() *regexp.Regexp {
	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, regexp.QuoteMeta(name))
	}
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	return regexp.MustCompile(`^(?:公司)?(?:全年|本期|实现|年末)?(` + strings.Join(names, "|") + `)?(?:为|达到|达|约为|约|是|实现|录得|[:：])?[,，、]?(同比|较上年同期|较上年)?(增长率|增幅|变动)?(?:为|约为|约|[:：])?(下降|减少|下滑|降低|下跌|增长|上升|增加|提高|提升|上涨)?$`)
}

// UTF16Len 将服务端字节偏移转换为浏览器的字符串单位。
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
func unknown(text string, at int, reason string) Check {
	return Check{Status: "UNVERIFIED", Start: at, End: at + UTF16Len(text), Actual: text, Reason: reason}
}
func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}
func trimRE(s string, re *regexp.Regexp) string {
	if p := re.FindStringIndex(s); p != nil && p[0] == 0 {
		return s[p[1]:]
	}
	return s
}

// scan 先遮住年份和季度，再按数值解析，绝不把上一句中的指标继承到下一句。
func scan(line string, base int, s Statement, facts []Fact) []Check {
	// 跳过句首装饰符时保留原始长度，数字替换区间仍基于未改写的全文。
	body := strings.TrimLeft(line, " \t📊📈📉•·")
	original := line
	lead := strings.TrimLeftFunc(strings.TrimPrefix(body, s.Company), unicode.IsSpace)
	if headingRE.MatchString(lead) {
		digits := strings.TrimRightFunc(headingRE.FindString(lead), func(r rune) bool { return !unicode.IsDigit(r) })
		if len(digits) == 6 && digits != s.Ticker || len(digits) == 4 && digits != strconv.Itoa(s.Year) {
			return []Check{unknown(line, base, "开头的年份或证券代码不匹配，请先确认主体与年度")}
		}
		if len(digits) == 6 || !strings.HasPrefix(strings.TrimSpace(lead[len(digits):]), "年") {
			line = strings.TrimLeft(lead[len(digits):], " \t，、,：:")
			if line == "" {
				return []Check{unknown(original, base, "缺少核验数字")}
			}
			base += UTF16Len(original[:len(original)-len(line)])
		}
	}
	for _, m := range yearRE.FindAllStringSubmatch(line, -1) {
		if m[1] != strconv.Itoa(s.Year) {
			return []Check{unknown(line, base, "年份与所选年报不一致，请按年度分开核验")}
		}
	}
	if noActual.MatchString(line) {
		return []Check{unknown(line, base, "预测、区间和限额不能与年报单值直接核对")}
	}
	mask := func(x string) string { return strings.Repeat(" ", len(x)) }
	masked := quarterRE.ReplaceAllStringFunc(yearRE.ReplaceAllStringFunc(line, mask), mask)
	out := []Check{}
	pos := func(i int) int { return base + UTF16Len(line[:i]) }
	addUnknown := func(start, end int, why string) { out = append(out, unknown(line[start:end], pos(start), why)) }
	last, q, key := 0, 0, ""
	for _, m := range numberRE.FindAllStringSubmatchIndex(masked, 65) {
		pre := line[last:m[0]]
		times := quarterRE.FindAllString(pre, 2)
		if len(times) > 1 || len(times) == 1 && strings.Contains(pre, "全年") {
			addUnknown(last, m[1], "同时出现多个期间，请按单季拆开")
			last = m[1]
			key = ""
			continue
		}
		if len(times) == 1 {
			for _, r := range times[0] {
				if i := strings.IndexRune("一二三四1234", r); i >= 0 {
					q = len([]rune("一二三四1234"[:i]))%4 + 1
				}
			}
		} else if strings.Contains(pre, "全年") {
			q = 0
		}
		prefix := strings.TrimPrefix(strings.TrimLeft(compact(pre), ",，、📊📈📉•·"), s.Company)
		prefix = trimRE(strings.TrimPrefix(trimRE(prefix, yearRE), s.Company), quarterRE)
		g := grammar.FindStringSubmatch(prefix)
		change := g != nil && (g[2] != "" || g[3] != "" || g[4] != "")
		direction := ""
		if g != nil {
			direction = g[4]
		}
		if g != nil && g[1] != "" {
			key = aliases[g[1]]
		} else if !change {
			key = ""
		}
		start, end, unit := m[0], m[3], ""
		if direction != "" {
			start = last + strings.LastIndex(pre, direction)
		}
		if m[4] >= 0 {
			end = m[5]
			unit = masked[m[4]:m[5]]
		}
		fact := Lookup(facts, key, q)
		switch {
		case !ending.MatchString(line[end:]) || masked[m[0]:end] != line[m[0]:end]:
			addUnknown(last, end, "数字后带有未识别的单位或限定词，请拆成单项核验")
		case key == "" || g == nil || start < last:
			addUnknown(last, end, "无法唯一识别指标或比较口径，请使用完整指标名")
		case fact == nil:
			reason := "本次摘录未覆盖这个指标"
			if q != 0 {
				reason = "原表没有该指标的单季值"
			}
			addUnknown(last, end, reason)
		default:
			out = append(out, compareNumber(line[start:end], pos(start), masked[m[2]:m[3]], unit, direction, change, *fact, facts))
		}
		if out[len(out)-1].Status == "UNVERIFIED" {
			key = ""
		}
		last = end
	}
	if len(out) == 0 || strings.Trim(line[last:], " \t，,、.") != "" {
		addUnknown(last, len(line), "仅核验带单位的数字，其他描述需人工核实")
	}
	return out
}

// compareNumber 使用原句的单位与精度比较数值，单独核对方向。
func compareNumber(part string, at int, raw, unit, direction string, change bool, f Fact, facts []Fact) Check {
	refuse := func(why string) Check { return unknown(part, at, why) }
	if unit == "" {
		return refuse("缺少单位，无法区分元、万元和亿元")
	}
	if unit == "％" {
		unit = "%"
	}
	basis, expectedUnit, dimension := f.Exact, f.Unit, "LEVEL"
	if change {
		basis, expectedUnit, dimension = f.Delta, f.ChangeUnit, "CHANGE"
	}
	money := !change && f.Unit != "%"
	shift, amount := places[unit]
	if money && !amount {
		return refuse("金额需要明确的人民币单位")
	}
	if !money && unit != expectedUnit {
		return refuse("这里应使用" + expectedUnit + "，不能混用增速、比率和百分点")
	}
	if basis == nil {
		return refuse("比较期缺失或基数非正，无法可靠复算")
	}
	raw = strings.NewReplacer(",", "", "−", "-").Replace(raw)
	if direction != "" && strings.ContainsAny(raw, "+-") {
		return refuse("方向词与正负号同时出现，请只保留一种")
	}
	actual, err := decimal.NewFromString(raw)
	if err != nil || actual.Exponent() < -8 || actual.NumDigits() > 24 {
		return refuse("超出核验精度，最多支持 8 位小数和 24 位有效数字")
	}
	if negative.MatchString(direction) {
		actual = actual.Neg()
	}
	scale := -actual.Exponent()
	rounded := basis.Shift(-shift).Round(scale)
	proposal := rounded.StringFixed(scale)
	if direction != "" {
		word := "增长"
		if rounded.IsNegative() {
			word = "下降"
		}
		proposal = word + rounded.Abs().StringFixed(scale)
	}
	check := Check{"MATCH", &f.ID, f.Quarter, &dimension, at, at + UTF16Len(part), part, ref(proposal + unit), fmt.Sprintf("按原文保留 %d 位小数，复算一致", scale)}
	if !actual.Equal(rounded) {
		check.Status = "MISMATCH"
		check.Reason = explain(f, facts, actual, rounded, scale, shift, change)
	}
	return check
}

func explain(f Fact, facts []Fact, actual, rounded decimal.Decimal, scale, shift int32, change bool) string {
	if actual.Abs().Equal(rounded.Abs()) {
		if change {
			return "变化幅度相同，方向写反了"
		}
		return "金额相同，正负号写反了"
	}
	if change {
		return "与两期原值复算的变化不符"
	}
	if f.Prior != nil && actual.Equal(f.Prior.Shift(-shift).Round(scale)) {
		return "与上年同期相符，可能误用了比较列"
	}
	other := map[string]string{"revenue": "totalRevenue", "totalRevenue": "revenue"}[f.ID]
	if o := Lookup(facts, other, f.Quarter); o != nil && o.Exact != nil && actual.Equal(o.Exact.Shift(-shift).Round(scale)) {
		return "与「" + o.Name + "」相符，请区分两项收入口径"
	}
	if f.Unit != "%" {
		for _, p := range places {
			if p != shift && actual.Equal(f.Exact.Shift(-p).Round(scale)) {
				return "换用另一金额单位可对齐，请核对单位"
			}
		}
	}
	return "与所选期间的报表原值不符"
}
