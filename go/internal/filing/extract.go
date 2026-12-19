package filing

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	coverRE      = regexp.MustCompile(`(20\d{2})年年度报告|(20\d{2})年度报告`)
	codeRE       = regexp.MustCompile(`(?:公司|证券|股票)代码[：:\t ]*(\d{6})(?:[^0-9]|$)`)
	nameRE       = regexp.MustCompile(`(?:公司|证券|股票)简称[：:\t ]*([\p{Han}A-Za-z0-9*\-]{2,18}?)(?:[ \t\r\n]|[（(]A\s*股[）)]|(?:公司|证券|股票)代码|$)`)
	hkRE         = regexp.MustCompile(`H\s*股股票简称`)
	unitRE       = regexp.MustCompile(`单位(?:[:：]|为)(?:人民币)?(百万元|千元|元)(?:[^/／]|$)`)
	adjustedRE   = regexp.MustCompile(`调整前|调整后|重述前|重述后|追溯前|追溯后`)
	foreignRE    = regexp.MustCompile(`美元|港元|港币|日元|欧元|英镑|币种[:：]`)
	flowBoundary = regexp.MustCompile(`(?m)^[ \t一二三四五六七八九十、.()（）0-9]*分季度主要财务指标`)
)

const (
	pParent    = "归属于母公司股东的净利润"
	pListed    = "归属于上市公司股东的净利润"
	numberPart = `([+\-−]?(?:\d{1,3}(?:,\d{3}){1,6}|\d{1,20})(?:\.\d{1,6})?)`
	ratePart   = `([+\-−]?\d+(?:\.\d{1,4})?)[%％]?`
)

// summaryRow 允许标签折行，要求相邻金额在同一物理行。调整表需完整的五列。
func summaryRow(label string, adjusted bool) *regexp.Regexp {
	name := strings.Join(strings.Split(label, ""), `\s*`)
	prefix := `(?m)^[\t ]*` + name + `\s*(?:[（(]\s*(?:人民币)?(百万元|千元|元)\s*[）)])?\s*` + numberPart + `[\t ]+` + numberPart
	if adjusted {
		return regexp.MustCompile(prefix + `[\t ]+` + numberPart + `[\t ]+` + ratePart + `[\t ]+` + numberPart + `[ \t]*$`)
	}
	return regexp.MustCompile(prefix + `(?:[ \t]+` + ratePart + `(?:注\d+)?|[ \t]+([+\-−]?\d+\.\d{2})\d{1,3}(?:,\d{3}){2,6}\.\d{2})?(?:[ \t]|$)`)
}

func only(re *regexp.Regexp, input, label string) (string, error) {
	values := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(input, -1) {
		val := m[1]
		if val == "" && len(m) > 2 {
			val = m[2]
		}
		if val == "股票代码" || val == "证券代码" || val == "公司代码" {
			continue
		}
		values[val] = true
	}
	if len(values) == 1 {
		for v := range values {
			return v, nil
		}
	}
	return "", fmt.Errorf("无法唯一确认%s，请检查文件标题和公司信息", label)
}

// Extract 仅信任有主体、相邻年度表头和可复算三行的同一页，不按上传文件名补数。
func Extract(pages []string, pdf []byte) (Statement, error) {
	var out Statement
	if len(pages) == 0 {
		return out, errors.New("没有年报正文")
	}
	pages = pages[:min(len(pages), 24)]
	cover := compact(pages[0])
	if strings.Contains(cover, "海外監管公告") && !coverRE.MatchString(cover) && len(pages) > 1 {
		cover = compact(pages[1])
	}
	if strings.Contains(cover, "年度报告摘要") {
		return out, errors.New("请上传年度报告全文，暂不支持摘要")
	}
	yr, err := only(coverRE, cover, "封面会计年度")
	if err != nil {
		return out, err
	}
	year, _ := strconv.Atoi(yr)
	front := strings.Join(pages, "\n")
	code, err := only(codeRE, front, "股票代码")
	if err != nil {
		return out, err
	}
	// 封面明确标明主体时不混入正文的证券投资表表头。
	identity := pages[0]
	if !nameRE.MatchString(identity) {
		identity = hkRE.ReplaceAllString(front, "")
	}
	name, err := only(nameRE, identity, "公司简称")
	if err != nil {
		return out, err
	}
	hash := sha256.Sum256(pdf)
	first := summaryRow("营业收入", false)
	for i, page := range pages {
		if !strings.Contains(compact(page), "主要会计数据") {
			continue
		}
		where := first.FindStringIndex(page)
		if where == nil {
			continue
		}
		prefix := compact(page[:where[0]])
		periods := fmt.Sprintf("%d年%d年", year, year-1)
		at := strings.LastIndex(prefix, periods)
		section := strings.Index(prefix, "主要会计数据")
		if section < 0 || section > at || utf8.RuneCountInString(prefix[at:]) > 220 {
			continue
		}
		if out.Year != 0 {
			return Statement{}, errors.New("发现多张候选表，无法唯一确认年度数据")
		}
		header := strings.NewReplacer("（", "(", "）", ")", "％", "%").Replace(prefix[at:])
		adjusted := adjustedRE.MatchString(header)
		if adjusted && header != periods+fmt.Sprintf("本期比上年同期增减(%%)%d年调整后调整前", year-2) {
			return Statement{}, errors.New("调整前后列的位置不明确，请人工核实")
		}
		if cut := flowBoundary.FindStringIndex(page[where[1]:]); cut != nil {
			page = page[:where[1]+cut[0]]
		}
		out = Statement{Notice: Notice{Ticker: code, Company: name, Year: year}, SHA256: hex.EncodeToString(hash[:]), Rows: map[string]Row{}, OriginalPrior: map[string]string{}}
		if err = readSummary(&out, i+1, page, prefix[section:], adjusted); err != nil {
			return Statement{}, err
		}
	}
	if out.Year == 0 {
		return out, errors.New("前 24 页未找到明确标有本年、上年的主要会计数据表，请检查文本层与表头")
	}
	return out, out.Validate(true)
}

