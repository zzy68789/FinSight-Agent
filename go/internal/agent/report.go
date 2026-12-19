package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

type Issue struct {
	Line     int    `json:"line"`     // 复核副本的问题行号
	Code     string `json:"code"`     // 稳定的问题分类
	Actual   string `json:"actual"`   // 用户副本中的实际内容
	Expected string `json:"expected"` // 按快照复算的预期内容
}
type Review struct {
	Checked int     `json:"checked"` // 已检查的内容计数
	Issues  []Issue `json:"issues"`  // 所有已定位的差异
}

// refs 证据索引始终按入账次序生成，正文引用与快照回放使用相同编号。
func refs(s State, keys ...string) string {
	var out strings.Builder
	for i, v := range s.Evidence {
		if slices.Contains(keys, v.Key) {
			fmt.Fprintf(&out, "[E%d]", i+1)
		}
	}
	return out.String()
}

func textValue(v *string, unit string) string {
	if v == nil {
		return "不可比"
	}
	return *v + unit
}

// annualSection 按冻结事实与证据序号渲染年报，只有拆解问题才展示两种替换路径。
func annualSection(b *strings.Builder, s State) {
	f := s.Filing
	facts := filing.Compute(*f, nil)
	profit, cash := filing.Lookup(facts, "profit", 0), filing.Lookup(facts, "cash", 0)
	direction := "至少一项与上年持平。"
	switch {
	case profit.Exact.GreaterThan(*profit.Prior) && cash.Exact.GreaterThan(*cash.Prior):
		direction = "归母净利润与经营现金流均增加。"
	case profit.Exact.LessThan(*profit.Prior) && cash.Exact.LessThan(*cash.Prior):
		direction = "归母净利润与经营现金流均减少。"
	case profit.Exact.Cmp(*profit.Prior)*cash.Exact.Cmp(*cash.Prior) < 0:
		direction = "归母净利润与经营现金流变动方向相反。"
	}
	fmt.Fprintf(b, "## 利润与经营现金流\n\n%s[E3][E4][E5][E6]\n\n", direction)
	fmt.Fprintf(b, "按 %d 年合并报表及其上年比较列核算。上年比较列可能经追溯调整。\n\n", f.Year)
	b.WriteString("| 指标 | 本期 | 上年同期 | 同比 | 原始证据 |\n|:--|--:|--:|--:|:--|\n")
	for i, id := range []string{"revenue", "profit", "cash"} {
		v := filing.Lookup(facts, id, 0)
		fmt.Fprintf(b, "| %s | %s | %s | %s | [E%d][E%d] |\n", v.Name, textValue(v.Value, " 亿元"), textValue(v.Previous, " 亿元"), textValue(v.Change, "%"), i*2+1, i*2+2)
	}
	fmt.Fprintf(b, "\n营业总收入为 %s 亿元。毛利率与净利率以营业收入为分母。[E1][E12]\n\n", *filing.Lookup(facts, "totalRevenue", 0).Value)
	if s.Decision.Selected == "BRIDGE" {
		v := filing.ProfitBridge(facts)
		fmt.Fprintf(b, "## 归母净利润变动拆解\n\n归母净利润变动额为 %s 亿元，归母净利率从 %s%% 变为 %s%%。[E1][E2][E3][E4]\n\n", v.Difference, v.PriorRate, v.CurrentRate)
		b.WriteString("| 替换顺序 | 收入项 | 利润率项 | 展示尾差 | 原始证据 |\n|:--|--:|--:|--:|:--|\n")
		for i, path := range []filing.Path{v.IncomeFirst, v.MarginFirst} {
			fmt.Fprintf(b, "| %s | %s 亿元 | %s 亿元 | %s 亿元 | [E1][E2][E3][E4] |\n", []string{"先换收入", "先换利润率"}[i], path.IncomeEffect, path.MarginEffect, path.Rounding)
		}
		b.WriteString("\n先换收入时，收入差额乘上期净利率。先换利润率时，收入差额乘本期净利率。交互项因此归属不同，两条路径只说明算术关系。[E1][E2][E3][E4]\n\n")
	}
	b.WriteString("## 盈利能力与财务结构\n\n")
	for _, m := range s.Metrics[1:6] {
		fmt.Fprintf(b, "- %s 为 %s，按%s计算。%s\n", m.Name, m.Display, m.Formula, refs(s, m.Refs...))
	}
	b.WriteString("\nROE 按期初期末平均归母权益估算，与公告中的加权平均口径可能不同。经营现金流与归母净利润的差异还需核对存货以及经营性应收、应付项目。\n\n")
}

