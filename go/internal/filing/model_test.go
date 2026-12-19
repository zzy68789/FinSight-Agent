package filing

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
)

// TestLocalQwen 在本机分类进程就绪后才手动启用，不读取任何模型密钥或用户资料。
func TestLocalQwen(t *testing.T) {
	if os.Getenv("FINSIGHT_TEST_QWEN") != "1" {
		t.Skip("可选：启动本机 scripts/local-router.mjs 后启用")
	}
	model, err := choice.New("http://127.0.0.1:8322/v1/chat/completions", "Qwen3-1.7B-Q4_K_M", "")
	if err != nil {
		t.Fatal(err)
	}
	_, s, facts := sample(t)
	data, err := os.ReadFile("data/intents_test.json")
	if err != nil {
		t.Fatal(err)
	}
	var qs []struct{ Question, Expected string }
	if json.Unmarshal(data, &qs) != nil || len(qs) != 56 {
		t.Fatal("样本缺失")
	}
	counts := map[string]int{}
	var elapsed []int64
	rawCorrect, correct := 0, 0
	for i, q := range qs {
		result := Ask(t.Context(), s, facts, "READY", q.Question, model)
		d := result.Routing
		counts[d.Mode]++
		if d.Mode != "GUARD" {
			if d.Mode == "FALLBACK" || d.Input == 0 || d.Output == 0 {
				t.Fatalf("第 %d 条未成功调用本机模型", i+1)
			}
			elapsed = append(elapsed, d.Elapsed)
			if d.Proposed == q.Expected {
				rawCorrect++
			}
		}
		if d.Selected == q.Expected && (q.Expected == "NO_ANSWER") == (len(result.Values) == 0) && (q.Expected == "NO_ANSWER" || len(result.Sources) > 0) {
			correct++
		} else {
			t.Errorf("第 %d 项预期 %s，实际 %s", i+1, q.Expected, d.Selected)
		}
	}
	if len(elapsed) == 0 {
		t.Fatal("没有实际的模型调用")
	}
	slices.Sort(elapsed)
	t.Logf("匹配 %d/%d，路径 %v，模型原始提议 %d/%d，实际推理含回环请求 p50=%d ms p95=%d ms", correct, len(qs), counts, rawCorrect, len(elapsed), elapsed[(len(elapsed)-1)/2], elapsed[(len(elapsed)*95-1)/100])
}
