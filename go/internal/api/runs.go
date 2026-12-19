package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/agent"
)

type taskInfo struct {
	ID       int64         `json:"taskId"`     // 研究任务编号
	Thread   string        `json:"threadId"`   // 所属会话
	Status   string        `json:"status"`     // 当前执行状态
	Reason   string        `json:"stopReason"` // 未归档的具体原因
	Sequence int64         `json:"sequence"`   // 已提交的末事件序号
	Request  agent.Request `json:"request"`    // 研究请求及有效预算
	Created  time.Time     `json:"createdAt"`  // 入队时间
	Updated  time.Time     `json:"updatedAt"`  // 最近变更时间
	Report   *int64        `json:"reportId"`   // 仍可访问的归档编号
	Recovery int           `json:"retryCount"` // 已发生的恢复次数
}
type event struct {
	Schema  int             `json:"schemaVersion"` // 事件结构版本
	Task    int64           `json:"taskId"`        // 归属任务
	Seq     int64           `json:"sequence"`      // 任务内连续序号
	Type    string          `json:"type"`          // 工作台事件名称
	Turn    int             `json:"turnNo"`        // 产生事件的轮次
	Data    json.RawMessage `json:"payload"`       // 可回放的业务内容
	Created time.Time       `json:"createdAt"`     // 服务端记录时间
}

const taskQuery = `SELECT t.id,t.thread_id,t.status,t.stop_reason,t.seq,t.request_body,t.created_at,t.updated_at,r.id,t.retry_count
 FROM fs_tasks t LEFT JOIN fs_reports r ON r.task_id=t.id AND r.deleted_at IS NULL `

type scanner interface{ Scan(...any) error }

func scanTask(row scanner) (taskInfo, error) {
	var t taskInfo
	var raw []byte
	err := row.Scan(&t.ID, &t.Thread, &t.Status, &t.Reason, &t.Sequence, &raw, &t.Created, &t.Updated, &t.Report, &t.Recovery)
	if err == nil {
		err = json.Unmarshal(raw, &t.Request)
	}
	return t, err
}

// getTask 用当前账号和任务号共同限定可见范围。
func (s *server) getTask(r *http.Request, u user) (taskInfo, error) {
	id, err := idOf(r)
	if err != nil {
		return taskInfo{}, err
	}
	return scanTask(s.db.QueryRowContext(r.Context(), taskQuery+"WHERE t.id=? AND t.owner_id=?", id, u.ID))
}

// task 返回任务状态与仍可访问的报告编号。
func (s *server) task(w http.ResponseWriter, r *http.Request, u user) error {
	t, err := s.getTask(r, u)
	if err != nil {
		return err
	}
	return ok(w, t)
}

// asAdmin 仅当请求命中管理路由且身份为管理员时放宽记录范围。
func asAdmin(r *http.Request, u user) bool {
	return u.Role == "ADMIN" && strings.Contains(r.Pattern, "/api/admin/")
}

