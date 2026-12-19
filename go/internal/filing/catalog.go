// Package filing 按披露时点选择原件，所有业务计算使用十进制定点数。
package filing

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"regexp"
	"time"
)

//go:embed data/annual.json data/reconciliation.json
var data embed.FS

// Notice 仅含目录信息，截止日之前也不返回任何财务数字。
type Notice struct {
	Ticker    string `json:"ticker"`    // 对应的证券代码
	Company   string `json:"company"`   // 披露主体简称
	Year      int    `json:"year"`      // 报告所属年度
	Published string `json:"published"` // 实际披露日
}

// Row 以原表单位记录本年、年报中的比较列和四个单季。
type Row struct {
	Page     int      `json:"page"`     // 原表物理页码
	Current  string   `json:"current"`  // 本年金额原文
	Prior    string   `json:"prior"`    // 本年报内的上年比较数
	Quarters []string `json:"quarters"` // 按一至四季度顺序的单季值
}

// Statement 是只读原件快照。OriginalPrior 仅保存显式的调整前列。
type Statement struct {
	Notice                          // 披露主体和期间
	URL           string            `json:"url"`           // 公开原件地址，上传件不填
	SHA256        string            `json:"sha256"`        // 原件摘要
	Unit          string            `json:"unit"`          // 原表金额单位
	QuarterPage   int               `json:"quarterPage"`   // 各季度表所在页
	Rows          map[string]Row    `json:"rows"`          // 以稳定指标键索引的原始行
	ProfitLabel   string            `json:"profitLabel"`   // 归母净利润在原表中的名称
	OriginalPrior map[string]string `json:"originalPrior"` // 年报明确列出的调整前数据
}

// Catalog 的两期对照样例与研究目录分开，不能作为截止日研究的额外来源。
type Catalog struct {
	entries []Statement // 按证券和年度索引的受控样本
	example Comparison  // 仅供跨期对照的公开示例
}

var amountOrder = []string{"revenue", "profit", "cash", "totalRevenue", "cost", "assets", "liabilities", "equity"}
var labels = map[string]string{"revenue": "营业收入", "profit": "归母净利润", "cash": "经营现金流净额", "totalRevenue": "营业总收入", "cost": "营业成本", "assets": "总资产", "liabilities": "负债合计", "equity": "归母净资产", "grossMargin": "毛利率", "debtRatio": "资产负债率", "cashRatio": "经营现金流与归母净利润之比"}
var rowNames = map[string]string{"profit": "归属于上市公司股东的净利润", "cash": "经营活动产生的现金流量净额", "equity": "归属于上市公司股东的净资产"}
var sourceUnits = map[string]int32{"元": 0, "千元": 3, "百万元": 6}
var tickerRE = regexp.MustCompile(`^[0-9]{6}$`)
var digestRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var amountRE = regexp.MustCompile(`^-?[0-9]{1,24}([.][0-9]{1,8})?$`)

// Validate 校验目录和上传件的原表、币种与单季勾稽关系，拒绝不明单位。
func (f Statement) Validate(summary bool) error {
	if !tickerRE.MatchString(f.Ticker) || f.Company == "" || f.Year < 1900 || f.Year > 2199 || !digestRE.MatchString(f.SHA256) {
		return errors.New("缺少年报主体、会计年度或原件摘要")
	}
	if _, ok := sourceUnits[f.Unit]; !ok {
		return errors.New("无法确定原表人民币单位")
	}
	fields := amountOrder
	if summary {
		fields = fields[:3]
	} else {
		day, err := time.Parse(time.DateOnly, f.Published)
		if err != nil || day.Year() <= f.Year || f.QuarterPage <= 0 || !regexp.MustCompile(`^https://static\.cninfo\.com\.cn/finalpage/`+f.Published+`/[0-9]+\.PDF$`).MatchString(f.URL) {
			return errors.New("披露日期或来源无效")
		}
	}
	if len(f.Rows) != len(fields) {
		return errors.New("原表缺行")
	}
	for i, key := range fields {
		row, ok := f.Rows[key]
		if !ok || row.Page < 1 || !amountRE.MatchString(row.Current) || !amountRE.MatchString(row.Prior) {
			return fmt.Errorf("缺少可靠的%s原值", labels[key])
		}
		if val, ok := f.OriginalPrior[key]; ok && !amountRE.MatchString(val) {
			return errors.New("调整前金额格式有误")
		}
		n := 0
		if i < 3 && !summary {
			n = 4
		}
		if len(row.Quarters) != n {
			return errors.New("单季数量不符")
		}
		if n == 0 {
			continue
		}
		total := decimal.Zero
		for _, q := range row.Quarters {
			if !amountRE.MatchString(q) {
				return errors.New("季度金额错误")
			}
			total = total.Add(f.Yuan(q))
		}
		if !total.Equal(f.Yuan(row.Current)) {
			return fmt.Errorf("%s单季合计与全年不符", labels[key])
		}
	}
	return nil
}

