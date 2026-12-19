package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zzy68789/FinSight-Agent/go/internal/agent"
	"github.com/zzy68789/FinSight-Agent/go/internal/document"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

type filingInput struct {
	Ticker   string `json:"ticker"`   // 当前证券代码
	Year     int    `json:"year"`     // 所选报告年度
	Day      string `json:"asOfDate"` // 研究截止日
	Text     string `json:"text"`     // 待核验原稿
	Question string `json:"question"` // 向所选年报提的问题
}

// filing 按用户选定的截止日读取内置样本，核验与问答共用披露判断。
func (s *server) filing(w http.ResponseWriter, r *http.Request, _ user) error {
	var in filingInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	code, etf := agent.Security(in.Ticker)
	if code == "" || etf || in.Year < 1900 || in.Year > 2199 {
		return bad("请选择 A 股证券和报告年度")
	}
	if in.Day == "" {
		in.Day = agent.Today(time.Now())
	}
	if _, err := time.Parse(time.DateOnly, in.Day); err != nil || in.Day > agent.Today(time.Now()) {
		return bad("请填写不晚于今天的有效截止日")
	}
	entry, facts, status := s.Engine.Catalog.Snapshot(code[:6], in.Year, in.Day)
	if strings.HasSuffix(r.URL.Path, "/ask") {
		if err := checkQuestion(in.Question); err != nil {
			return err
		}
		if s.Engine.Model != nil && !s.limits.allow("ask:"+ip(r), 20) {
			return busy()
		}
		return ok(w, filing.Ask(r.Context(), entry, facts, status, in.Question, s.Engine.Model))
	}
	v, err := filing.Verify(entry, facts, status, in.Text)
	if err != nil {
		return bad(err.Error())
	}
	return ok(w, v)
}
func checkQuestion(q string) error {
	if strings.TrimSpace(q) == "" || filing.UTF16Len(q) > 500 {
		return bad("问题长度须在 1 到 500 字之间")
	}
	return nil
}

type upload struct {
	data []byte // 限制大小后保留的文件字节
	name string // 仅供展示的上传文件名
}

// readParts 不写临时文件，严格限制文件数、单件和整个请求大小。先看完字段，再启动解析进程。
func readParts(w http.ResponseWriter, r *http.Request, field, textKey string, limit int) ([]upload, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
	m, err := r.MultipartReader()
	if err != nil {
		return nil, "", bad("需要 multipart/form-data 文件上传")
	}
	files := []upload{}
	text := ""
	present := false
	for {
		part, err := m.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, "", bad("上传格式错误或总大小超过 50 MiB")
		}
		switch {
		case part.FormName() == field && part.FileName() != "":
			if len(files) >= limit {
				return nil, "", bad("请检查上传件数量")
			}
			raw, err := io.ReadAll(io.LimitReader(part, document.MaxFile+1))
			if err != nil || len(raw) > document.MaxFile {
				return nil, "", fail(413, "单份 PDF 最大 20 MiB，总请求最大 50 MiB")
			}
			files = append(files, upload{raw, part.FileName()})
		case textKey != "" && part.FormName() == textKey && part.FileName() == "" && !present:
			raw, err := io.ReadAll(io.LimitReader(part, 8001))
			// 浏览器将表单换行改写为 CRLF，恢复为 textarea 的 LF 后再计算 UTF-16 偏移。
			text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(raw))
			if err != nil || !utf8.Valid(raw) || filing.UTF16Len(text) > 2000 {
				return nil, "", bad("文本长度最多 2000 字")
			}
			present = true
		default:
			return nil, "", bad("上传字段不正确或重复")
		}
	}
	if len(files) == 0 {
		return nil, "", bad("请选择 PDF 文件")
	}
	return files, text, nil
}

// file 按次解析登录用户的原件，不把临时核验件写入资料库。
func (s *server) file(w http.ResponseWriter, r *http.Request, u user) error {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return document.ErrBusy
	}
	field, key, n := "file", "text", 1
	switch {
	case strings.HasSuffix(r.URL.Path, "/ask"):
		key = "question"
	case strings.HasSuffix(r.URL.Path, "/compare"):
		field, key, n = "files", "", 2
	}
	files, text, err := readParts(w, r, field, key, n)
	if err != nil {
		return err
	}
	if len(files) != n {
		return bad("请选择同一家公司的两份相邻年度报告")
	}
	if key == "question" {
		if err = checkQuestion(text); err != nil {
			return err
		}
	}
	parsed := []filing.Statement{}
	for _, file := range files {
		pages, err := s.PDF.Pages(r.Context(), file.data, 24)
		if err != nil {
			return err
		}
		v, err := filing.Extract(pages, file.data)
		if err != nil {
			return fail(422, err.Error())
		}
		parsed = append(parsed, v)
	}
	f := parsed[0]
	if n == 2 {
		res, err := filing.Compare(f, parsed[1])
		if err != nil {
			return fail(422, err.Error())
		}
		return ok(w, res)
	}
	facts := filing.Compute(f, nil)
	if key == "question" {
		// 上传件的提问、正文和文件名都只在本机处理。
		return ok(w, filing.Ask(r.Context(), &f, facts, "READY", text, nil))
	}
	v, err := filing.Verify(&f, facts, "READY", text)
	if err != nil {
		return bad(err.Error())
	}
	return ok(w, v)
}
