package choice

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDecisionAllowlist(t *testing.T) {
	if _, e := New("http://example.com/api", "x", ""); e == nil {
		t.Fatal("非本机明文接口")
	}
	for _, v := range []string{"invent_tool", "PROFIT", "PROFIT plus a number"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":9,"completion_tokens":1}}`, v)
		}))
		c, e := New(server.URL, "test", "")
		if e != nil {
			t.Fatal(e)
		}
		d := c.Decide(t.Context(), "问题", "", []string{"NO_ANSWER", "PROFIT"}, "NO_ANSWER")
		server.Close()
		if (d.Selected == "PROFIT") != (v == "PROFIT") || d.Input != 9 || d.Output != 1 {
			t.Fatal(d)
		}
	}
}
