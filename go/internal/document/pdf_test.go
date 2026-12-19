package document

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

func TestWorkerLimits(t *testing.T) {
	for _, item := range []struct {
		input string
		limit int
	}{{"missing", 10}, {"%PDF-", 121}, {"%PDF-", 0}, {"%PDF-" + strings.Repeat("x", MaxFile), 10}} {
		if Worker(strings.NewReader(item.input), io.Discard, item.limit, "") != ErrPDF {
			t.Fatal("未拦截超限请求")
		}
	}
	reader := New(t.TempDir())
	if _, err := reader.Pages(context.Background(), bytes.Repeat([]byte{1}, 100), 2); err != ErrPDF {
		t.Fatal("文件头未拦截")
	}
	reader.limit <- struct{}{}
	if _, err := reader.Pages(context.Background(), []byte("%PDF-"), 2); err != ErrBusy {
		t.Fatal("解析器没有限制并发")
	}
}
