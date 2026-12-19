package exporter

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// 使用 PDF 标准简体中文字体与 Unicode 映射。所有可变文字都编码成十六进制串。
type page struct {
	buf   strings.Builder // 本页输出内容流
	y     int             // 下一行的垂直位置
	links []link          // 本页原件跳转标注
}
type link struct {
	url string // 公开原件地址
	y   int    // 链接所在行的纵坐标
}

func (p *page) text(x, y, size int, color, s string) {
	fmt.Fprintf(&p.buf, "BT /C %d Tf %s rg 1 0 0 1 %d %d Tm <", size, color, x, y)
	for _, c := range strings.NewReplacer("·", "/", "•", "-", "−", "-").Replace(s) {
		if c > 0xffff {
			c = '□'
		}
		fmt.Fprintf(&p.buf, "%04X", c)
	}
	p.buf.WriteString("> Tj ET\n")
}

// 数字、带符号的金额和证据编号应保持完整，长标识仍需强制换行。
var tokens = regexp.MustCompile("\\[E[0-9]+\\]|[+−-]?[0-9]+(?:[.,][0-9]+)*%?|[A-Za-z]{1,24}|.")

func wrap(text string, size int) []string {
	var rows []string
	var current strings.Builder
	width := 0
	for _, token := range tokens.FindAllString(text, -1) {
		w := 0
		for _, c := range token {
			if c < 128 {
				w += size * 6
			} else {
				w += size * 10
			}
		}
		if width+w > 4940 && current.Len() > 0 {
			rows = append(rows, current.String())
			current.Reset()
			width = 0
		}
		for _, c := range token {
			unit := size * 10
			if c < 128 {
				unit = size * 6
			}
			if width+unit > 4940 {
				rows = append(rows, current.String())
				current.Reset()
				width = 0
			}
			current.WriteRune(c)
			width += unit
		}
	}
	if current.Len() > 0 {
		rows = append(rows, current.String())
	}
	return rows
}

const pine = "0.03 0.33 0.27"
const ink = "0.10 0.18 0.15"
const dim = "0.27 0.38 0.35"

// paginate 把正文、表格和原件链接排入可打印的页面。
func paginate(list []block) []*page {
	pages := []*page{}
	newPage := func() *page {
		p := &page{y: 752}
		p.text(48, 790, 11, pine, "FinSight    /    研究档案")
		p.text(48, 34, 9, dim, "仅作研究辅助，不构成投资建议。")
		p.buf.WriteString("0.7 0.82 0.78 RG 0.7 w 48 779 m 547 779 l S 48 54 m 547 54 l S\n")
		pages = append(pages, p)
		return p
	}
	p := newPage()
	for _, b := range list {
		size, leading, pre, color := 10, 17, 4, ink
		switch b.kind {
		case "title":
			size, leading, pre, color = 19, 29, 5, pine
		case "h":
			size, leading, pre, color = 13, 21, 12, pine
		case "source", "note":
			size, leading, pre, color = 9, 14, 3, dim
		case "row", "head":
			size, leading, pre = 9, 22, 0
		}
		need := leading + pre
		if b.kind == "h" || b.kind == "head" {
			need += 40
		}
		if b.link != "" {
			need += 35
		}
		if p.y-need < 60 {
			p = newPage()
		}
		p.y -= pre
		if len(b.cells) > 0 {
			if b.kind == "head" {
				fmt.Fprintf(&p.buf, "0.86 0.94 0.91 rg 48 %d 499 22 re f\n", p.y-6)
				color = pine
			} else {
				fmt.Fprintf(&p.buf, "0.87 0.92 0.90 RG 48 %d m 547 %d l S\n", p.y-6, p.y-6)
			}
			for i, cell := range b.cells {
				p.text(54+i*499/len(b.cells), p.y, size, color, cell)
			}
			p.y -= leading
			continue
		}
		for _, row := range wrap(b.text, size) {
			if p.y < 68 {
				p = newPage()
			}
			p.text(48, p.y, size, color, row)
			p.y -= leading
		}
		if b.link != "" {
			if p.y < 68 {
				p = newPage()
			}
			p.text(62, p.y, 8, pine, b.link)
			p.links = append(p.links, link{b.link, p.y})
			p.y -= 13
		}
	}
	for i, v := range pages {
		v.text(503, 34, 9, dim, fmt.Sprintf("%d / %d", i+1, len(pages)))
	}
	return pages
}

func stream(body string) string {
	return fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(body), body)
}

// toUnicode 生成中文字符映射，使导出文件可以选择和检索文字。
func toUnicode() string {
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /FS-Unicode def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for group := range 4 {
		b.WriteString("64 beginbfrange\n")
		for i := range 64 {
			x := (group*64 + i) * 256
			fmt.Fprintf(&b, "<%04X> <%04X> <%04X>\n", x, x+255, x)
		}
		b.WriteString("endbfrange\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return stream(b.String())
}

// pdf 根据分页结果写入对象、链接、交叉引用表和文件尾。
func pdf(list []block) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>", "",
		"<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light /Encoding /UniGB-UCS2-H /DescendantFonts [4 0 R] /ToUnicode 6 0 R >>",
		"<< /Type /Font /Subtype /CIDFontType0 /BaseFont /STSong-Light /CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 4 >> /FontDescriptor 5 0 R /DW 1000 /W [1 95 560] >>",
		"<< /Type /FontDescriptor /FontName /STSong-Light /Flags 6 /FontBBox [-250 -250 1200 1000] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 700 /StemV 80 >>",
		toUnicode(),
	}
	add := func(raw string) int { objects = append(objects, raw); return len(objects) }
	kids := ""
	pages := paginate(list)
	for _, p := range pages {
		id := add(stream(p.buf.String()))
		annots := ""
		for _, l := range p.links {
			n := add(fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [62 %d 503 %d] /Border [0 0 0] /A << /S /URI /URI <%X> >> >>", l.y-3, l.y+10, l.url))
			annots += fmt.Sprintf("%d 0 R ", n)
		}
		child := add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /C 3 0 R >> >> /Contents %d 0 R /Annots [%s] >>", id, annots))
		kids += fmt.Sprintf("%d 0 R ", child)
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(pages))
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	xref := []int{}
	for i, object := range objects {
		xref = append(xref, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range xref {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return buf.Bytes()
}
