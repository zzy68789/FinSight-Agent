package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

const (
	resolve    = "resolve_security"
	annual     = "get_annual_filing"
	webFinance = "get_published_statements"
	market     = "get_market_series"
	documents  = "search_private_documents"
	news       = "search_dated_news"
	metrics    = "calculate_financial_metrics"
	bridge     = "decompose_profit_change"
	assess     = "assess_financial_risk"
	contrast   = "build_bull_bear_cases"
	coverage   = "check_evidence_coverage"
)

func mentions(q string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(q, w) {
			return true
		}
	}
	return false
}

// allowed 根据证券类型和数据范围收窄可供选择的目标。
func allowed(r Request, etf bool) []string {
	if r.Mode == "document" {
		return []string{"READING"}
	}
	if r.Mode == "filing" {
		return []string{"COMPARISON", "BRIDGE"}
	}
	options := []string{"MARKET", "NEWS"}
	if !etf {
		options = append(options, "COMPARISON", "BRIDGE")
	}
	if r.Mode == "hybrid" {
		options = append(options, "READING")
	}
	return options
}

// decide 模型只能建议研究意图。显式数据范围、明确的计算口径和预算由服务端强制执行。
func (e *Engine) decide(ctx context.Context, r Request, etf bool) choice.Choice {
	if filing.SubjectMismatch(r.Question, r.Ticker) {
		return blocked("问题中的公司或代码与所选证券不一致，请一次研究一家")
	}
	if unsupported.MatchString(r.Question) {
		return blocked("仅支持有依据的历史复核，请调整问题后重试")
	}
	list := allowed(r, etf)
	fallback := "COMPARISON"
	explicit := true
	switch {
	case r.Mode == "document" || mentions(r.Question, "知识库", "我的资料", "上传", "文档"):
		fallback = "READING"
	case mentions(r.Question, "拆解", "分解", "替换顺序", "收入贡献", "连环替代"):
		fallback = "BRIDGE"
	case mentions(r.Question, "净值", "行情", "股价", "涨跌", "收盘", "折溢价", "成交额", "交易日", "开盘"):
		fallback = "MARKET"
	case mentions(r.Question, "新闻", "公告", "舆情"):
		fallback = "NEWS"
	case wantsConditions(r.Question):
		if etf {
			fallback = "MARKET"
		}
	case mentions(strings.ToLower(r.Question), "利润", "净利", "盈利", "财务", "营收", "收入", "年报", "现金流", "销售额", "毛利率", "资产负债", "roe", "风险评分"):
	case etf && mentions(strings.ToUpper(r.Question), "ETF", "基金"):
		fallback = "MARKET"
	default:
		explicit = false
		fallback = noAnswer
	}
	if explicit && !slices.Contains(list, fallback) {
		return blocked("当前数据范围不能回答这类问题，请核对证券类型或切换数据范围")
	}
	if (fallback == "COMPARISON" || fallback == "BRIDGE" || r.Mode == "filing") && notAnnual.MatchString(r.Question) {
		return blocked("当前年报研究支持年度指标与算术拆解。单季数字可在财报核验中核对，不推断经营原因")
	}
	if r.Mode == "document" || fallback == "READING" {
		return choice.Choice{Mode: "RULE", Selected: "READING", Reason: "按指定范围仅检索当前账号的资料"}
	}
	list = append(list, noAnswer)
	c := e.Model.Decide(ctx, r.Question, "COMPARISON 对照财务报表，BRIDGE 分解归母净利润，MARKET 观察价格或净值，READING 检索自有资料，NEWS 检索已发布新闻。其余或无法确认选 NO_ANSWER。", list, fallback)
	if explicit && c.Selected != fallback {
		c.Mode = "CHECKED"
		c.Selected = fallback
		c.Reason = "已按问题明确指定的计算口径纠正提议"
	}
	if c.Selected == noAnswer {
		c.Reason = "无法确定可验证的研究目标，请说明需要对照的指标或数据来源"
	}
	return c
}

func available(s State, kind string) bool {
	for _, v := range s.Evidence {
		if v.SourceType == kind {
			return true
		}
	}
	return false
}

