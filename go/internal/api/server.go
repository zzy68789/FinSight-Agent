// Package api 暴露同源 HTTP 接口，私有资源在每次查询时按当前账号过滤。
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/agent"
	"github.com/zzy68789/FinSight-Agent/go/internal/document"
)

type Config struct {
	Engine       *agent.Engine    // 研究执行器及其依赖
	PDF          *document.Reader // 受限的 PDF 读取器
	UI           fs.FS            // 内嵌站点资源，纯 API 为空
	Registration bool             // 是否允许用户自行注册
}
type server struct {
	Config                  // 启动时固定的服务依赖
	db        *sql.DB       // 应用共享连接池
	uploads   chan struct{} // 限制在内存中接收的上传批次
	authSlots chan struct{} // 限制并行的密码散列计算
	limits    limiter       // 按分钟分组的频率限制
	streams   chan struct{} // 活跃事件流的并发上限
}
type response map[string]any
type user struct {
	ID      int64     `json:"userId"`          // 账号编号
	Name    string    `json:"username"`        // 登录名
	Email   string    `json:"email"`           // 账号联系邮箱
	Role    string    `json:"role"`            // 授权角色
	Status  string    `json:"status"`          // 启用或停用状态
	Token   string    `json:"token,omitempty"` // 仅在登录或注册成功时返回的会话凭据
	Created time.Time `json:"createdAt"`       // 账号建立时间
}
type handler func(http.ResponseWriter, *http.Request, user) error

type failure struct {
	code    int    // 响应状态码
	message string // 可以公开展示的错误说明
}

func (f *failure) Error() string          { return f.message }
func fail(code int, message string) error { return &failure{code, message} }
func bad(message string) error            { return fail(400, message) }
func busy() error                         { return fail(429, "请求过于频繁，请稍后重试") }

func write(w http.ResponseWriter, code int, message string, data any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(code)
	if code == 200 {
		code = 0
	}
	_ = json.NewEncoder(w).Encode(response{"code": code, "message": message, "data": data})
	return nil
}
func ok(w http.ResponseWriter, data any) error { return write(w, 200, "success", data) }

// respondError 将内部错误映射到稳定的状态和公开文案，不泄露数据源细节。
func respondError(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	var known *failure
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &known):
		write(w, known.code, known.message, nil)
	case errors.Is(err, sql.ErrNoRows):
		write(w, 404, "未找到该记录", nil)
	case errors.As(err, &large):
		write(w, 413, "请求体超过大小限制", nil)
	case errors.Is(err, agent.ErrConflict):
		write(w, 409, agent.ErrConflict.Error(), nil)
	case errors.Is(err, agent.ErrQueue):
		write(w, 429, agent.ErrQueue.Error(), nil)
	case errors.Is(err, agent.ErrInput):
		write(w, 400, agent.ErrInput.Error(), nil)
	case errors.Is(err, document.ErrPDF):
		write(w, 422, document.ErrPDF.Error(), nil)
	case errors.Is(err, document.ErrBusy):
		write(w, 429, document.ErrBusy.Error(), nil)
	default:
		// 不记录请求体、数据库错误值、令牌、文件名或完整 URL。
		slog.Error("接口执行失败", "route", r.Pattern)
		write(w, 500, "操作未完成，请稍后重试", nil)
	}
}

// decode 限制 JSON 大小，拒绝未知字段和额外的尾部对象。
func decode(w http.ResponseWriter, r *http.Request, out any) error {
	if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
		return fail(415, "需要 application/json")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 160<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return err
		}
		return bad("JSON 格式或字段不正确")
	}
	if dec.Decode(new(any)) != io.EOF {
		return bad("请求只能包含一个对象")
	}
	return nil
}

func idOf(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, bad("编号不合法")
	}
	return id, nil
}

