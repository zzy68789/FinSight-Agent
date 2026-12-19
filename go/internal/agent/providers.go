package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Providers 地址固定在服务端，不接受调用方 URL。默认不启用任何出站请求。
type Providers struct {
	client          *http.Client // 有超时且不跟随跳转的客户端
	tushare, tavily string       // 各自数据源的服务端凭据
}

// NewProviders 固定超时并禁止跳转，避免向其他服务转发凭据。
func NewProviders(tushare, tavily string) *Providers {
	return &Providers{&http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, tushare, tavily}
}

// MarketEnabled 说明是否配置了行情源，不代表拥有全部接口权限。
func (p *Providers) MarketEnabled() bool { return p != nil && p.tushare != "" }

// WebEnabled 说明是否配置了公开检索源。
func (p *Providers) WebEnabled() bool { return p != nil && p.tavily != "" }

var (
	errUnavailable = errors.New("数据源未返回有效结果")
	plainDecimal   = regexp.MustCompile(`^-?[0-9]{1,23}(?:\.[0-9]{1,10})?$`)
)

// post 限制响应体和状态码，外部错误正文不透传给用户。
func (p *Providers) post(ctx context.Context, endpoint, key string, body Payload, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return errUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 || json.Unmarshal(data, out) != nil {
		return errUnavailable
	}
	return nil
}

type row map[string]string

// query 按返回字段名组装行，只采用当前证券的数据。
func (p *Providers) query(ctx context.Context, name, code, fields string, params row) []row {
	if !p.MarketEnabled() {
		return nil
	}
	params["ts_code"] = code
	var table struct {
		Code *int `json:"code"`
		Data struct {
			Fields []string            `json:"fields"`
			Items  [][]json.RawMessage `json:"items"`
		} `json:"data"`
	}
	err := p.post(ctx, "https://api.tushare.pro", "", Payload{"api_name": name, "token": p.tushare, "params": params, "fields": "ts_code," + fields}, &table)
	if err != nil || table.Code == nil || *table.Code != 0 {
		return nil
	}
	// 拒绝名称不唯一的列，避免后面的字段静默覆盖证券或日期。
	seen := map[string]bool{}
	for _, key := range table.Data.Fields {
		if key == "" || seen[key] {
			return nil
		}
		seen[key] = true
	}
	out := []row{}
	for _, cells := range table.Data.Items {
		if len(cells) != len(table.Data.Fields) {
			continue
		}
		item := row{}
		for i, cell := range cells {
			if len(cell) > 500 || string(cell) == "null" {
				continue
			}
			val := string(cell)
			if len(cell) > 0 && cell[0] == '"' {
				if json.Unmarshal(cell, &val) != nil {
					continue
				}
			}
			item[table.Data.Fields[i]] = val
		}
		if item["ts_code"] == code {
			out = append(out, item)
		}
	}
	return out
}

func dayOf(raw string) string {
	t, e := time.Parse("20060102", raw)
	if e != nil {
		return ""
	}
	return t.Format(time.DateOnly)
}
func compactDay(raw string) string { return strings.ReplaceAll(raw, "-", "") }
func startDate(r Request) string {
	months := map[string]int{"1M": 1, "3M": 3, "6M": 6, "1Y": 12, "2Y": 24, "3Y": 36, "5Y": 60}[r.Horizon]
	end, _ := time.Parse(time.DateOnly, r.Date)
	first := end.AddDate(0, -months, 1-end.Day())
	return first.AddDate(0, 0, min(end.Day(), first.AddDate(0, 1, -1).Day())-1).Format(time.DateOnly)
}

func validAmount(s string, positive bool) bool {
	if !plainDecimal.MatchString(s) {
		return false
	}
	v, err := decimal.NewFromString(s)
	return err == nil && (!positive || v.IsPositive())
}

