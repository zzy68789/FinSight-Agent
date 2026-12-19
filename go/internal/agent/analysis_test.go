package agent

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

// 用和工作协程相同的决策及工具执行逻辑，隔离网络和数据库时也可以测试业务门槛。
func research(t *testing.T, p *Providers, r Request) Frozen {
	t.Helper()
	if err := r.Normalize(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	catalog, err := filing.Load()
	if err != nil {
		t.Fatal(err)
	}
	e := New(nil, catalog, nil, p)
	code, etf := Security(r.Ticker)
	f := Frozen{r, State{Schema: Schema, Company: r.Ticker, FullCode: code, ETF: etf, Done: []string{}, Evidence: []Evidence{}, Metrics: []Metric{}, Notes: []string{}}}
	d := e.decide(t.Context(), r, etf)
	for {
		tool := next(r, f.State)
		if tool == "" {
			return f
		}
		if len(f.State.Done) >= r.Budget.Turns || slices.Contains(f.State.Done, tool) {
			t.Fatalf("重复或超过预算: %v + %s", f.State.Done, tool)
		}
		state, _, err := e.observe(t.Context(), 1, f, Action{tool, r.Ticker, r.Year, r.Date, d})
		if err != nil {
			t.Fatal(err)
		}
		f.State = state
	}
}

func reportPass(t *testing.T, f Frozen) string {
	t.Helper()
	if !f.State.Covered || f.State.Risk == nil {
		t.Fatalf("必要证据缺失 %v, %v", f.State.Done, f.State.Notes)
	}
	_, body := render(f)
	if _, ok := evaluate(f, body); !ok {
		t.Fatalf("复算失败 %s", f.State.Decision.Selected)
	}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.Digest(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeFrozen(1, raw, d[:], body); err != nil {
		t.Fatal("持久化后无法复核", err)
	}
	if _, err = DecodeFrozen(2, raw, d[:], body); err == nil {
		t.Fatal("不能跨用户复用冻结快照")
	}
	return body
}

func TestRequestBudgets(t *testing.T) {
	clock := time.Date(2026, 4, 16, 16, 0, 0, 0, time.UTC)
	for _, in := range []string{"600519.SZ", "123456", "510300.SZ", "abcdef", "600519.SH.SH", "600519.", "01012", "1234567", "800000"} {
		if code, _ := Security(in); code != "" {
			t.Errorf("不应接受 %q", in)
		}
	}
	for in, out := range map[string]string{"600519": "600519.SH", "000333.sz": "000333.SZ", "300750": "300750.SZ", "510300": "510300.SH", "159915": "159915.SZ", "180001": "180001.SZ", "160001": "160001.SZ"} {
		if code, _ := Security(in); code != out {
			t.Errorf("证券映射 %s %s", in, code)
		}
	}
	r := Request{Ticker: "600519.sh", Question: "营业收入", Depth: "quick", Budget: Budget{999, 2, 1000}}
	if err := r.Normalize(clock); err != nil || r.Date != "2026-04-17" || r.Ticker != "600519" || r.Budget != (Budget{6, 2, 60}) {
		t.Fatal(err, r)
	}
	for _, question := range []string{" ", "买 入 标的", "保证收益", "sＥＬＬ", "<script>", "[E1]", "多行\n输入", strings.Repeat("收", 501)} {
		r := example()
		r.Question = question
		if r.Normalize(clock) == nil {
			t.Errorf("不应接受 %q", question)
		}
	}
	for _, date := range []string{"2026-04-18", "2024-02-30", "2026-04-17 12:00:00"} {
		r := example()
		r.Date = date
		if r.Normalize(clock) == nil {
			t.Error("日期", date)
		}
	}
}

func TestScopeAndPeriodGuard(t *testing.T) {
	for _, q := range []string{"查询美的集团的收入", "000333 年报", "复核 2022 年归母净利润", "查询最近季度营收", "盈利增长的主要原因", "昨日行情", "新闻公告", "检索我的资料", "预测未来净利润", "今天的天气如何"} {
		r := example()
		r.Question = q
		f := research(t, nil, r)
		if f.State.Covered || len(f.State.Notes) == 0 || slices.Contains(f.State.Done, metrics) {
			t.Errorf("%q 不应产出报告 %v", q, f.State.Done)
		}
	}
	r := example()
	r.Date = "2026-04-16"
	f := research(t, nil, r)
	if f.State.Filing != nil || len(f.State.Evidence) > 0 || f.State.Covered {
		t.Error("未披露证据泄漏")
	}
	r.Year = 0
	f = research(t, nil, r)
	if f.State.Filing.Year != 2024 {
		t.Error("最新已披露年报选错")
	}
	reportPass(t, f)
}

func TestDirectAnnualAnswers(t *testing.T) {
	for _, v := range []struct {
		question, want string
		count          int
	}{
		{"营业收入减少多少亿元？", "-20.61 亿元", 12}, {"毛利率同比变动了几个百分点？", "-0.75 个百分点", 13},
		{"比较两年的资产负债率", "负债合计 ÷ 总资产", 14}, {"归母净利润和经营现金流同向吗", "同向变化", 12},
		{"营业总收入与营业收入有多少差额？", "本期差额", 13}, {"归母净利润变动多少？", "-39.08 亿元", 12},
	} {
		r := example()
		r.Question = v.question
		f := research(t, nil, r)
		if f.State.Focus == nil || len(f.State.Evidence) != v.count {
			t.Fatalf("%s 焦点或比较列缺失 %+v %v", v.question, f.State.Focus, f.State.Notes)
		}
		body := reportPass(t, f)
		if !strings.Contains(body, v.want) {
			t.Errorf("%s 未给出 %s", v.question, v.want)
		}
		f.State.Focus.Values[0].Display = "0.00"
		_, forged := render(f)
		if _, ok := evaluate(f, forged); ok {
			t.Fatal("未拦截直接答案篡改")
		}
	}
}

func TestMetricBoundariesAndReview(t *testing.T) {
	r := example()
	r.Question = "拆解利润变动"
	f := research(t, nil, r)
	body := reportPass(t, f)
	if len(f.State.Metrics) != 13 || f.State.Metrics[8].Display != "-39.08 亿元" || len(f.State.Risk.Warnings) != 4 {
		t.Fatal("拆解或缺失维度错误")
	}
	for _, v := range []struct{ from, to, code string }{{"[E1]", "[E100]", "FILING_CITATION"}, {"1688.38", "100.01", "FILING_VALUE"}, {Disclaimer, "保证收益", "COMPLIANCE"}} {
		draft := strings.Replace(body, v.from, v.to, 1)
		if _, ok := evaluate(f, draft); ok {
			t.Fatal(v.code)
		}
		review := CheckDraft(body, draft)
		if len(review.Issues) != 1 || review.Issues[0].Code != v.code {
			t.Fatal(v, review)
		}
	}
	f.State.Metrics[0].Display = "1.00%"
	if _, ok := evaluate(f, body); ok {
		t.Fatal("内部指标显示值未经复算")
	}
	s := f.State
	s.Evidence[1].Normalized = "0"
	s.Evidence[3].Normalized = "-1"
	s.Evidence[5].Normalized = ""
	got := calculate(s)
	for _, i := range []int{0, 6, 7} {
		m := got[i]
		if m.Value != nil || m.Status != "MISSING_INPUT" || m.Display != "—" {
			t.Fatal("不可比的基数被当作有效值")
		}
	}
	if x := risk(nil); len(x.Warnings) != 5 || !x.Score.Equal(decimal.NewFromInt(6)) {
		t.Fatal("无数据不应显示低风险")
	}
}

func TestToolPolicy(t *testing.T) {
	e := New(nil, nil, nil, nil)
	r := example()
	for _, tool := range []string{market, news, webFinance, documents, "invalid"} {
		f := Frozen{Request: r, State: State{Decision: choice.Choice{Selected: "COMPARISON"}}}
		if _, _, err := e.observe(context.Background(), 1, f, Action{tool, r.Ticker, r.Year, r.Date, f.State.Decision}); err != errAction {
			t.Errorf("%s %v", tool, err)
		}
	}
}

func TestLocalPlanner(t *testing.T) {
	if os.Getenv("FINSIGHT_TEST_QWEN") != "1" {
		t.Skip("仅供本地模型联调")
	}
	model, err := choice.New("http://127.0.0.1:8322/v1/chat/completions", "Qwen3-1.7B-Q4_K_M", "")
	if err != nil {
		t.Fatal(err)
	}
	e := New(nil, nil, model, nil)
	for _, v := range []struct {
		mode, q, goal string
		model         bool
	}{
		{"filing", "拆解利润变化", "BRIDGE", true}, {"filing", "对照营业收入", "COMPARISON", true},
		{"web", "查看行情", "MARKET", true}, {"hybrid", "检索公告", "NEWS", true},
		{"document", "私有资料", "READING", false}, {"filing", "其他证券 000333 股价", "NO_ANSWER", false},
	} {
		d := e.decide(t.Context(), Request{Ticker: "600519", Mode: v.mode, Question: v.q}, false)
		called := d.Mode == "MODEL" || d.Mode == "CHECKED"
		if called != v.model || d.Selected != v.goal || d.Mode == "FALLBACK" {
			t.Error(v.mode, d)
		}
		t.Log(v.mode, d.Mode, d.Proposed, d.Selected)
	}
}
