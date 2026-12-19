// Package agent 负责研究任务、只读工具、可重入执行和报告归档。
package agent

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
	"golang.org/x/text/unicode/norm"
)

const (
	Schema       = "go-research-v1"
	Completed    = "COMPLETED"
	Insufficient = "INSUFFICIENT_EVIDENCE"
	Disclaimer   = "仅作研究辅助，不构成投资建议。"
)

type Budget struct {
	Turns   int `json:"max_turns"`       // 最大轮数
	Calls   int `json:"max_tool_calls"`  // 最大工具调用次数
	Timeout int `json:"timeout_seconds"` // 入队至终止的时间上限，单位为秒
}

// Request 同时用于提交与恢复。所有可选默认值在入库前确定。
type Request struct {
	Ticker   string `json:"ticker"`            // 六位证券代码，不含交易所后缀
	Question string `json:"research_question"` // 本次研究问题
	Year     int    `json:"filing_year"`       // 指定年报年度，零表示按截止日选取
	Date     string `json:"as_of_date"`        // 按北京时间解释的研究截止日
	Mode     string `json:"search_mode"`       // 允许的证据来源范围
	Depth    string `json:"research_depth"`    // 研究深度，决定预算上限
	Horizon  string `json:"time_horizon"`      // 回看行情和线索的区间
	Thread   string `json:"thread_id"`         // 用户内的研究版本分组
	Budget   Budget `json:"budget"`            // 经服务端收紧后的有效预算
}

var (
	tickerPattern  = regexp.MustCompile(`^([60235][0-9]{5}|1[568][0-9]{4})(?:\.(SH|SZ))?$`)
	Identifier     = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,80}$`)
	advice         = regexp.MustCompile(`(?i)(买入|卖出|满仓|清仓|加仓|减仓|建仓|持仓比例|仓位建议|保证收益|无风险收益|稳赚|必涨|内幕消息|内幕信息|荐股|推荐股票|目标价|buy|sell|guaranteed returns)`)
	questionMarkup = regexp.MustCompile("[<>|\\[\\]`]|(?i)https?://")
)

// Security 按 A 股和 ETF 代码段匹配交易所，拒绝不相符的显式后缀。
func Security(input string) (string, bool) {
	m := tickerPattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(input)))
	if m == nil {
		return "", false
	}
	exchange := "SZ"
	if m[1][0] == '6' || m[1][0] == '5' {
		exchange = "SH"
	}
	if m[2] != "" && m[2] != exchange {
		return "", false
	}
	return m[1] + "." + exchange, m[1][0] == '5' || m[1][0] == '1'
}

// Terminal 确定在当前事件游标处能否关闭订阅。
func Terminal(s string) bool {
	return s == Completed || s == Insufficient || s == "FAILED" || s == "CANCELLED"
}

// NewID 生成与证券代码和用户信息无关的会话编号。
func NewID() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

// Today 按北京时间确定研究截止日上界，与服务器时区无关。
func Today(now time.Time) string { return now.In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly) }

// Normalize 将日期解释为北京时间。服务端限制优先于调用方提供的预算。
func (r *Request) Normalize(now time.Time) error {
	code, etf := Security(r.Ticker)
	if code == "" {
		return errors.New("请输入有效的 A 股或 ETF 代码，后缀须与交易所一致")
	}
	r.Ticker = code[:6]
	if r.Thread != "" && !Identifier.MatchString(r.Thread) {
		return errors.New("会话标识无效")
	}
	r.Question = strings.TrimSpace(norm.NFKC.String(r.Question))
	if n := utf8.RuneCountInString(r.Question); n == 0 || n > 500 || strings.IndexFunc(r.Question, unicode.IsControl) >= 0 || questionMarkup.MatchString(r.Question) {
		return errors.New("研究问题须为 1 至 500 字的单行纯文本")
	}
	if advice.MatchString(strings.Join(strings.Fields(r.Question), "")) {
		return errors.New("仅支持可核查的研究问题，请移除交易或收益指令")
	}
	if r.Year != 0 && (r.Year < 1990 || r.Year > 2100) {
		return errors.New("报告年份不合法")
	}
	if r.Date == "" {
		r.Date = Today(now)
	}
	if _, e := time.Parse(time.DateOnly, r.Date); e != nil || r.Date < "1990-01-01" || r.Date > Today(now) {
		return errors.New("截止日应为有效日期且不晚于今天")
	}
	if r.Mode == "" {
		r.Mode = "hybrid"
		if r.Year != 0 {
			r.Mode = "filing"
		}
	}
	if !slices.Contains([]string{"filing", "hybrid", "web", "document"}, r.Mode) || etf && r.Mode == "filing" {
		return errors.New("数据范围无效，ETF 请使用行情或资料模式")
	}
	if r.Horizon == "" {
		r.Horizon = "1Y"
	}
	r.Horizon = strings.ToUpper(r.Horizon)
	if !slices.Contains([]string{"1M", "3M", "6M", "1Y", "2Y", "3Y", "5Y"}, r.Horizon) {
		return errors.New("不支持的观察区间")
	}
	if r.Depth == "" {
		r.Depth = "standard"
	}
	limit, ok := map[string]Budget{"quick": {6, 6, 60}, "standard": {8, 12, 180}, "deep": {12, 16, 240}}[r.Depth]
	if !ok || r.Budget.Turns < 0 || r.Budget.Calls < 0 || r.Budget.Timeout < 0 {
		return errors.New("深度或预算无效")
	}
	tighten := func(value, limit int) int {
		if value == 0 {
			return limit
		}
		return min(value, limit)
	}
	r.Budget = Budget{tighten(r.Budget.Turns, limit.Turns), tighten(r.Budget.Calls, limit.Calls), tighten(r.Budget.Timeout, limit.Timeout)}
	return nil
}

