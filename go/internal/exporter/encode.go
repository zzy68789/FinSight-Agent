// Package exporter 处理受控报告模板，不解释用户提供的 HTML、脚本或任意外部资源。
package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Encode 从同一份审查通过的正文生成 Markdown、Word 或 PDF。
func Encode(body, format string) ([]byte, string, error) {
	switch format {
	case "md":
		return []byte(body), "text/markdown; charset=utf-8", nil
	case "pdf":
		return pdf(blocks(body)), "application/pdf", nil
	case "docx":
		data, err := docx(blocks(body))
		return data, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", err
	}
	return nil, "", errors.New("不支持的报告格式")
}

type block struct {
	kind, text, link string   // 结构类别、可见文字与可选的原件地址
	cells            []string // 表格行的单元格
}

var sourcePattern = regexp.MustCompile(` \[查看原件\]\((https://static\.cninfo\.com\.cn/[^)]+)\)$`)

// blocks 只识别报告模板支持的正文、标题、引用和表格。
func blocks(body string) []block {
	rows := []block{}
	for _, line := range strings.Split(body, "\n") {
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "|:--") {
			continue
		}
		b := block{kind: "p", text: text}
		switch {
		case strings.HasPrefix(text, "# "):
			b.kind = "title"
			b.text = text[2:]
		case strings.HasPrefix(text, "## "):
			b.kind = "h"
			b.text = text[3:]
		case strings.HasPrefix(text, "> "):
			b.kind = "note"
			b.text = text[2:]
		case strings.HasPrefix(text, "|") && strings.HasSuffix(text, "|"):
			b.kind = "row"
			if len(rows) == 0 || rows[len(rows)-1].kind != "row" && rows[len(rows)-1].kind != "head" {
				b.kind = "head"
			}
			for _, v := range strings.Split(strings.Trim(text, "|"), "|") {
				b.cells = append(b.cells, strings.TrimSpace(v))
			}
			b.text = strings.Join(b.cells, "    ")
		case strings.HasPrefix(text, "- "):
			b.text = "• " + text[2:]
			if strings.HasPrefix(text, "- [E") {
				b.kind = "source"
			}
			if m := sourcePattern.FindStringSubmatch(text); m != nil {
				b.link = m[1]
				b.text = strings.TrimSuffix(b.text, m[0])
			}
		}
		rows = append(rows, b)
	}
	return rows
}

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func paragraph(text, kind string) string {
	size, color, bold := "21", "253D37", ""
	switch kind {
	case "title":
		size, color, bold = "36", "103D32", "<w:b/>"
	case "h":
		size, color, bold = "26", "0B6654", "<w:b/>"
	case "head":
		size, color, bold = "19", "105A48", "<w:b/>"
	case "row":
		size = "19"
	case "source", "note":
		size, color = "18", "526961"
	}
	return fmt.Sprintf(`<w:p><w:pPr><w:spacing w:before="70" w:after="75" w:line="320" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial" w:eastAsia="Microsoft YaHei"/>%s<w:color w:val="%s"/><w:sz w:val="%s"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, bold, color, size, escape(text))
}

// docx 输出无需宏的 OOXML，表格使用真实单元格，原件保留可复制的完整 URL。
func docx(list []block) ([]byte, error) {
	const header = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	var text strings.Builder
	text.WriteString(header + `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	text.WriteString(paragraph("FINSIGHT    /    研究档案", "note"))
	table := false
	for _, b := range list {
		if len(b.cells) > 0 {
			if !table {
				text.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="9600" w:type="dxa"/><w:tblBorders><w:bottom w:val="single" w:sz="4" w:color="BDD8D0"/><w:insideH w:val="single" w:sz="4" w:color="DCEAE6"/></w:tblBorders></w:tblPr><w:tblGrid>`)
				for range b.cells {
					fmt.Fprintf(&text, `<w:gridCol w:w="%d"/>`, 9600/len(b.cells))
				}
				text.WriteString("</w:tblGrid>")
				table = true
			}
			text.WriteString("<w:tr>")
			for _, v := range b.cells {
				fmt.Fprintf(&text, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>`, 9600/len(b.cells))
				if b.kind == "head" {
					text.WriteString(`<w:shd w:fill="E0F0EB"/>`)
				}
				text.WriteString("</w:tcPr>" + paragraph(v, b.kind) + "</w:tc>")
			}
			text.WriteString("</w:tr>")
		} else {
			if table {
				text.WriteString("</w:tbl>")
				table = false
			}
			text.WriteString(paragraph(b.text, b.kind))
			if b.link != "" {
				text.WriteString(paragraph(b.link, "note"))
			}
		}
	}
	if table {
		text.WriteString("</w:tbl>")
	}
	text.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1120" w:right="1100" w:bottom="1120" w:left="1100"/></w:sectPr></w:body></w:document>`)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, entry := range [][2]string{
		{"[Content_Types].xml", header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", text.String()},
	} {
		f, err := z.Create(entry[0])
		if err != nil {
			return nil, err
		}
		if _, err = f.Write([]byte(entry[1])); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