func financial(s State) bool {
	for _, k := range []string{"OPERATING_REVENUE", "OPERATING_REVENUE_PRIOR", "NET_PROFIT", "NET_PROFIT_PRIOR", "OPERATING_CASH_FLOW", "OPERATING_CASH_FLOW_PRIOR"} {
		if _, ok := amount(s, k); !ok {
			return false
		}
	}
	return true
}

// hasCoverage 按目标检查最低证据和指标要求，决定是否允许生成报告。
func hasCoverage(s State) bool {
	switch s.Decision.Selected {
	case "BRIDGE":
		return s.Filing != nil && len(s.Metrics) == 13
	case "COMPARISON":
		return financial(s) && len(s.Metrics) >= 8
	case "MARKET":
		return len(s.Quotes) >= 2 && len(s.Metrics) > 0
	case "READING":
		return available(s, "PRIVATE_PDF") || available(s, "PRIVATE_REPORT")
	case "NEWS":
		return available(s, "WEB")
	}
	return false
}

// next 根据上一轮观察决定下一步。每个工具仅允许执行一次，资料模式禁止出站，年报模式禁止换用其他来源。
func next(r Request, s State) string {
	done := func(tool string) bool { return slices.Contains(s.Done, tool) }
	if !done(resolve) {
		return resolve
	}
	if done(coverage) {
		return ""
	}
	goal := s.Decision.Selected
	switch goal {
	case noAnswer:
		return coverage
	case "BRIDGE", "COMPARISON":
		if !done(annual) {
			return annual
		}
		if s.ScopeIssue != "" {
			return coverage
		}
		if s.Filing == nil && r.Mode != "filing" && goal == "COMPARISON" && !done(webFinance) {
			return webFinance
		}
		if s.Filing == nil && !financial(s) {
			return coverage
		}
	case "MARKET":
		if !done(market) {
			return market
		}
		if len(s.Quotes) < 2 {
			return coverage
		}
	case "READING":
		if !done(documents) {
			return documents
		}
		if len(s.Evidence) == 0 {
			return coverage
		}
	case "NEWS":
		if !done(news) {
			return news
		}
		if len(s.Evidence) == 0 {
			return coverage
		}
	}
	if r.Mode == "hybrid" && r.Depth == "deep" && !done(documents) && goal != "READING" {
		return documents
	}
	if (r.Mode == "web" || r.Mode == "hybrid") && r.Depth == "deep" && goal != "READING" && !done(news) {
		return news
	}
	if goal == "BRIDGE" && !done(bridge) {
		return bridge
	}
	if (goal == "COMPARISON" || goal == "MARKET") && !done(metrics) {
		return metrics
	}
	if !done(assess) {
		return assess
	}
	if wantsConditions(r.Question) && len(s.Metrics) > 0 && !done(contrast) {
		return contrast
	}
	return coverage
}

type observation struct {
	Summary string  `json:"summary"`           // 展示给用户的观察摘要
	Result  Payload `json:"result"`            // 本次观察的结果
	Warning string  `json:"warning,omitempty"` // 降级或重选工具的原因
}