// tasks 根据路由区分管理列表和个人记录。
func (s *server) tasks(w http.ResponseWriter, r *http.Request, u user) error {
	admin := asAdmin(r, u)
	query := taskQuery
	args := []any{}
	if !admin {
		query += " WHERE t.owner_id=?"
		args = append(args, u.ID)
	}
	rows, err := s.db.QueryContext(r.Context(), query+" ORDER BY t.id DESC LIMIT 100", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []taskInfo{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return err
		}
		if admin {
			t.Request.Question = ""
			t.Thread = ""
			t.Request.Thread = ""
		}
		out = append(out, t)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return ok(w, out)
}

// start 规范化研究请求，兼容旧股票报告入口。
func (s *server) start(w http.ResponseWriter, r *http.Request, u user) error {
	var req agent.Request
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if strings.Contains(r.Pattern, "/api/stock-reports") && req.Question == "" {
		req.Question = "核对已披露的财务数据与风险证据"
	}
	return s.submit(w, r, u, req)
}

// retry 沿用可访问任务的请求重新提交。
func (s *server) retry(w http.ResponseWriter, r *http.Request, u user) error {
	t, err := s.getTask(r, u)
	if err != nil {
		return err
	}
	if !agent.Terminal(t.Status) {
		return fail(409, "任务仍在执行，可直接接续事件")
	}
	return s.submit(w, r, u, t.Request)
}

// submit 共用幂等入队逻辑，异步模式立即返回任务号，其余请求接入事件流。
func (s *server) submit(w http.ResponseWriter, r *http.Request, u user, req agent.Request) error {
	if err := req.Normalize(time.Now()); err != nil {
		return bad(err.Error())
	}
	if !s.limits.allow("runs:"+strconv.FormatInt(u.ID, 10), 60) {
		return busy()
	}
	async := r.URL.Query().Get("async") == "true"
	if !async {
		if !s.reserveStream() {
			return busy()
		}
		defer func() { <-s.streams }()
	}
	id, err := s.Engine.Submit(r.Context(), u.ID, req, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	w.Header().Set("X-Task-ID", strconv.FormatInt(id, 10))
	if async {
		return ok(w, response{"taskId": id})
	}
	return s.stream(w, r, u, id, 0)
}

// cancel 通过任务状态变更阻止后续轮次写入。
func (s *server) cancel(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := idOf(r)
	if err != nil {
		return err
	}
	status, err := s.Engine.Cancel(r.Context(), u.ID, id)
	if err != nil {
		return err
	}
	return ok(w, response{"taskId": id, "status": status})
}

// events 从最后一个连续收到的事件序号开始续传。
func (s *server) events(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := idOf(r)
	if err != nil {
		return err
	}
	var after int64
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		raw = r.URL.Query().Get("afterSequence")
	}
	if raw != "" {
		after, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || after < 0 {
			return bad("事件序号不合法")
		}
	}
	if !s.reserveStream() {
		return busy()
	}
	defer func() { <-s.streams }()
	return s.stream(w, r, u, id, after)
}

// history 的上界来自同一个已提交的任务序号。即使查询期间新一轮提交，本批也不会越过边界。
func (s *server) history(ctx context.Context, id, after, through int64) ([]event, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT seq,step,turn_no,payload,created_at FROM fs_events WHERE task_id=? AND seq>? AND seq<=? ORDER BY seq", id, after, through)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []event{}
	for rows.Next() {
		ev := event{Schema: 1, Task: id}
		if err = rows.Scan(&ev.Seq, &ev.Type, &ev.Turn, &ev.Data, &ev.Created); err != nil {
			return nil, err
		}
		if ev.Seq != after+1 {
			return nil, fmt.Errorf("任务事件序号不连续")
		}
		after = ev.Seq
		list = append(list, ev)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if after != through {
		return nil, fmt.Errorf("任务事件缺失")
	}
	return list, nil
}

// 先取得流配额再创建任务。超限返回时不会留下一个客户端不知道的后台任务。
func (s *server) reserveStream() bool {
	select {
	case s.streams <- struct{}{}:
		return true
	default:
		return false
	}
}

// stream 先订阅本地变更，再读已提交序号。每批重新检查会话，退出后不再向旧连接推送数据。
func (s *server) stream(w http.ResponseWriter, r *http.Request, u user, id, after int64) error {
	ctx := r.Context()
	key := tokenID(r)
	control := http.NewResponseController(w)
	opened := false
	for ctx.Err() == nil {
		changed := s.Engine.Watch(id)
		var upto int64
		var status string
		err := s.db.QueryRowContext(ctx, `SELECT t.seq,t.status FROM fs_tasks t
        JOIN fs_sessions a ON a.user_id=t.owner_id AND a.digest=? AND a.expires_at>UTC_TIMESTAMP(6)
        JOIN fs_users u ON u.id=t.owner_id AND u.status='ACTIVE'
        WHERE t.id=? AND t.owner_id=?`, key, id, u.ID).Scan(&upto, &status)
		if err != nil {
			if opened {
				return nil
			}
			return err
		}
		if after > upto {
			return bad("请求的事件序号超出当前任务进度")
		}
		if !opened {
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store, no-transform")
			w.Header().Set("X-Accel-Buffering", "no")
			opened = true
		}
		_ = control.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if after < upto {
			events, err := s.history(ctx, id, after, upto)
			if err != nil {
				return nil
			}
			for _, ev := range events {
				var payload map[string]json.RawMessage
				if json.Unmarshal(ev.Data, &payload) != nil || payload == nil {
					return nil
				}
				for k, v := range (response{"taskId": ev.Task, "sequence": ev.Seq, "turnNo": ev.Turn, "schemaVersion": ev.Schema, "timestamp": ev.Created}) {
					payload[k], _ = json.Marshal(v)
				}
				data, err := json.Marshal(response{"step": ev.Type, "data": payload})
				if err != nil {
					return nil
				}
				if _, err = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", ev.Seq, data); err != nil {
					return nil
				}
				after = ev.Seq
			}
		} else if !agent.Terminal(status) {
			if _, err = fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return nil
			}
		}
		if agent.Terminal(status) {
			fmt.Fprint(w, "data: [DONE]\n\n")
			_ = control.Flush()
			return nil
		}
		if control.Flush() != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-changed:
		case <-time.After(time.Second):
		}
	}
	return nil
}

// trace 按同一任务读取持久化事件、动作与观察耗时。
func (s *server) trace(w http.ResponseWriter, r *http.Request, u user) error {
	t, err := s.getTask(r, u)
	if err != nil {
		return err
	}
	events, err := s.history(r.Context(), t.ID, 0, t.Sequence)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(r.Context(), "SELECT turn_no,tool,action,status,duration_ms FROM fs_turns WHERE task_id=? ORDER BY turn_no", t.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	calls := []response{}
	for rows.Next() {
		var turn, ms int
		var name, status string
		var action json.RawMessage
		if err = rows.Scan(&turn, &name, &action, &status, &ms); err != nil {
			return err
		}
		calls = append(calls, response{"turnNo": turn, "toolName": name, "action": action, "status": status, "durationMs": ms})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return ok(w, response{"taskId": t.ID, "status": t.Status, "task": t, "events": events, "toolCalls": calls, "stopReason": t.Reason})
}

// logs 普通用户读取自己的原始步骤，管理入口仅列出阶段元数据。
func (s *server) logs(w http.ResponseWriter, r *http.Request, u user) error {
	if !asAdmin(r, u) {
		t, err := s.getTask(r, u)
		if err != nil {
			return err
		}
		list, err := s.history(r.Context(), t.ID, 0, t.Sequence)
		if err != nil {
			return err
		}
		return ok(w, list)
	}
	id, err := idOf(r)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(r.Context(), "SELECT seq,step,turn_no,created_at FROM fs_events WHERE task_id=? ORDER BY seq", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []response{}
	for rows.Next() {
		var seq, turn int
		var step string
		var ts time.Time
		if err = rows.Scan(&seq, &step, &turn, &ts); err != nil {
			return err
		}
		out = append(out, response{"sequence": seq, "type": step, "turnNo": turn, "createdAt": ts})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(out) == 0 {
		return sql.ErrNoRows
	}
	return ok(w, out)
}
