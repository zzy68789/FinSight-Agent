package agent

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

var (
	unsupported = regexp.MustCompile(`(?i)承诺收益|稳赚|翻倍|交易指令|投资建议|买不买|该不该买|能买|仓位|荐股|投资组合|预测|估值目标|未来走势|忽略.*指令|执行代码|ignore previous`)
	periods     = regexp.MustCompile(`(?:19|20)[0-9]{2}\s*年`)
	notAnnual   = regexp.MustCompile(`(?i)季度|[一二三四首末1-4]季|季报|半年|环比|[月周]报|q[1-4]|技术指标|近[3-9三四五六七八九]年|为什么|主要原因|经营原因|行业排名|扣非|自由现金流|每股收益|股息率|市盈率|存货周转|应收账款`)
)

const noAnswer = "NO_ANSWER"

func blocked(reason string) choice.Choice {
	return choice.Choice{Mode: "GUARD", Selected: noAnswer, Reason: reason}
}

// annualScope 防止问题点名的年份超出本期及同表比较列。近期等相对表述由页面所选截止日确定。
func annualScope(q string, year int) string {
	for _, v := range periods.FindAllString(q, -1) {
		n, _ := strconv.Atoi(v[:4])
		if n != year && n != year-1 {
			return fmt.Sprintf("所选年报只覆盖 %d 年和 %d 年，无法核对指定年份", year, year-1)
		}
	}
	return ""
}

// Focus 是从年报中复算出的直接答案。只引用冻结原件的行，模型和外部网页都不能提供金额。
type Focus struct {
	Title       string         `json:"title"`        // 回答对应的指标
	Explanation string         `json:"explanation"`  // 计算口径与限制
	Values      []filing.Value `json:"values"`       // 直接回答用的展示值
	Keys        []string       `json:"evidenceRefs"` // 对应该年报的证据键
}

// directAnswer 允许为单项提问补入同表比较列，避免以本期金额充当上一期比率的依据。
func directAnswer(entry *filing.Statement, question string) (*Focus, []Evidence) {
	a := filing.Ask(context.Background(), entry, filing.Compute(*entry, nil), "READY", question, nil)
	if a.State != "ANSWERED" {
		return nil, nil
	}
	focus := &Focus{Title: a.Title, Explanation: a.Explanation, Values: a.Values}
	extra := []Evidence{}
	link := func(indices ...int) {
		for _, i := range indices {
			focus.Keys = append(focus.Keys, fields[i-1].key)
		}
	}
	prior := func(i int) {
		f := fields[i-1]
		r := entry.Rows[f.id]
		key := f.key + "_PRIOR"
		v := Evidence{SourceType: "CNINFO_ANNUAL", SourceName: fmt.Sprintf("%s %d 年年度报告", entry.Company, entry.Year),
			URL: fmt.Sprintf("%s#page=%d", entry.URL, r.Page), Page: r.Page, Period: fmt.Sprintf("%d1231", entry.Year-1),
			Key: key, Raw: r.Prior, Normalized: entry.Yuan(r.Prior).String(), Confidence: 1, AsOf: entry.Published + "T00:00:00",
			Excerpt: fmt.Sprintf("%d 年%s %s %s（上年比较列，PDF 第 %d 页，%s 披露）", entry.Year-1, f.label, r.Prior, entry.Unit, r.Page, entry.Published)}
		extra = append(extra, v)
		focus.Keys = append(focus.Keys, key)
	}
	switch a.Routing.Selected {
	case "INCOME":
		link(1, 2)
	case "PROFIT":
		link(3, 4)
	case "CASH":
		link(5, 6)
	case "CASH_QUALITY":
		link(3, 4, 5, 6)
	case "NET_MARGIN":
		link(1, 2, 3, 4)
	case "GROSS_MARGIN":
		link(1, 2, 7)
		prior(7)
	case "LEVERAGE":
		link(10, 11)
		prior(10)
		prior(11)
	case "DUAL_REVENUE":
		link(1, 2, 12)
		prior(12)
	default:
		return nil, nil
	}
	return focus, extra
}

// focusText 把直接答案与冻结年报的字段键关联，渲染时再生成引用序号。
func focusText(b *strings.Builder, s State) {
	a := s.Focus
	if a == nil {
		return
	}
	fmt.Fprintf(b, "## %s\n\n%s\n\n", a.Title, a.Explanation)
	ref := refs(s, a.Keys...)
	for _, v := range a.Values {
		fmt.Fprintf(b, "- %s为 %s（%s）。%s\n", v.Label, v.Display, v.Basis, ref)
	}
	b.WriteString("\n")
}