// observe 只改轮次内的状态副本。外部数据和用户资料永远不能生成新动作或修改工具权限。
func (e *Engine) observe(ctx context.Context, owner int64, f Frozen, a Action) (State, observation, error) {
	r, s := f.Request, f.State
	if a.Tool != next(r, s) || a.Ticker != r.Ticker || a.Year != r.Year || a.Date != r.Date || a.Decision.Selected != noAnswer && !slices.Contains(allowed(r, s.ETF), a.Decision.Selected) || len(s.Done) > 0 && s.Decision != a.Decision {
		return s, observation{}, errAction
	}
	s.Decision = a.Decision
	var obs observation
	obs.Result = Payload{}
	var add []Evidence
	switch a.Tool {
	case resolve:
		if s.Decision.Selected == noAnswer {
			obs.Warning = s.Decision.Reason
		}
		for _, n := range e.Catalog.Notices() {
			if n.Ticker == r.Ticker {
				s.Company = n.Company
				break
			}
		}
		obs.Summary = s.FullCode + " · " + s.Company
		obs.Result = Payload{"subject": Payload{"fullCode": s.FullCode, "companyName": s.Company, "etf": s.ETF}, "disclaimer": Disclaimer}
	case annual:
		entry, status := e.Catalog.Find(r.Ticker, r.Year, r.Date)
		if entry != nil {
			if why := annualScope(r.Question, entry.Year); why != "" {
				s.ScopeIssue = why
				obs.Warning = why
				obs.Result["state"] = "OUT_OF_SCOPE"
				break
			}
			s.Filing = entry
			add = annualEvidence(entry)
			if s.Decision.Selected == "COMPARISON" {
				focus, extra := directAnswer(entry, r.Question)
				s.Focus = focus
				if focus != nil {
					obs.Result["focus"] = focus
				}
				add = append(add, extra...)
			}
			obs.Summary = fmt.Sprintf("%d 年合并报表，%s 披露", entry.Year, entry.Published)
		} else if status == "NOT_DISCLOSED" {
			obs.Warning = "截至所选日期，目标年报尚未披露"
		} else {
			obs.Warning = "公开摘录未覆盖该证券或年度"
		}
		obs.Result["state"] = status
	case webFinance:
		add = e.Sources.annuals(ctx, r, s.FullCode)
		obs.Summary = "按实际公告日对齐三张年度报表"
		if !e.Sources.MarketEnabled() {
			obs.Warning = "服务器未配置 TuShare"
		} else if len(add) == 0 {
			obs.Warning = "TuShare 未返回一致且在截止日前披露的年度数据"
		}
	case market:
		s.Quotes, add = e.Sources.prices(ctx, r, s)
		obs.Summary = fmt.Sprintf("取得 %d 个交易日的未复权行情", len(s.Quotes))
		obs.Result["marketSeries"] = s.Quotes
		if !e.Sources.MarketEnabled() {
			obs.Warning = "服务器未配置 TuShare 行情"
		} else if len(s.Quotes) < 2 {
			obs.Warning = "区间内缺少两个有效交易日"
		} else if s.ETF && s.Quotes[len(s.Quotes)-1].NAV == "" {
			obs.Warning = "末日缺少已披露的同日净值，不计算折溢价"
		}
	case documents:
		var err error
		add, err = e.rank(ctx, owner, r, s)
		if err != nil {
			return s, obs, err
		}
		obs.Summary = "按页检索当前用户截至研究日已入库的资料"
		if len(add) == 0 {
			obs.Warning = "未检索到匹配证券的个人资料，请检查正文代码、关键词和入库日期"
		}
	case news:
		add = e.Sources.news(ctx, r, s)
		obs.Summary = "筛选带发布日期且涉及目标证券的新闻"
		if !e.Sources.WebEnabled() {
			obs.Warning = "服务器未配置新闻检索"
		} else if len(add) == 0 {
			obs.Warning = "未取得符合日期与证券限制的新闻"
		}
	case metrics, bridge:
		if s.Decision.Selected == "MARKET" {
			s.Metrics = marketMetrics(s)
		} else {
			s.Metrics = calculate(s)
		}
		obs.Result["metrics"] = s.Metrics
		obs.Summary = fmt.Sprintf("按原始精度计算 %d 项指标", len(s.Metrics))
	case assess:
		s.Risk = risk(s.Metrics)
		obs.Result["riskAssessment"] = s.Risk
		obs.Summary = fmt.Sprintf("五个风险维度中有 %d 项缺少证据", len(s.Risk.Warnings))
	case contrast:
		s.Conditions = conditions(s)
		obs.Result["conditions"] = s.Conditions
		obs.Summary = fmt.Sprintf("按相同快照核对 %d 条有原始证据的正反条件", len(s.Conditions))
	case coverage:
		s.Covered = hasCoverage(s)
		obs.Result = Payload{"ready": s.Covered, "effectiveEvidenceCount": len(s.Evidence), "missing": s.Notes}
		obs.Summary = "已满足当前研究口径的证据要求"
		if !s.Covered {
			obs.Summary = "当前证据不足，停止生成"
		}
	default:
		return s, obs, errAction
	}
	if len(add) > 0 {
		s.Evidence = append(s.Evidence, add...)
		obs.Result["evidence"] = add
		obs.Result["evidenceCount"] = len(s.Evidence)
	}
	if obs.Warning != "" {
		s.Notes = append(s.Notes, obs.Warning)
		obs.Summary = obs.Warning
		obs.Result["issueCode"] = "DATA_MISSING"
	}
	s.Done = append(s.Done, a.Tool)
	return s, obs, nil
}
