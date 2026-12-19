package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// 中文按相邻双字，代码与英文按连续词元。仅统计问题中出现的词，限制单次检索的内存。
func terms(text string, add func(string)) {
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			add(word.String())
			word.Reset()
		}
	}
	var last rune
	for _, r := range strings.ToLower(norm.NFKC.String(text)) {
		if unicode.Is(unicode.Han, r) {
			flush()
			if last != 0 {
				add(string([]rune{last, r}))
			}
			last = r
		} else {
			last = 0
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				word.WriteRune(r)
			} else {
				flush()
			}
		}
	}
	flush()
}

type passage struct {
	content, name, kind, day string         // 原文、文档名、来源类型和入库日
	id                       int64          // 文档编号
	page, length             int            // 物理页码与分词长度
	tf                       map[string]int // 页内词频
	score                    float64        // 本次查询的 BM25 得分
}

// rank 先用证券代码/公司简称验证文档归属，再按页排名。归属只在文档级判断，不能把同一账号下的别家公司材料并入。
func (e *Engine) rank(ctx context.Context, owner int64, r Request, s State) ([]Evidence, error) {
	rows, err := e.DB.QueryContext(ctx, `SELECT id,name,pages,report_id IS NOT NULL,created_at FROM fs_documents
 WHERE owner_id=? AND created_at < TIMESTAMPADD(HOUR,16,CAST(? AS DATETIME)) ORDER BY id DESC LIMIT 24`, owner, r.Date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	wanted := map[string]bool{r.Ticker: true}
	terms(r.Question, func(k string) {
		if len(wanted) < 80 {
			wanted[k] = true
		}
	})
	df := map[string]int{}
	docs := []passage{}
	total := 0
	for rows.Next() {
		var p passage
		var raw []byte
		var report bool
		var created time.Time
		if err = rows.Scan(&p.id, &p.name, &raw, &report, &created); err != nil {
			return nil, err
		}
		if !matchesSecurity(string(raw), r.Ticker, s.Company) {
			continue
		}
		p.day = Today(created)
		p.kind = "PRIVATE_PDF"
		if report {
			p.kind = "PRIVATE_REPORT"
		}
		var pages []string
		if err = json.Unmarshal(raw, &pages); err != nil {
			return nil, err
		}
		for i, page := range pages {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			p.page = i + 1
			p.length = 0
			p.tf = map[string]int{}
			terms(page, func(k string) {
				p.length++
				if wanted[k] {
					p.tf[k]++
				}
			})
			if p.length == 0 {
				continue
			}
			for k := range p.tf {
				df[k]++
			}
			total += p.length
			p.content = page
			docs = append(docs, p)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	out := []Evidence{}
	if len(docs) == 0 {
		return out, nil
	}
	avg := float64(total) / float64(len(docs))
	keys := make([]string, 0, len(wanted))
	for k := range wanted {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for i, p := range docs {
		for _, k := range keys {
			tf := float64(p.tf[k])
			if tf == 0 {
				continue
			}
			idf := math.Log1p((float64(len(docs)-df[k]) + 0.5) / (float64(df[k]) + 0.5))
			docs[i].score += idf * (tf * 2.2) / (tf + 1.2*(0.25+0.75*float64(p.length)/avg))
		}
	}
	slices.SortStableFunc(docs, func(a, b passage) int {
		if a.score > b.score {
			return -1
		}
		if b.score > a.score {
			return 1
		}
		return 0
	})
	for _, p := range docs {
		if p.score < 0.01 {
			break
		}
		text := []rune(p.content)
		index := len(text)
		for k := range p.tf {
			if j := strings.Index(p.content, k); j >= 0 {
				index = min(index, len([]rune(p.content[:j])))
			}
		}
		if index == len(text) {
			index = 0
		}
		start := max(0, index-60)
		out = append(out, Evidence{SourceType: p.kind, SourceName: p.name, Page: p.page, Period: compactDay(p.day), Key: fmt.Sprintf("DOC_%d_%d", p.id, p.page), AsOf: p.day + "T00:00:00", Excerpt: short(string(text[start:]), 320), Score: math.Round(p.score*10000) / 10000, Confidence: 0.6})
		if len(out) == 4 {
			break
		}
	}
	return out, nil
}