// annuals 仅在合并年报三张表同时覆盖的期间取数。实际公告日优先，绝不把新修订倒灌进历史。
func (p *Providers) annuals(ctx context.Context, r Request, code string) []Evidence {
	if !p.MarketEnabled() {
		return nil
	}
	end, _ := time.Parse(time.DateOnly, r.Date)
	results := map[string]map[string]row{}
	for _, api := range []struct{ name, fields string }{
		{"income", "revenue,total_revenue,oper_cost,n_income_attr_p"},
		{"balancesheet", "total_assets,total_liab,total_hldr_eqy_exc_min_int"},
		{"cashflow", "n_cashflow_act"},
	} {
		byPeriod := map[string]row{}
		for _, item := range p.query(ctx, api.name, code, "ann_date,f_ann_date,end_date,report_type,"+api.fields, row{"start_date": end.AddDate(-4, 0, 0).Format("20060102"), "end_date": compactDay(r.Date), "report_type": "1"}) {
			period := item["end_date"]
			announced := max(item["ann_date"], item["f_ann_date"])
			if item["report_type"] != "1" || !strings.HasSuffix(period, "1231") || dayOf(period) == "" || dayOf(announced) == "" || announced < period || dayOf(announced) > r.Date {
				continue
			}
			if announced == byPeriod[period]["date"] {
				item["date"] = announced
				if !equivalent(byPeriod[period], item) {
					byPeriod[period] = row{"date": announced, "conflict": "true"}
				}
			} else if announced > byPeriod[period]["date"] {
				item["date"] = announced
				byPeriod[period] = item
			}
		}
		results[api.name] = byPeriod
	}
	selected := ""
	for period := range results["income"] {
		if r.Year != 0 && period != fmt.Sprintf("%d1231", r.Year) {
			continue
		}
		if results["income"][period]["conflict"] == "" && results["balancesheet"][period]["end_date"] == period && results["cashflow"][period]["end_date"] == period {
			selected = max(selected, period)
		}
	}
	if selected == "" || annualScope(r.Question, yearOf(selected)) != "" {
		return nil
	}
	d, _ := time.Parse("20060102", selected)
	prior := d.AddDate(-1, 0, 0).Format("20060102")
	table := map[string][2]string{"revenue": {"income", "revenue"}, "totalRevenue": {"income", "total_revenue"}, "profit": {"income", "n_income_attr_p"}, "cost": {"income", "oper_cost"}, "cash": {"cashflow", "n_cashflow_act"}, "equity": {"balancesheet", "total_hldr_eqy_exc_min_int"}, "assets": {"balancesheet", "total_assets"}, "liabilities": {"balancesheet", "total_liab"}}
	evidence := []Evidence{}
	for _, f := range fields {
		period := selected
		if f.prior {
			period = prior
		}
		col := table[f.id]
		item := results[col[0]][period]
		v := item[col[1]]
		if !validAmount(v, false) {
			continue
		}
		evidence = append(evidence, statementEvidence(code, period, dayOf(item["date"]), col[0], f.key, f.label, v))
	}
	return evidence
}

func yearOf(period string) int {
	if len(period) != 8 {
		return 0
	}
	y, _ := strconv.Atoi(period[:4])
	return y
}

// statementEvidence 将归属期、披露时点和原始值一起保存，便于检查可见范围。
func statementEvidence(code, period, day, table, key, label, v string) Evidence {
	return Evidence{SourceType: "TUSHARE", SourceName: "TuShare · " + table, Period: period, Key: key, Raw: v, Normalized: v, Confidence: 1, AsOf: day + "T00:00:00", Excerpt: fmt.Sprintf("%s %s 年%s %s 元（%s 公告）", code, period[:4], label, v, day)}
}