// New 公开数据、个人资源、管理功能分区注册。仅使用 Bearer，未配置跨域凭据。
func New(cfg Config) http.Handler {
	s := &server{Config: cfg, db: cfg.Engine.DB, uploads: make(chan struct{}, 1), authSlots: make(chan struct{}, 4), streams: make(chan struct{}, 100)}
	mux := http.NewServeMux()
	bind := func(pattern string, level int, handle handler) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			var u user
			var err error
			if level > 0 {
				u, err = s.session(r)
			}
			if err == nil && level == 2 && u.Role != "ADMIN" {
				err = fail(403, "需要管理员权限")
			}
			if err == nil {
				err = handle(w, r, u)
			}
			if err != nil {
				respondError(w, r, err)
			}
		})
	}
	public := func(pattern string, h handler) { bind(pattern, 0, h) }
	private := func(pattern string, h handler) { bind(pattern, 1, h) }
	admin := func(pattern string, h handler) { bind(pattern, 2, h) }
	public("GET /api/config", s.options)
	public("POST /api/auth/register", s.auth)
	public("POST /api/auth/login", s.auth)
	private("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request, u user) error { return ok(w, u) })
	private("POST /api/auth/logout", s.logout)
	public("GET /api/filings", func(w http.ResponseWriter, r *http.Request, u user) error { return ok(w, s.Engine.Catalog.Notices()) })
	public("GET /api/filings/reconciliation/example", func(w http.ResponseWriter, r *http.Request, u user) error { return ok(w, s.Engine.Catalog.Example()) })
	for _, kind := range []string{"verify", "ask"} {
		public("POST /api/filings/"+kind, s.filing)
		private("POST /api/filings/document/"+kind, s.file)
	}
	private("POST /api/filings/document/compare", s.file)
	private("POST /api/upload", s.upload)
	private("POST /api/clear", s.clear)
	private("GET /api/documents", s.documents)
	private("DELETE /api/documents/{id}", s.clear)
	for _, path := range []string{"/api/research-runs", "/api/stock-reports"} {
		private("POST "+path, s.start)
		private("POST "+path+"/{id}/retry", s.retry)
		private("POST "+path+"/{id}/cancel", s.cancel)
		private("GET "+path+"/{id}/events", s.events)
		private("GET "+path+"/{id}/trace", s.trace)
		private("GET "+path+"/{id}/replay", s.replay)
		private("POST "+path+"/{id}/feedback", s.feedback)
		private("POST "+path+"/{id}/check-draft", s.draft)
	}
	private("GET /api/tasks", s.tasks)
	private("GET /api/tasks/{id}", s.task)
	private("GET /api/tasks/{id}/logs", s.logs)
	private("GET /api/reports", s.reports)
	private("GET /api/threads/{thread}/reports", s.reports)
	private("GET /api/reports/{id}", s.report)
	private("POST /api/reports/{id}/favorite", s.favorite)
	private("POST /api/reports/{id}/knowledge-base", s.indexReport)
	private("GET /api/reports/{id}/export", s.export)
	private("DELETE /api/reports/{id}", s.remove)
	admin("GET /api/admin/users", s.users)
	admin("PATCH /api/admin/users/{id}/role", s.setUser)
	admin("PATCH /api/admin/users/{id}/status", s.setUser)
	admin("GET /api/admin/tasks", s.tasks)
	admin("GET /api/admin/tasks/{id}/logs", s.logs)
	admin("GET /api/admin/reports", s.reports)
	admin("DELETE /api/admin/reports/{id}", s.remove)
	admin("GET /api/admin/system/health", s.stats)
	admin("GET /api/admin/audit", s.audit)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("GET /actuator/health", s.health)
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { write(w, 404, "接口不存在", nil) })
	mux.HandleFunc("GET /", s.site())
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'")
		defer func() {
			if recover() != nil {
				slog.Error("请求处理异常")
				write(w, 500, "服务异常", nil)
			}
		}()
		protected.ServeHTTP(w, r)
	})
}

// site 区分纯服务、按内容命名的静态资源和需要重新验证的页面入口。
func (s *server) site() http.HandlerFunc {
	if s.UI == nil {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			s.health(w, r)
		}
	}
	assets := http.FileServerFS(s.UI)
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/favicon.svg" {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			assets.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/index.html" && !strings.HasPrefix(r.URL.Path, "/reports/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		r.URL.Path = "/"
		assets.ServeHTTP(w, r)
	}
}

// health 区分进程存活和数据库就绪，限制探测超时。
func (s *server) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	state := "running"
	if r.URL.Path == "/readyz" || r.URL.Path == "/actuator/health" {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if s.db.PingContext(ctx) != nil {
			w.WriteHeader(503)
			state = "unavailable"
		}
	}
	_ = json.NewEncoder(w).Encode(response{"status": state, "backend": "go", "runtime": "bounded-research-agent"})
}

// options 只公开功能开关和当前日期，不暴露服务地址或密钥。
func (s *server) options(w http.ResponseWriter, r *http.Request, u user) error {
	return ok(w, response{"registration": s.Registration, "model": s.Engine.Model != nil, "market": s.Engine.Sources.MarketEnabled(), "news": s.Engine.Sources.WebEnabled(), "today": agent.Today(time.Now()), "version": agent.Schema})
}

// limiter 按固定时间窗口回收条目，限制登录、匿名推理等昂贵请求。
type limiter struct {
	mu     sync.Mutex     // 保护窗口切换与计数更新
	window int64          // 当前分钟编号
	counts map[string]int // 按入口和来源分组的请求数
}

// allow 按调用来源计算分钟配额，并限制内存中保留的计数条目。
func (l *limiter) allow(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now().Unix() / 60
	if l.window != now {
		l.counts = make(map[string]int)
		l.window = now
	}
	if l.counts[key] >= limit || len(l.counts) > 10000 {
		return false
	}
	l.counts[key]++
	return true
}