// readSummary 从同页表头下提取三行金额与可比列，再检查披露的变化率。
func readSummary(s *Statement, pageNo int, page, header string, adjusted bool) error {
	if foreignRE.MatchString(strings.NewReplacer("币种:人民币", "", "币种：人民币", "").Replace(header)) {
		return errors.New("目前只核对人民币金额")
	}
	units := map[string]bool{}
	for _, m := range unitRE.FindAllStringSubmatch(header, -1) {
		units[m[1]] = true
	}
	hasUnit := len(units) == 1
	s.ProfitLabel = pListed
	if summaryRow(pParent, adjusted).MatchString(page) {
		if summaryRow(pListed, adjusted).MatchString(page) {
			return errors.New("归母净利润有多个候选行，请人工复核")
		}
		s.ProfitLabel = pParent
	}
	clean := strings.NewReplacer(",", "", "−", "-")
	for i, label := range []string{"营业收入", s.ProfitLabel, rowNames["cash"]} {
		rows := summaryRow(label, adjusted).FindAllStringSubmatch(page, 2)
		if len(rows) != 1 {
			return fmt.Errorf("第 %d 页无法唯一识别%s，不生成部分结论", pageNo, label)
		}
		r := rows[0]
		if r[1] != "" {
			units[r[1]] = true
		} else if !hasUnit {
			return errors.New("金额行没有注明单位，无法确认是元、千元还是百万元")
		}
		id := amountOrder[i]
		a, b, g := clean.Replace(r[2]), clean.Replace(r[3]), clean.Replace(r[4])
		// 个别 PDF 在增速与第三年之间没有空格，仅识别两位增速紧接千分组金额且同比严格对齐的情形。
		merged := !adjusted && g == "" && len(r) > 5 && r[5] != ""
		if merged {
			g = clean.Replace(r[5])
		}
		if adjusted {
			s.OriginalPrior[id] = g
			g = clean.Replace(r[5])
		}
		if !validGrowth(a, b, g, adjusted || merged) {
			return fmt.Errorf("第 %d 页同比与金额不符或比较列不清晰", pageNo)
		}
		s.Rows[id] = Row{Page: pageNo, Current: a, Prior: b}
	}
	if len(units) != 1 {
		return errors.New("三行金额的单位不唯一，请检查原表")
	}
	for unit := range units {
		s.Unit = unit
	}
	return nil
}

// 普通表允许末位一个单位的展示误差，调整表必须与调整后金额完全对齐。
func validGrowth(a, b, change string, strict bool) bool {
	if !amountRE.MatchString(a) || !amountRE.MatchString(b) {
		return false
	}
	base := decimal.RequireFromString(b)
	if !base.IsPositive() {
		return !strict
	}
	actual, err := decimal.NewFromString(change)
	if err != nil {
		return false
	}
	tolerance := decimal.Zero
	if !strict {
		tolerance = decimal.New(1, actual.Exponent())
	}
	calculated := pct(decimal.RequireFromString(a).Sub(base), base)
	return calculated.Round(-actual.Exponent()).Sub(actual).Abs().LessThanOrEqual(tolerance)
}