// render 报告仅从受控模板和已冻结数值生成。外部文本、用户资料只在证据面板按纯文本提供。
func render(f Frozen) (string, string) {
	r, s := f.Request, f.State
	title := s.Company + " · " + map[string]string{"READING": "资料索引", "NEWS": "新闻线索", "MARKET": "行情观察", "COMPARISON": "年度财务复核"}[s.Decision.Selected]
	if s.Filing != nil {
		title = fmt.Sprintf("%s · %d 年报对照", s.Company, s.Filing.Year)
		if s.Decision.Selected == "BRIDGE" {
			title += "与利润拆解"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n> %s\n\n%s  ·  截至 %s\n\n研究问题：%s\n\n", title, Disclaimer, s.FullCode, r.Date, r.Question)
	switch {
	case s.Filing != nil:
		focusText(&b, s)
		annualSection(&b, s)
	case s.Decision.Selected == "MARKET":
		fmt.Fprintf(&b, "## 行情区间\n\n%s[E1]\n\n", s.Evidence[0].Excerpt)
		b.WriteString("仅保留观察区间内最近 60 个有效交易日。未复权价格可能受分红、拆分等影响。\n\n")
	case s.Decision.Selected == "COMPARISON":
		b.WriteString("## 已披露的年度合并报表\n\n按三张年度报表共同覆盖的最近报告期计算。上期使用当期发布的上年年报数据，可能与本期的比较列口径不同。\n\n")
	default:
		b.WriteString("## 可供复核的线索\n\n以下为检索结果索引。请在证据面板阅读原始片段并核对上下文。入库时间或网页标注时间不能证明具体财务数字，应以正式披露原件为准。\n\n")
	}
	if s.Filing == nil && len(s.Metrics) > 0 {
		for _, m := range s.Metrics {
			fmt.Fprintf(&b, "- %s 为 %s。%s。%s\n", m.Name, m.Display, m.Formula, refs(s, m.Refs...))
		}
		b.WriteString("\n")
	}
	if slices.Contains(s.Done, contrast) {
		renderConditions(&b, s)
	}
	b.WriteString("## 证据边界\n\n")
	if len(s.Risk.Warnings) == len(s.Risk.Dimensions) {
		b.WriteString("没有足够的结构化风险证据，暂不解读综合分。\n\n")
	} else {
		fmt.Fprintf(&b, "规则评分 %s / 10，%s。缺失维度用 6 分占位，不能据此判断未来收益。%s\n\n", s.Risk.Score.StringFixed(2), s.Risk.Level, refs(s, "NET_PROFIT", "OPERATING_CASH_FLOW", "BEGINNING_EQUITY", "ENDING_EQUITY", "TOTAL_ASSETS", "TOTAL_LIABILITIES"))
	}
	for _, note := range s.Notes {
		fmt.Fprintf(&b, "- %s\n", note)
	}
	b.WriteString("\n## 引用与数据快照\n\n")
	for i, v := range s.Evidence {
		switch v.SourceType {
		case "CNINFO_ANNUAL":
			fmt.Fprintf(&b, "- [E%d] %s [查看原件](%s)\n", i+1, v.Excerpt, v.URL)
		case "TUSHARE":
			fmt.Fprintf(&b, "- [E%d] %s · %s\n", i+1, v.SourceName, v.Excerpt)
		case "WEB":
			fmt.Fprintf(&b, "- [E%d] %s 的新闻线索，链接和标题见证据面板。\n", i+1, v.AsOf[:10])
		default:
			fmt.Fprintf(&b, "- [E%d] 个人资料第 %d 页，%s 入库。原文片段详见证据面板。\n", i+1, v.Page, v.AsOf[:10])
		}
	}
	return title, b.String()
}

var refPattern = regexp.MustCompile(`\[E([0-9]+)\]`)

// CheckDraft 对齐冻结原文与待核副本，逐行定位增删改。不会把相同数字搭配错误证据判为通过。
func CheckDraft(original, draft string) Review {
	lines := func(v string) []string {
		return strings.Split(strings.TrimSpace(strings.ReplaceAll(v, "\r\n", "\n")), "\n")
	}
	a, b := lines(original), lines(draft)
	review := Review{Issues: []Issue{}}
	// 调用前已限制副本不超过 500 行，原文由有界证据集生成。
	lengths := make([][]int, len(a)+1)
	for i := range lengths {
		lengths[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lengths[i][j] = 1 + lengths[i+1][j+1]
			} else {
				lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(a) || j < len(b); {
		review.Checked++
		if i < len(a) && j < len(b) && a[i] == b[j] {
			i++
			j++
			continue
		}
		issue := Issue{Line: j + 1, Code: "FILING_VALUE"}
		switch {
		case i == len(a) || j < len(b) && lengths[i][j+1] > lengths[i+1][j]:
			issue.Actual = b[j]
			issue.Code = "ADDED"
			j++
		case j == len(b) || lengths[i+1][j] > lengths[i][j+1]:
			issue.Expected = a[i]
			issue.Code = "REMOVED"
			i++
		default:
			issue.Actual = b[j]
			issue.Expected = a[i]
			if !slices.Equal(refPattern.FindAllString(a[i], -1), refPattern.FindAllString(b[j], -1)) {
				issue.Code = "FILING_CITATION"
			}
			i++
			j++
		}
		if strings.Contains(issue.Expected, Disclaimer) || advice.MatchString(issue.Actual) {
			issue.Code = "COMPLIANCE"
		}
		review.Issues = append(review.Issues, issue)
	}
	return review
}

func equivalent(a, b any) bool {
	x, e1 := json.Marshal(a)
	y, e2 := json.Marshal(b)
	return e1 == nil && e2 == nil && bytes.Equal(x, y)
}

// evaluate 独立复算证据、指标与规则评分，在事务归档前检查报告期、引文、正文与合规。
func evaluate(f Frozen, body string) (Payload, bool) {
	r, s := f.Request, f.State
	code, etf := Security(r.Ticker)
	eligible := code != "" && code == s.FullCode && etf == s.ETF && s.ScopeIssue == "" && slices.Contains(allowed(r, etf), s.Decision.Selected) && s.Covered && hasCoverage(s) && s.Schema == Schema && s.Risk != nil && len(s.Evidence) > 0
	if s.Filing != nil {
		entry := s.Filing
		eligible = eligible && entry.Ticker == r.Ticker && (r.Year == 0 || entry.Year == r.Year) && entry.Published <= r.Date && entry.Validate(false) == nil && len(s.Evidence) >= len(fields) && equivalent(annualEvidence(entry), s.Evidence[:len(fields)])
	}
	if s.Focus != nil {
		if eligible && s.Filing != nil && s.Decision.Selected == "COMPARISON" {
			focus, extra := directAnswer(s.Filing, r.Question)
			lower, upper := len(fields), len(fields)+len(extra)
			eligible = equivalent(focus, s.Focus) && len(s.Evidence) >= upper && equivalent(extra, s.Evidence[lower:upper])
		} else {
			eligible = false
		}
	}
	seen := map[int]bool{}
	for _, match := range refPattern.FindAllStringSubmatch(body, -1) {
		index, _ := strconv.Atoi(match[1])
		seen[index] = true
		if index <= 0 || index > len(s.Evidence) {
			eligible = false
		}
	}
	for i, v := range s.Evidence {
		_, timeErr := time.Parse("2006-01-02T15:04:05", v.AsOf)
		if timeErr != nil || !seen[i+1] || v.Excerpt == "" || v.Issue != "" || len(v.AsOf) < 10 || v.AsOf[:10] > r.Date || dayOf(v.Period) == "" || dayOf(v.Period) > r.Date {
			eligible = false
		}
	}
	if s.Decision.Selected == "MARKET" {
		eligible = eligible && checkSeries(r, s) && equivalent(marketMetrics(s), s.Metrics)
	} else if financial(s) {
		eligible = eligible && (s.Filing != nil || checkStatements(r, s)) && equivalent(calculate(s), s.Metrics)
	} else if len(s.Metrics) != 0 {
		eligible = false
	}
	if wantsConditions(r.Question) && len(s.Metrics) > 0 {
		eligible = eligible && slices.Contains(s.Done, contrast) && equivalent(conditions(s), s.Conditions)
	} else if len(s.Conditions) > 0 || slices.Contains(s.Done, contrast) {
		eligible = false
	}
	eligible = eligible && equivalent(risk(s.Metrics), s.Risk)
	if eligible {
		_, expected := render(f)
		eligible = body == expected
	}
	legal := strings.Contains(body, Disclaimer) && !advice.MatchString(strings.Join(strings.Fields(body), ""))
	status := func(ok bool) string {
		if ok {
			return "PASS"
		}
		return "FAIL"
	}
	ok := eligible && legal
	return Payload{"reviewStatus": status(ok), "compliance": Payload{"status": status(legal)}, "evaluation": Payload{"status": status(eligible), "citations": len(seen), "metrics": len(s.Metrics), "version": Schema}}, ok
}