// checkStatements 只允许同一年度和相邻的上年合并报表。相同字段不能被重复引用为另一期的依据。
func checkStatements(r Request, s State) bool {
	if len(s.Evidence) == 0 || s.Evidence[0].Key != "OPERATING_REVENUE" {
		return false
	}
	year := yearOf(s.Evidence[0].Period)
	if year < 1990 || r.Year != 0 && year != r.Year || annualScope(r.Question, year) != "" {
		return false
	}
	i := 0
	for _, f := range fields {
		if i >= len(s.Evidence) {
			break
		}
		v := s.Evidence[i]
		if v.Key != f.key {
			continue
		}
		want := year
		if f.prior {
			want--
		}
		if v.Period != fmt.Sprintf("%d1231", want) || len(v.AsOf) < 10 || dayOf(v.Period) > v.AsOf[:10] || !validAmount(v.Raw, false) {
			return false
		}
		table := "income"
		switch f.id {
		case "cash":
			table = "cashflow"
		case "equity", "assets", "liabilities":
			table = "balancesheet"
		}
		if v != statementEvidence(s.FullCode, v.Period, v.AsOf[:10], table, f.key, f.label, v.Raw) {
			return false
		}
		i++
	}
	for _, v := range s.Evidence[i:] {
		if v.SourceType == "TUSHARE" {
			return false
		}
	}
	return true
}

func short(s string, n int) string {
	text := []rune(strings.Join(strings.Fields(s), " "))
	if len(text) > n {
		return string(text[:n]) + "…"
	}
	return string(text)
}

func published(raw string) string {
	for _, pattern := range []string{time.RFC3339, time.RFC1123, time.RFC1123Z, time.DateOnly} {
		if t, err := time.Parse(pattern, raw); err == nil {
			return Today(t)
		}
	}
	return ""
}

// matchesSecurity 拒绝金额、大号编号中偶然出现的证券代码。已知公司可按全称命中。
func matchesSecurity(text, ticker, company string) bool {
	if company != "" && company != ticker && strings.Contains(text, company) {
		return true
	}
	if len(ticker) != 6 {
		return false
	}
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	for off := 0; off < len(text); {
		at := strings.Index(text[off:], ticker)
		if at < 0 {
			break
		}
		at += off
		end := at + 6
		if (at == 0 || !digit(text[at-1])) && (end == len(text) || !digit(text[end])) {
			return true
		}
		off = at + 1
	}
	return false
}

// news 只发送代码和已选主题。网页仅作待核线索，缺失发布日、重复链接或截止日后的信息一律排除。
func (p *Providers) news(ctx context.Context, r Request, s State) []Evidence {
	if !p.WebEnabled() {
		return nil
	}
	var data struct {
		Results []struct {
			Title     string `json:"title"`
			Content   string `json:"content"`
			URL       string `json:"url"`
			Published string `json:"published_date"`
		} `json:"results"`
	}
	topic := "业绩公告"
	if s.ETF {
		topic = "基金公告"
	} else if strings.Contains(r.Question, "风险") {
		topic = "风险公告"
	}
	from := startDate(r)
	err := p.post(ctx, "https://api.tavily.com/search", p.tavily, Payload{"query": r.Ticker + " " + topic, "topic": "news", "start_date": from, "end_date": r.Date, "include_published_date": true, "max_results": 8}, &data)
	if err != nil {
		return nil
	}
	out := []Evidence{}
	seen := map[string]bool{}
	for _, item := range data.Results {
		u, err := url.Parse(item.URL)
		day := published(item.Published)
		if err != nil || u.Scheme != "https" || u.User != nil || !strings.Contains(u.Hostname(), ".") || len(item.URL) > 800 || seen[item.URL] || day < from || day > r.Date {
			continue
		}
		body := short(item.Title+" "+item.Content, 280)
		if !matchesSecurity(body, r.Ticker, s.Company) {
			continue
		}
		seen[item.URL] = true
		out = append(out, Evidence{SourceType: "WEB", SourceName: short(item.Title, 60), URL: item.URL, Period: compactDay(day), Key: "NEWS_LINK", AsOf: day + "T00:00:00", Excerpt: body, Confidence: 0.5})
		if len(out) >= 3 {
			break
		}
	}
	return out
}
