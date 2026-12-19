package filing

import (
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
)

// Document 指向当前对照实际使用的原件。用户上传件不产生服务端可访问链接。
type Document struct {
	Ticker  string `json:"ticker"`  // 原件证券代码
	Company string `json:"company"` // 已核对的披露主体
	Year    int    `json:"year"`    // 报告年度
	Page    int    `json:"page"`    // 主要会计数据所在页
	Unit    string `json:"unit"`    // 原件金额单位
	SHA256  string `json:"sha256"`  // 所用文件摘要
	URL     string `json:"url"`     // 公开原件地址
}
type Item struct {
	ID               string  `json:"id"`               // 本次对照的科目键
	Name             string  `json:"name"`             // 原表科目名称
	State            string  `json:"state"`            // 比较结果及是否需复核
	Original         string  `json:"original"`         // 上年报中首次披露的金额
	BeforeAdjustment *string `json:"beforeAdjustment"` // 本年报明示的调整前数字
	Comparative      string  `json:"comparative"`      // 本年报上年比较列
	Current          string  `json:"current"`          // 本年报本年列
	DeltaYuan        string  `json:"deltaYuan"`        // 比较列与原报数差额，单位元
	ReportedRate     *string `json:"reportedRate"`     // 按本年报比较列复算的增速
	UnadjustedRate   *string `json:"unadjustedRate"`   // 改用上年原报数的增速
	Impact           *string `json:"impact"`           // 两种基数的增速差，单位百分点
}

type Comparison struct {
	Current  Document `json:"current"`  // 较新年度的原件
	Previous Document `json:"previous"` // 相邻上一年度的原件
	Rows     []Item   `json:"rows"`     // 对齐后的逐项差异
}

func document(s Statement) Document {
	page := s.Rows["revenue"].Page
	url := s.URL
	if url != "" {
		url += fmt.Sprintf("#page=%d", page)
	}
	return Document{s.Ticker, s.Company, s.Year, page, s.Unit, s.SHA256, url}
}

// Compare 按主体和年份校验两份年报。只有原报数与明确标注的调整前列相等，才将差额标为调整。
func Compare(a, b Statement) (Comparison, error) {
	if a.Year < b.Year {
		a, b = b, a
	}
	if a.Ticker != b.Ticker {
		return Comparison{}, errors.New("两份年报的证券代码不同，请选择同一家公司的文件")
	}
	if a.Year-b.Year != 1 {
		return Comparison{}, errors.New("请提供相邻两个年度的年报，不能同年或跨年")
	}
	result := Comparison{Current: document(a), Previous: document(b)}
	for _, id := range amountOrder[:3] {
		x, y := a.Rows[id], b.Rows[id]
		if x.Page < 1 || y.Page < 1 || !amountRE.MatchString(x.Current) || !amountRE.MatchString(x.Prior) || !amountRE.MatchString(y.Current) {
			return Comparison{}, errors.New("缺少可追溯的三项年度原值")
		}
		curr, base, original := a.Yuan(x.Current), a.Yuan(x.Prior), b.Yuan(y.Current)
		delta := base.Sub(original)
		item := Item{ID: id, Name: labels[id], State: "REVIEW", Original: y.Current, Comparative: x.Prior, Current: x.Current, DeltaYuan: delta.StringFixed(max(0, -delta.Exponent()))}
		before, explicit := a.OriginalPrior[id]
		if explicit {
			item.BeforeAdjustment = &before
		}
		aligned := explicit && amountRE.MatchString(before) && a.Yuan(before).Equal(original)
		if delta.IsZero() && (!explicit || aligned) {
			item.State = "SAME"
		} else if aligned {
			item.State = "ADJUSTED"
		}
		growth := pct(curr.Sub(base), base)
		var raw, impact *decimal.Decimal
		if item.State != "REVIEW" {
			raw = pct(curr.Sub(original), original)
			if raw != nil && growth != nil {
				impact = ref(growth.Sub(*raw))
			}
		}
		item.ReportedRate = show(growth, 4, 0)
		item.UnadjustedRate = show(raw, 4, 0)
		item.Impact = show(impact, 4, 0)
		result.Rows = append(result.Rows, item)
	}
	return result, nil
}
