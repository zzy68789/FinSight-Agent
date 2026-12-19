package agent

import (
	"slices"
	"strings"
	"testing"
)

func TestConditionalEvidence(t *testing.T) {
	r := example()
	r.Depth = "quick"
	r.Question = "从同一份年报列出盈利和经营现金流的正反条件，分别给出证据。"
	f := research(t, nil, r)
	body := reportPass(t, f)
	if !slices.Contains(f.State.Done, contrast) || len(f.State.Conditions) < 2 || !strings.Contains(body, "支持条件 · 净利率") || !strings.Contains(body, "待核风险 · 营收同比") {
		t.Fatal("未形成两侧可复核条件")
	}
	for _, c := range f.State.Conditions {
		if len(c.Refs) < 2 || !strings.Contains(body, c.Finding+refs(f.State, c.Refs...)) {
			t.Fatal("缺少就近引用")
		}
	}
	f.State.Conditions[0].Refs = []string{"NET_PROFIT"}
	_, changed := render(f)
	if _, ok := evaluate(f, changed); ok {
		t.Fatal("错误引用仍通过")
	}
	r.Question = "对比归母净利润和现金流"
	plain := research(t, nil, r)
	if slices.Contains(plain.State.Done, contrast) || len(plain.State.Conditions) > 0 {
		t.Fatal("对照任务不应增加额外工具")
	}
}

func TestMarketConditionsDoNotInventBothSides(t *testing.T) {
	req := Request{Ticker: "510300", Mode: "web", Question: "基金近期行情有哪些正反条件？", Date: "2026-03-31"}
	p := feeds(t, "510300.SH", map[string][]row{"fund_daily": {trade("20260330", "1.10"), trade("20260331", "1.20")}, "fund_nav": {}, "fund_basic": {}})
	f := research(t, p, req)
	body := reportPass(t, f)
	if len(f.State.Conditions) != 1 || !strings.Contains(body, "待核风险 · 缺少符合当前规则的证据。") {
		t.Fatal("净值缺失时不得虚构折溢价或相反信号")
	}
}
