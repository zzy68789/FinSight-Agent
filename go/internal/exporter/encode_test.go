package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"
)

const table = "# 贵州茅台 · 年报对照\n\n> 仅作研究辅助，不构成投资建议。\n\n## 年报数据\n\n| 指标 | 本期 | 证据 |\n|:--|--:|:--|\n| 营业收入 | 1688.38 亿元 | [E1] |\n"
const refURL = "https://static.cninfo.com.cn/finalpage/2026-04-17/1225114741.PDF#page=6"
const reference = "- [E1] 原始证据 [查看原件](" + refURL + ")\n"

func TestMarkdownAndWord(t *testing.T) {
	src := table + "问答中的 & 和 <文字> 要转义\n" + reference
	if _, _, err := Encode(src, "html"); err == nil {
		t.Fatal("不应执行任意格式转换")
	}
	if data, _, err := Encode(src, "md"); err != nil || string(data) != src {
		t.Fatal("Markdown 内容有改写")
	}
	data, _, err := Encode(src, "docx")
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml"} {
		f, err := archive.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		decoder := xml.NewDecoder(bytes.NewReader(raw))
		for {
			if _, err := decoder.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(name, err)
			}
		}
		if name == "word/document.xml" {
			for _, text := range []string{"&amp;", "&lt;文字&gt;", "<w:tbl>", "1688.38 亿元", refURL, "不构成投资建议"} {
				if !bytes.Contains(raw, []byte(text)) {
					t.Fatal("Word 缺少内容", text)
				}
			}
		}
	}
}

// 不依赖桌面阅读器，核对 PDF 交叉引用、分页和原件跳转。
func TestPDFStructure(t *testing.T) {
	src := table + strings.Repeat("连续数字与证据应保持完整 -108.20% [E12]\n", 130) + reference +
		"- [E2] 文字 [查看原件](https://example.invalid/misc)\n"
	data, _, err := Encode(src, "pdf")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Count(s, "/Type /Page ") < 3 || strings.Count(s, "/Subtype /Link") != 1 || !strings.Contains(s, fmt.Sprintf("<%X>", refURL)) || !strings.Contains(s, "/ToUnicode") {
		t.Fatal("分页、文字映射或链接缺失")
	}
	_, pos, found := strings.Cut(s, "startxref\n")
	if !found {
		t.Fatal("交叉引用表缺失")
	}
	index, err := strconv.Atoi(strings.Split(pos, "\n")[0])
	if err != nil || index < 0 || index >= len(s) || !strings.HasPrefix(s[index:], "xref\n") {
		t.Fatal("交叉引用表偏移量错误")
	}
	lines := strings.Split(s[index:], "\n")
	n, _ := strconv.Atoi(strings.TrimPrefix(lines[1], "0 "))
	if n < 10 {
		t.Fatal("对象数量不足")
	}
	for id := 1; id < n; id++ {
		offset, err := strconv.Atoi(strings.Fields(lines[id+2])[0])
		if err != nil || offset < 0 || offset >= index || !strings.HasPrefix(s[offset:], fmt.Sprintf("%d 0 obj\n", id)) {
			t.Fatal("对象偏移错误", id)
		}
	}
}