// Yuan 将已校验的原表金额精确转换为元。
func (f Statement) Yuan(raw string) decimal.Decimal {
	return decimal.RequireFromString(raw).Shift(sourceUnits[f.Unit])
}

// Load 在启动时验证所有内嵌样本，避免录入错误扩散到报告。
func Load() (*Catalog, error) {
	read := func(name string, summary bool) ([]Statement, error) {
		b, err := data.ReadFile("data/" + name + ".json")
		if err != nil {
			return nil, err
		}
		var rows []Statement
		if err = json.Unmarshal(b, &rows); err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, s := range rows {
			id := fmt.Sprintf("%s/%d", s.Ticker, s.Year)
			if seen[id] {
				return nil, fmt.Errorf("年报重复 %s", id)
			}
			seen[id] = true
			if err := s.Validate(summary); err != nil {
				return nil, fmt.Errorf("%s %w", id, err)
			}
		}
		return rows, nil
	}
	entries, err := read("annual", false)
	if err != nil {
		return nil, err
	}
	ex, err := read("reconciliation", true)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 || len(ex) != 2 || ex[0].Ticker != "603288" || ex[0].Year != 2025 {
		return nil, errors.New("样例不完整")
	}
	ex[0].URL = "https://static.cninfo.com.cn/finalpage/2026-03-27/1225038237.PDF"
	ex[1].URL = "https://static.cninfo.com.cn/finalpage/2025-04-03/1222994233.PDF"
	pair, err := Compare(ex[0], ex[1])
	if err != nil {
		return nil, err
	}
	return &Catalog{entries, pair}, nil
}

// Notices 只返回样本目录信息，具体数字在查询时校验披露日期。
func (c *Catalog) Notices() []Notice {
	out := make([]Notice, 0, len(c.entries))
	for _, e := range c.entries {
		out = append(out, e.Notice)
	}
	return out
}

// Example 返回单独维护的公开对照示例。
func (c *Catalog) Example() Comparison { return c.example }

// Find 年度为零表示截至该日已披露的最近一期，其余年份不允许回退。
func (c *Catalog) Find(ticker string, year int, day string) (*Statement, string) {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return nil, "DATA_MISSING"
	}
	state := "DATA_MISSING"
	var pick *Statement
	for i := range c.entries {
		s := &c.entries[i]
		if s.Ticker != ticker || year != 0 && s.Year != year {
			continue
		}
		state = "NOT_DISCLOSED"
		if s.Published <= day && (pick == nil || pick.Year < s.Year) {
			pick = s
		}
	}
	if pick != nil {
		return pick, "READY"
	}
	return nil, state
}

// Snapshot 为同一次核验读取两年，比较季度需要上期原件也已披露。
func (c *Catalog) Snapshot(ticker string, year int, day string) (*Statement, []Fact, string) {
	f, state := c.Find(ticker, year, day)
	if f == nil {
		return nil, []Fact{}, state
	}
	p, _ := c.Find(ticker, f.Year-1, day)
	return f, Compute(*f, p), state
}
