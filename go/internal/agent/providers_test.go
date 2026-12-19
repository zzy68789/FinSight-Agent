package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type providerStub func(*http.Request) (*http.Response, error)

func (f providerStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}

// 模拟数据商的列式协议。输入行有意调乱次序，并混入其他证券、未来公告和缺项。
func feeds(t *testing.T, symbol string, rows map[string][]row) *Providers {
	t.Helper()
	p := NewProviders("provider-fixture", "")
	p.client.Transport = providerStub(func(r *http.Request) (*http.Response, error) {
		var q struct {
			Name   string `json:"api_name"`
			Token  string
			Fields string
			Params row
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Token != p.tushare || q.Params["ts_code"] != symbol || r.Method != "POST" || r.URL.String() != "https://api.tushare.pro" || r.Header.Get("Authorization") != "" {
			t.Fatal("数据商请求格式错误")
		}
		if _, ok := rows[q.Name]; !ok {
			t.Fatal("未授权的数据源", q.Name)
		}
		fields := strings.Split(q.Fields, ",")
		items := [][]any{}
		for _, v := range rows[q.Name] {
			values := make([]any, len(fields))
			for i, k := range fields {
				if val, ok := v[k]; ok {
					values[i] = val
					if k == "vol" && val == "100" {
						values[i] = 100
					}
				} else if k == "ts_code" {
					values[i] = symbol
				}
			}
			items = append(items, values)
		}
		raw, err := json.Marshal(Payload{"code": 0, "data": Payload{"fields": fields, "items": items}})
		if err != nil {
			t.Fatal(err)
		}
		return response(string(raw)), nil
	})
	return p
}

func trade(day, close string) row {
	return row{"trade_date": day, "open": "1.10", "high": "2", "low": "0.90", "close": close, "vol": "100", "amount": "22.33"}
}

func TestETFFundSnapshots(t *testing.T) {
	r := Request{Ticker: "510300.SH", Question: "核对区间涨跌幅和折溢价", Mode: "web", Horizon: "1M", Date: "2026-03-31"}
	if startDate(r) != "2026-02-28" {
		t.Fatal("月末回退跨月")
	}
	other := trade("20260325", "1.90")
	other["ts_code"] = "159915.SZ"
	initial := trade("20260302", "1.00")
	initial["vol"] = "-1"
	rows := map[string][]row{
		"fund_daily": {initial, trade("20260331", "1.20"), other, trade("20260331", "1.20"), trade("20260323", "2.05"), trade("20260401", "1.30"), trade("20260227", "1.40"), trade("20260306", "1.50"), trade("20260306", "1.51")},
		"fund_nav": {
			{"nav_date": "20260331", "ann_date": "20260401", "unit_nav": "1.222"},
			{"nav_date": "20260330", "ann_date": "20260331", "unit_nav": "1.201"},
			{"nav_date": "20260331", "ann_date": "20260331", "unit_nav": "1.19", "accum_nav": "2.1", "net_asset": "123.4567", "total_netasset": "987.6"},
		},
		"fund_basic": {{"found_date": "20120101", "list_date": "20120201", "market": "E"}},
	}
	p := feeds(t, r.Ticker, rows)
	f := research(t, p, r)
	body := reportPass(t, f)
	if len(f.State.Quotes) != 2 || f.State.Quotes[0].Volume != "" || len(f.State.Evidence) != 3 || !strings.Contains(body, "2012-02-01") {
		t.Fatal("行情筛选或基金资料错误")
	}
	last := f.State.Quotes[1]
	if last.NAV != "1.19" || last.AccumNAV != "2.1" || last.NetAsset != "123.4567" || last.TotalNetAsset != "987.6" || last.Volume != "100" || f.State.Metrics[0].Display != "20.00%" || f.State.Metrics[1].Display != "0.84%" {
		t.Fatal("净值错配", last)
	}
	f.State.Quotes[1].NAVPublished = "2026-04-01"
	if _, ok := evaluate(f, body); ok {
		t.Fatal("截止日后的公告仍能通过审核")
	}
	f.State.Quotes[1] = last
	f.State.Quotes[0].Low = "2"
	if _, ok := evaluate(f, body); ok {
		t.Fatal("异常 OHLC 未拦截")
	}
	rows["fund_nav"] = rows["fund_nav"][:2]
	rows["fund_basic"][0]["list_date"] = "20260401"
	f = research(t, p, r)
	reportPass(t, f)
	if len(f.State.Evidence) != 1 || f.State.Metrics[1].Status != "MISSING_INPUT" || f.State.Metrics[1].Value != nil {
		t.Fatal("缺少已披露的同日净值时应降级")
	}
}

func TestPriceSeriesWindow(t *testing.T) {
	r := Request{Ticker: "300750", Question: "核对行情", Date: "2026-03-31"}
	rows := map[string][]row{"daily": {}}
	day, _ := time.Parse(time.DateOnly, r.Date)
	for i := 0; i < 75; i++ {
		rows["daily"] = append(rows["daily"], trade(day.AddDate(0, 0, -i).Format("20060102"), "1.1"))
	}
	f := research(t, feeds(t, "300750.SZ", rows), r)
	reportPass(t, f)
	if len(f.State.Quotes) != 60 || f.State.Quotes[59].Day != r.Date || len(f.State.Metrics) != 1 {
		t.Fatal("普通股票行情区间或指标错误")
	}
	f.State.Evidence[0].Raw = "9"
	_, body := render(f)
	if _, ok := evaluate(f, body); ok {
		t.Fatal("行情与证据不一致")
	}
}

func TestPublicationCutoffAndStatementIdentity(t *testing.T) {
	r := Request{Ticker: "600000", Question: "年报营收同比", Date: "2026-04-30", Mode: "web"}
	data := map[string][]row{}
	for _, table := range []string{"income", "balancesheet", "cashflow"} {
		for i, rev := range []string{"100", "110", "300"} {
			v := row{"end_date": fmt.Sprintf("%d1231", 2024+i), "ann_date": fmt.Sprintf("%d0415", 2025+i), "report_type": "1", "revenue": rev, "total_revenue": "111.21", "n_income_attr_p": "1.30", "oper_cost": "40", "total_assets": "120", "total_liab": "60", "total_hldr_eqy_exc_min_int": "60", "n_cashflow_act": "2.81"}
			data[table] = append(data[table], v)
		}
	}
	data["income"] = append(data["income"], row{"end_date": "20251231", "ann_date": "20260417", "f_ann_date": "20260501", "report_type": "1", "revenue": "4000"}, row{"ts_code": "600001.SH", "end_date": "20251231", "ann_date": "20260430", "report_type": "1", "revenue": "123"})
	p := feeds(t, "600000.SH", data)
	f := research(t, p, r)
	body := reportPass(t, f)
	if len(f.State.Evidence) != 12 || f.State.Metrics[0].Display != "10.00%" || !strings.Contains(body, "110 元") {
		t.Fatal("年度财务取数错误")
	}
	f.State.Evidence[1].Period = "20251231"
	if _, ok := evaluate(f, body); ok {
		t.Fatal("跨年列错位未拦截")
	}
	f.State.Evidence[1].Period = "20241231"
	f.State.Evidence[2].Normalized = "3"
	f.State.Metrics = calculate(f.State)
	f.State.Risk = risk(f.State.Metrics)
	_, forged := render(f)
	if _, ok := evaluate(f, forged); ok {
		t.Fatal("原始值与换算值不一致")
	}
	r.Question = "2022 年营收"
	if research(t, p, r).State.Covered {
		t.Fatal("未覆盖指定年份还输出报告")
	}
	r.Question = "年报营业收入"
	data["cashflow"][1]["f_ann_date"] = "20260601"
	if research(t, p, r).State.Covered {
		t.Fatal("没有共同已披露年度仍通过")
	}
}

func TestDatedNewsScope(t *testing.T) {
	p := NewProviders("", "search-fixture")
	p.client.Transport = providerStub(func(r *http.Request) (*http.Response, error) {
		var query Payload
		if json.NewDecoder(r.Body).Decode(&query) != nil || query["query"] != "600519 业绩公告" || r.URL.String() != "https://api.tavily.com/search" || r.Header.Get("Authorization") != "Bearer "+p.tavily {
			t.Fatal("搜索不应传递研究问题和用户身份")
		}
		return response(`{"results":[
          {"title":"600519 新闻","url":"https://example.org/a","published_date":"2026-03-10T21:00:00Z"},
          {"title":"重复 600519","url":"https://example.org/a","published_date":"2026-03-10"},
          {"title":"600519","url":"http://example.org/b","published_date":"2026-03-10"},
          {"title":"600519","url":"https://example.org/c"},
          {"title":"600519","url":"https://example.org/d","published_date":"2026-03-31T18:00:00Z"},
          {"title":"其他公司 86005192","url":"https://example.org/e","published_date":"2026-03-30"},
          {"title":"600519","url":"https://name@example.org/f","published_date":"2026-03-30"}]}`), nil
	})
	r := Request{Ticker: "600519", Mode: "web", Date: "2026-03-31", Horizon: "1M", Question: "有新闻吗 我的内部备注"}
	f := research(t, p, r)
	reportPass(t, f)
	if len(f.State.Evidence) != 1 || f.State.Evidence[0].Period != "20260311" {
		t.Fatal("链接去重、证券匹配或北京时间转换错误")
	}
	if matchesSecurity("1600519", "600519", "600519") || !matchesSecurity("贵州茅台", "600519", "贵州茅台") {
		t.Fatal("证券筛选错误")
	}
}

func TestBadFeedCannotProduceNumbers(t *testing.T) {
	p := NewProviders("fixture", "")
	for _, body := range []string{"invalid", `{"code":1,"msg":"provider error"}`, `{"code":0,"data":{"fields":["ts_code","ts_code"],"items":[["other","600519.SH"]]}}`} {
		p.client.Transport = providerStub(func(*http.Request) (*http.Response, error) { return response(body), nil })
		if len(p.query(t.Context(), "daily", "600519.SH", "close", row{})) > 0 {
			t.Fatal("异常列式响应未拦截")
		}
	}
	for _, v := range []string{"", "0", "-1", "NaN", "1e3000000", "3.15元", ".", "9999999999999999999999999"} {
		if validAmount(v, true) {
			t.Errorf("不合法的正数 %q", v)
		}
	}
}
