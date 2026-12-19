package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

// 行情里的日期都是交易所当地日期。净值的所属日和公告日分别保存。
func validOHLC(q Quote) bool {
	if dayOf(compactDay(q.Day)) != q.Day || q.Day == "" {
		return false
	}
	for _, v := range []string{q.Open, q.High, q.Low, q.Close} {
		if !validAmount(v, true) {
			return false
		}
	}
	low, _ := decimal.NewFromString(q.Low)
	high, _ := decimal.NewFromString(q.High)
	for _, v := range []string{q.Open, q.Close} {
		val, _ := decimal.NewFromString(v)
		if val.LessThan(low) || val.GreaterThan(high) {
			return false
		}
	}
	return true
}

func optionalNumber(s string, positive bool) string {
	if validAmount(s, positive) && !strings.HasPrefix(s, "-") {
		return s
	}
	return ""
}

// prices 同一交易日出现冲突报价时舍弃该日。基金净值只与同日行情关联，缺项不影响其余数据。
func (p *Providers) prices(ctx context.Context, r Request, s State) ([]Quote, []Evidence) {
	if !p.MarketEnabled() {
		return nil, nil
	}
	from := startDate(r)
	params := row{"start_date": compactDay(from), "end_date": compactDay(r.Date)}
	api := "daily"
	if s.ETF {
		api = "fund_daily"
	}
	days := map[string]Quote{}
	for _, v := range p.query(ctx, api, s.FullCode, "trade_date,open,high,low,close,vol,amount", params) {
		day := dayOf(v["trade_date"])
		q := Quote{Day: day, Open: v["open"], High: v["high"], Low: v["low"], Close: v["close"], Volume: optionalNumber(v["vol"], false), Amount: optionalNumber(v["amount"], false)}
		if day < from || day > r.Date || !validOHLC(q) {
			continue
		}
		if old, ok := days[day]; ok && q != old {
			q = Quote{}
		}
		days[day] = q
	}
	dates := []string{}
	for d, q := range days {
		if q.Day != "" {
			dates = append(dates, d)
		}
	}
	if len(dates) == 0 {
		return nil, nil
	}
	slices.Sort(dates)
	dates = dates[max(0, len(dates)-60):]
	if s.ETF {
		params["start_date"] = compactDay(dates[0])
		for _, v := range p.query(ctx, "fund_nav", s.FullCode, "nav_date,ann_date,unit_nav,accum_nav,net_asset,total_netasset", params) {
			day, ann := dayOf(v["nav_date"]), dayOf(v["ann_date"])
			q := days[day]
			if q.Day == "" || ann < day || ann > r.Date || ann < q.NAVPublished || !validAmount(v["unit_nav"], true) {
				continue
			}
			prev := q
			q.NAV, q.NAVPublished = v["unit_nav"], ann
			q.AccumNAV = optionalNumber(v["accum_nav"], true)
			q.NetAsset = optionalNumber(v["net_asset"], true)
			q.TotalNetAsset = optionalNumber(v["total_netasset"], true)
			if prev.NAVPublished == ann && q != prev {
				// 同一公告日有冲突时，不选取任一份。允许之后的正式公告覆盖。
				q.NAV, q.AccumNAV, q.NetAsset, q.TotalNetAsset = "", "", "", ""
			}
			days[day] = q
		}
	}
	series := make([]Quote, 0, len(dates))
	for _, d := range dates {
		q := days[d]
		if q.NAV == "" {
			q.NAVPublished = ""
		}
		series = append(series, q)
	}
	out := priceEvidence(series, s.FullCode, s.ETF)
	if s.ETF {
		// 基金更名、管理人等当前主档字段不能倒推历史。只使用上市时已确定的两个日期。
		rows := p.query(ctx, "fund_basic", s.FullCode, "found_date,list_date,market", row{"market": "E"})
		if len(rows) == 1 && rows[0]["market"] == "E" {
			found, listed := dayOf(rows[0]["found_date"]), dayOf(rows[0]["list_date"])
			if found != "" && found <= listed && listed <= dates[0] {
				out = append(out, listingEvidence(s.FullCode, found, listed))
			}
		}
	}
	return series, out
}

// listingEvidence 仅记录研究时点可以确认的基金成立和上市日期。
func listingEvidence(code, found, listed string) Evidence {
	return Evidence{SourceType: "TUSHARE", SourceName: "TuShare · fund_basic", Period: compactDay(listed), Key: "FUND_LISTING", Raw: found, Normalized: found, AsOf: listed + "T00:00:00", Confidence: 1, Excerpt: fmt.Sprintf("%s 基金成立日 %s，上市日 %s。", code, found, listed)}
}

// priceEvidence 把区间和未复权口径写入可追溯的行情证据。
func priceEvidence(series []Quote, code string, etf bool) []Evidence {
	first, last := series[0], series[len(series)-1]
	api := "daily"
	if etf {
		api = "fund_daily"
	}
	out := []Evidence{{SourceType: "TUSHARE", SourceName: "TuShare · " + api, Period: compactDay(last.Day), Key: "PRICE_SERIES", Raw: last.Close, Normalized: last.Close, AsOf: last.Day + "T15:00:00", Confidence: 1, Excerpt: fmt.Sprintf("%s 从 %s 至 %s 共 %d 个交易日，首日收盘 %s 元，末日收盘 %s 元，未复权。", code, first.Day, last.Day, len(series), first.Close, last.Close)}}
	if last.NAV != "" {
		out = append(out, Evidence{SourceType: "TUSHARE", SourceName: "TuShare · fund_nav", Period: compactDay(last.Day), Key: "UNIT_NAV", Raw: last.NAV, Normalized: last.NAV, AsOf: last.NAVPublished + "T00:00:00", Confidence: 1, Excerpt: fmt.Sprintf("%s 在 %s 的单位净值为 %s 元。", code, last.Day, last.NAV)})
	}
	return out
}

// checkSeries 按冻结的交易日和净值披露日复核行情，避免回放时混入未来信息。
func checkSeries(r Request, s State) bool {
	if len(s.Quotes) < 2 || len(s.Quotes) > 60 {
		return false
	}
	from, prev := startDate(r), ""
	for _, q := range s.Quotes {
		if !validOHLC(q) || q.Day < from || q.Day > r.Date || q.Day <= prev || optionalNumber(q.Volume, false) != q.Volume || optionalNumber(q.Amount, false) != q.Amount {
			return false
		}
		prev = q.Day
		if q.NAV != "" {
			if !s.ETF || q.NAVPublished < q.Day || q.NAVPublished > r.Date || dayOf(compactDay(q.NAVPublished)) != q.NAVPublished || !validAmount(q.NAV, true) {
				return false
			}
		} else if q.NAVPublished != "" {
			return false
		}
		for _, v := range []string{q.AccumNAV, q.NetAsset, q.TotalNetAsset} {
			if v != "" && (q.NAV == "" || !validAmount(v, true)) {
				return false
			}
		}
	}
	proof := priceEvidence(s.Quotes, s.FullCode, s.ETF)
	if len(s.Evidence) > len(proof) && s.Evidence[len(proof)].Key == "FUND_LISTING" {
		v := s.Evidence[len(proof)]
		listed := dayOf(v.Period)
		if !s.ETF || v.Raw == "" || dayOf(compactDay(v.Raw)) != v.Raw || v.Raw > listed || listed > s.Quotes[0].Day {
			return false
		}
		proof = append(proof, listingEvidence(s.FullCode, v.Raw, listed))
	}
	return len(s.Evidence) >= len(proof) && equivalent(s.Evidence[:len(proof)], proof)
}
