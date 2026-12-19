package api

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/agent"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
	"github.com/zzy68789/FinSight-Agent/go/internal/testdb"
)

// 使用实际路由而非直接调用数据库服务。失败消息不打印响应体和登录凭据。
type driver struct {
	t     *testing.T
	h     http.Handler
	token string
}

func (d driver) request(code int, method, path, body string, headers ...string) string {
	d.t.Helper()
	ctx, cancel := context.WithTimeout(d.t.Context(), 10*time.Second)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if d.token != "" {
		r.Header.Set("Authorization", "Bearer "+d.token)
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	d.h.ServeHTTP(w, r)
	if w.Code != code {
		d.t.Fatalf("%s %s 得到 %d，期望 %d", method, path, w.Code, code)
	}
	return w.Body.String()
}
func extract[T any](t *testing.T, raw string) T {
	t.Helper()
	var out struct {
		Code int `json:"code"`
		Data T   `json:"data"`
	}
	if json.Unmarshal([]byte(raw), &out) != nil || out.Code != 0 {
		t.Fatal("响应格式不正确")
	}
	return out.Data
}

func router(t *testing.T, pool *sql.DB) Config {
	t.Helper()
	c, err := filing.Load()
	if err != nil {
		t.Fatal(err)
	}
	return Config{Engine: agent.New(pool, c, nil, nil)}
}

func TestHTTPPublicContract(t *testing.T) {
	d := driver{t: t, h: New(router(t, nil))}
	d.request(401, "GET", "/api/reports", "")
	d.request(401, "POST", "/api/filings/document/compare", "")
	d.request(403, "POST", "/api/auth/register", "{}")
	d.request(403, "POST", "/api/auth/login", "{}", "Sec-Fetch-Site", "cross-site", "Origin", "https://example.org")
	d.request(400, "POST", "/api/filings/ask", `{"unknown":true}`)
	d.request(400, "POST", "/api/filings/ask", `{}{}`)
	d.request(415, "POST", "/api/filings/ask", "{}", "Content-Type", "text/plain")
	d.request(413, "POST", "/api/filings/ask", `{"question":"`+strings.Repeat("a", 161<<10)+`"}`)
	d.request(404, "GET", "/api/not-a-page", "")
	d.request(200, "GET", "/healthz", "")
	d.request(200, "GET", "/api/filings", "")
	got := d.request(200, "POST", "/api/filings/verify", `{"ticker":"600519","year":2025,"asOfDate":"2026-04-16","text":"归母净利润为 1 亿元。"}`)
	if !strings.Contains(got, "NOT_DISCLOSED") || strings.Contains(got, "823.20") {
		t.Fatal("截止日无效")
	}
	d.request(400, "POST", "/api/filings/ask", `{"ticker":"600519","year":2025,"asOfDate":"2026-02-30","question":"收入？"}`)
}

func TestRejectStreamBeforeSubmitting(t *testing.T) {
	s := server{streams: make(chan struct{}, 1)}
	if !s.reserveStream() {
		t.Fatal("首次连接失败")
	}
	req := httptest.NewRequest("POST", "/api/research-runs", nil)
	err := s.submit(httptest.NewRecorder(), req, user{ID: 1}, agent.Request{Ticker: "600519", Question: "年报营业收入"})
	if f, ok := err.(*failure); !ok || f.code != 429 {
		t.Fatal("流配额已满仍提交任务")
	}
}

func purgeAccount(t *testing.T, pool *sql.DB, id int64) {
	t.Helper()
	t.Cleanup(func() {
		exec := func(q string) {
			if _, err := pool.Exec(q, id); err != nil {
				t.Error("清理测试数据失败", err)
			}
		}
		exec("DELETE FROM fs_admin_audit WHERE actor_id=?")
		for _, table := range []string{"fs_turns", "fs_events"} {
			exec("DELETE FROM " + table + " WHERE task_id IN (SELECT id FROM fs_tasks WHERE owner_id=?)")
		}
		for _, table := range []string{"fs_documents", "fs_feedback", "fs_reports", "fs_tasks", "fs_threads"} {
			exec("DELETE FROM " + table + " WHERE owner_id=?")
		}
		exec("DELETE FROM fs_users WHERE id=?")
	})
}

func loginBody(name, pass string) string {
	b, _ := json.Marshal(credentials{Username: name, Password: pass, Email: name + "@example.invalid"})
	return string(b)
}

func TestPrivateResearchLifecycle(t *testing.T) {
	pool := testdb.Open(t)
	cfg := router(t, pool)
	cfg.Registration = true
	d := driver{t: t, h: New(cfg)}
	// 先新建测试用户，后置清理仅作用于随机账号，绝不清空整表。
	adminName, pass := "admin_"+agent.NewID(), agent.NewID()
	adminID, err := CreateUser(t.Context(), pool, adminName, pass, "", true)
	if err != nil {
		t.Fatal(err)
	}
	purgeAccount(t, pool, adminID)
	admin := d
	admin.token = extract[user](t, d.request(200, "POST", "/api/auth/login", loginBody(adminName, pass))).Token
	if admin.token == "" {
		t.Fatal("管理员未收到会话")
	}
	name, pass := "account_"+agent.NewID(), agent.NewID()
	account := loginBody(name, pass)
	d.request(400, "POST", "/api/auth/register", `{"username":"bad","password":"123"}`)
	d.request(400, "POST", "/api/auth/register", `{"role":"ADMIN"}`)
	u := extract[user](t, d.request(200, "POST", "/api/auth/register", account))
	purgeAccount(t, pool, u.ID)
	if u.Role != "USER" || u.Token == "" {
		t.Fatal("开放注册不应获得特权")
	}
	owner := d
	owner.token = u.Token
	d.request(409, "POST", "/api/auth/register", account)
	d.request(401, "POST", "/api/auth/login", loginBody(name, agent.NewID()))
	owner.request(403, "GET", "/api/admin/users", "")
	admin.request(409, "PATCH", fmt.Sprintf("/api/admin/users/%d/role", adminID), `{"role":"USER"}`)
	if strings.Contains(admin.request(200, "GET", "/api/admin/users", ""), u.Email) {
		t.Fatal("管理员列表包含邮箱")
	}
	verifySessions(t, d, account)
	req := `{"ticker":"600519","filing_year":2025,"research_question":"我的备注，年报营业收入同比","as_of_date":"2026-04-17","thread_id":"restricted-thread"}`
	task := func(body, key string) int64 {
		return extract[struct {
			ID int64 `json:"taskId"`
		}](t, owner.request(200, "POST", "/api/research-runs?async=true", body, "Idempotency-Key", key)).ID
	}
	first := task(req, "case-1")
	path := "/api/research-runs/" + strconv.FormatInt(first, 10)
	if first <= 0 || task(req, "case-1") != first {
		t.Fatal("重试重复创建了任务")
	}
	owner.request(409, "POST", "/api/research-runs?async=true", strings.Replace(req, "备注", "评论", 1), "Idempotency-Key", "case-1")
	owner.request(409, "POST", path+"/retry", "")
	for _, suffix := range []string{"/events", "/trace", "/replay"} {
		admin.request(404, "GET", path+suffix, "")
	}
	owner.request(400, "GET", path+"/events?afterSequence=-1", "")
	owner.request(400, "GET", path+"/events", "", "Last-Event-ID", "25000")
	admin.request(404, "POST", path+"/cancel", "")
	// 保持连接，在排队期间主动退出。接下来产生的事件不能再送往旧连接。
	revokedStream(t, d, owner, path)
	owner.token = extract[user](t, d.request(200, "POST", "/api/auth/login", account)).Token
	if !strings.Contains(owner.request(200, "POST", path+"/cancel", ""), "CANCELLED") {
		t.Fatal("取消失败")
	}
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { defer close(stopped); cfg.Engine.Serve(ctx, 2) }()
	defer func() { stop(); <-stopped }()
	job := task(req, "case-2")
	path = "/api/research-runs/" + strconv.FormatInt(job, 10)
	stream := owner.request(200, "GET", path+"/events?afterSequence=0", "", "Last-Event-ID", "1")
	if !strings.Contains(stream, "id: 2\n") || strings.Contains(stream, "id: 1\n") || strings.Count(stream, "data: [DONE]") != 1 || !strings.Contains(stream, "run_completed") {
		t.Fatal("未按指定游标恢复", strings.Count(stream, "id: "), strings.Count(stream, "[DONE]"), strings.Contains(stream, "run_completed"))
	}
	taskInfo := extract[taskInfo](t, owner.request(200, "GET", fmt.Sprintf("/api/tasks/%d", job), ""))
	if taskInfo.Report == nil || taskInfo.Status != agent.Completed {
		t.Fatal("未完成归档")
	}
	for _, route := range []string{"/api/admin/tasks", fmt.Sprintf("/api/admin/tasks/%d/logs", job), "/api/admin/reports"} {
		result := admin.request(200, "GET", route, "")
		if strings.Contains(result, "我的备注") || strings.Contains(result, "restricted-thread") || strings.Contains(result, "finalReport") {
			t.Fatal("管理入口返回私有内容")
		}
	}
	rp := fmt.Sprintf("/api/reports/%d", *taskInfo.Report)
	v := extract[report](t, owner.request(200, "GET", rp, ""))
	if v.Version != 1 || !strings.Contains(v.Content, agent.Disclaimer) || v.Snapshot == nil {
		t.Fatal("报告快照缺失")
	}
	for _, route := range []string{rp, rp + "/export?format=md", path + "/trace", path + "/replay", path + "/events"} {
		admin.request(404, "GET", route, "")
		owner.request(200, "GET", route, "")
	}
	admin.request(404, "POST", rp+"/favorite?favorite=true", "")
	owner.request(200, "POST", rp+"/favorite?favorite=true", "")
	if !strings.Contains(owner.request(200, "GET", "/api/reports?favoriteOnly=true", ""), "600519") {
		t.Fatal("未加入收藏")
	}
	owner.request(200, "POST", path+"/feedback", `{"feedback_type":"引用错","detail":"测试"}`)
	owner.request(400, "POST", path+"/feedback", `{"feedback_type":"unsupported"}`)
	if !strings.Contains(owner.request(200, "POST", path+"/check-draft", `{"markdown":"正文替换为没有出处的数字"}`), "issues") {
		t.Fatal("未返回副本差异")
	}
	owner.request(200, "POST", rp+"/knowledge-base", "")
	owner.request(200, "POST", rp+"/knowledge-base", "")
	if len(extract[[]response](t, owner.request(200, "GET", "/api/documents", ""))) != 1 || len(extract[[]response](t, admin.request(200, "GET", "/api/documents", ""))) != 0 {
		t.Fatal("资料归属或去重错误")
	}
	testQuota(t, pool, u.ID)
	// 模拟正文与冻结快照不一致，导出和详情必须一起关闭。
	if _, err = pool.Exec("UPDATE fs_reports SET content='改写测试' WHERE id=?", v.ID); err != nil {
		t.Fatal(err)
	}
	owner.request(409, "GET", rp, "")
	owner.request(409, "GET", rp+"/export?format=pdf", "")
	admin.request(200, "DELETE", fmt.Sprintf("/api/admin/reports/%d", v.ID), "")
	owner.request(404, "GET", rp, "")
	if len(extract[[]response](t, owner.request(200, "GET", "/api/documents", ""))) != 0 {
		t.Fatal("删除报告后仍保留检索副本")
	}
	manage := fmt.Sprintf("/api/admin/users/%d", u.ID)
	admin.request(200, "PATCH", manage+"/role", `{"role":"ADMIN"}`)
	owner.request(401, "GET", "/api/auth/me", "")
	promoted := d
	promoted.token = extract[user](t, d.request(200, "POST", "/api/auth/login", account)).Token
	promoted.request(200, "GET", "/api/admin/users", "")
	admin.request(200, "PATCH", manage+"/role", `{"role":"USER"}`)
	promoted.request(401, "GET", "/api/admin/users", "")
	admin.request(200, "PATCH", manage+"/status", `{"status":"DISABLED"}`)
	d.request(401, "POST", "/api/auth/login", account)
	admin.request(200, "PATCH", manage+"/status", `{"status":"ACTIVE"}`)
	admin.request(200, "GET", "/api/admin/system/health", "")
	if len(extract[[]response](t, admin.request(200, "GET", "/api/admin/audit", ""))) < 5 {
		t.Fatal("缺少操作审计")
	}
}

func testQuota(t *testing.T, pool *sql.DB, id int64) {
	s := server{db: pool}
	items := make([]source, 25)
	for i := range items {
		items[i] = source{name: fmt.Sprint(i), pages: []string{"资料"}, hash: sha256.Sum256([]byte{byte(i)})}
	}
	if s.storeSources(t.Context(), id, items, true) == nil {
		t.Fatal("超额导入未被拦截")
	}
	var count int
	if err := pool.QueryRow("SELECT COUNT(*) FROM fs_documents WHERE owner_id=? AND report_id IS NOT NULL", id).Scan(&count); err != nil || count != 1 {
		t.Fatal("超额导入未回滚", err)
	}
}
func verifySessions(t *testing.T, d driver, body string) {
	var wg sync.WaitGroup
	codes := make([]int, 3)
	for i := range codes {
		wg.Go(func() {
			r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			d.h.ServeHTTP(w, r)
			codes[i] = w.Code
		})
	}
	wg.Wait()
	for _, v := range codes {
		if v != 200 {
			t.Fatal("并发登录失败", v)
		}
	}
}
func revokedStream(t *testing.T, d, owner driver, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	srv := httptest.NewServer(d.h)
	defer srv.Close()
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+path+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+owner.token)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	rd := bufio.NewReader(res.Body)
	if line, err := rd.ReadString('\n'); err != nil || line != "id: 1\n" {
		t.Fatal("未收到任务首条事件", err)
	}
	owner.request(200, "POST", "/api/auth/logout", "")
	owner.request(401, "GET", "/api/auth/me", "")
	data, err := io.ReadAll(rd)
	if err != nil || ctx.Err() != nil || strings.Contains(string(data), "[DONE]") {
		t.Fatal("退出后旧事件流未及时关闭")
	}
}