type Evidence struct {
	SourceType string  `json:"sourceType"`      // 年报、行情、资料或网页等来源类别
	SourceName string  `json:"sourceName"`      // 来源名称或文档标题
	URL        string  `json:"url"`             // 原件地址，个人资料不填
	Page       int     `json:"pageNumber"`      // 原件物理页码，无页码为零
	Period     string  `json:"reportPeriod"`    // 报告期或行情区间
	Key        string  `json:"metricName"`      // 供复算和引用使用的证据键
	Raw        string  `json:"rawValue"`        // 保留来源口径的原始值
	Normalized string  `json:"normalizedValue"` // 供计算使用的标准化值
	Excerpt    string  `json:"excerpt"`         // 供复核的原文摘要
	Confidence float64 `json:"confidence"`      // 来源可信度标记
	AsOf       string  `json:"asOf"`            // 证据在研究中可用的时点
	Issue      string  `json:"issueCode"`       // 缺失或口径问题标识
	Score      float64 `json:"score,omitempty"` // 个人资料检索相关度
}

type Metric struct {
	Name    string           `json:"metricName"`     // 报告中的指标名
	Value   *decimal.Decimal `json:"value"`          // 十进制计算结果，输入不足时为空
	Display string           `json:"displayValue"`   // 带单位的展示结果
	Formula string           `json:"formula"`        // 指标定义与分母
	Version string           `json:"formulaVersion"` // 冻结的计算口径版本
	Status  string           `json:"status"`         // 指标可用状态
	Reason  string           `json:"reason"`         // 缺输入或不可比原因
	Refs    []string         `json:"evidenceRefs"`   // 同一快照中的证据键
}
type Risk struct {
	Score      decimal.Decimal `json:"finalScore"` // 按权重加总的规则分
	Level      string          `json:"riskLevel"`  // 对应的风险等级
	Dimensions []Dimension     `json:"dimensions"` // 各维度评分与依据
	Warnings   []string        `json:"warnings"`   // 采用占位分的原因
}
type Dimension struct {
	Name   string `json:"name"`        // 维度名称
	Score  int    `json:"score"`       // 该项的规则分或占位分
	Weight int    `json:"weight"`      // 百分比权重
	Reason string `json:"reason"`      // 触发规则或缺失原因
	Ref    string `json:"evidenceRef"` // 使用的指标或所缺信号
}
type Quote struct {
	Day           string `json:"date"`                    // 交易日期
	Open          string `json:"open"`                    // 未复权开盘价
	High          string `json:"high"`                    // 未复权最高价
	Low           string `json:"low"`                     // 未复权最低价
	Close         string `json:"close"`                   // 未复权收盘价
	Volume        string `json:"volume"`                  // 成交量，保留接口单位
	Amount        string `json:"amount"`                  // 成交额，保留接口单位
	NAV           string `json:"nav,omitempty"`           // 同日单位净值
	NAVPublished  string `json:"navPublished,omitempty"`  // 净值实际公告日
	AccumNAV      string `json:"accumNav,omitempty"`      // 累计单位净值
	NetAsset      string `json:"netAsset,omitempty"`      // 基金净资产原始字段
	TotalNetAsset string `json:"totalNetAsset,omitempty"` // 基金整体净资产原始字段，不推断单位
}

// State 只存可序列化的事实、已用工具与策略版本，恢复时不读取浏览器状态。
type State struct {
	Schema     string            `json:"schema"`                 // 恢复时校验的结构版本
	Done       []string          `json:"done"`                   // 按轮次提交的工具名
	Decision   choice.Choice     `json:"decision"`               // 研究意图与选择记录
	FullCode   string            `json:"fullCode"`               // 含交易所后缀的代码
	ETF        bool              `json:"etf"`                    // 是否为场内基金
	Company    string            `json:"companyName"`            // 已识别的研究主体
	Filing     *filing.Statement `json:"filing,omitempty"`       // 截止日可用的年报
	Evidence   []Evidence        `json:"evidence"`               // 按入账顺序编号的证据
	Metrics    []Metric          `json:"metrics"`                // 已复算的指标与公式版本
	Risk       *Risk             `json:"riskAssessment"`         // 各维度风险及缺数说明
	ScopeIssue string            `json:"scopeIssue,omitempty"`   // 研究范围不匹配的原因
	Focus      *Focus            `json:"focus,omitempty"`        // 针对具体问题的直接回答
	Quotes     []Quote           `json:"marketSeries,omitempty"` // 按交易日排序的行情
	Notes      []string          `json:"notes"`                  // 工具降级与补证据提示
	Conditions []Condition       `json:"conditions,omitempty"`   // 由已计算指标支持的正反条件
	Covered    bool              `json:"covered"`                // 最近的证据覆盖检查结果
}
type Action struct {
	Tool     string        `json:"toolName"` // 本轮的只读工具名
	Ticker   string        `json:"ticker"`   // 已校验的证券代码
	Year     int           `json:"year"`     // 请求的报告年度
	Date     string        `json:"asOfDate"` // 研究截止日
	Decision choice.Choice `json:"decision"` // 规划时冻结的目标与选择理由
}
type Payload map[string]any
