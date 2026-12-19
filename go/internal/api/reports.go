package api

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/agent"
	"github.com/zzy68789/FinSight-Agent/go/internal/exporter"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

type report struct {
	ID       int64         `json:"reportId"`               // 报告主键
	Task     int64         `json:"taskId"`                 // 生成该报告的任务号
	Thread   string        `json:"threadId"`               // 同用户会话编号
	Version  int           `json:"version"`                // 同一会话中的版本顺序
	Ticker   string        `json:"ticker"`                 // 关联证券
	Title    string        `json:"title"`                  // 归档标题
	Favorite bool          `json:"favorite"`               // 当前账号是否收藏
	Created  time.Time     `json:"createdAt"`              // 归档时间
	Content  string        `json:"content,omitempty"`      // 正文，列表页省略
	Hash     string        `json:"snapshotHash,omitempty"` // 供核对的快照摘要
	Snapshot *agent.Frozen `json:"snapshot,omitempty"`     // 回放所需的请求与计算依据
}

const columns = "id,task_id,thread_id,version,ticker,title,favorite,created_at"

// reports 按用户、会话或管理范围查询未删除报告，列表不加载完整快照。
func (s *server) reports(w http.ResponseWriter, r *http.Request, u user) error {
	sqlText := "SELECT " + columns + " FROM fs_reports WHERE deleted_at IS NULL"
	var args []any
	if !asAdmin(r, u) {
		sqlText += " AND owner_id=?"
		args = append(args, u.ID)
	}
	if thread := r.PathValue("thread"); thread != "" {
		if !agent.Identifier.MatchString(thread) {
			return bad("会话编号无效")
		}
		sqlText += " AND thread_id=?"
		args = append(args, thread)
	}
	if term := strings.TrimSpace(r.URL.Query().Get("keyword")); term != "" {
		if len(term) > 500 {
			return bad("搜索关键词过长")
		}
		if asAdmin(r, u) {
			sqlText += " AND (INSTR(title,?)>0 OR INSTR(ticker,?)>0)"
			args = append(args, term, term)
		} else {
			sqlText += " AND (INSTR(title,?)>0 OR INSTR(ticker,?)>0 OR INSTR(content,?)>0)"
			args = append(args, term, term, term)
		}
	}
	if !asAdmin(r, u) && r.URL.Query().Get("favoriteOnly") == "true" {
		sqlText += " AND favorite=1"
	}
	if cursor := r.URL.Query().Get("before"); cursor != "" {
		id, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || id < 1 {
			return bad("分页游标无效")
		}
		sqlText += " AND id<?"
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(r.Context(), sqlText+" ORDER BY id DESC LIMIT 100", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []report{}
	for rows.Next() {
		var v report
		if err = rows.Scan(&v.ID, &v.Task, &v.Thread, &v.Version, &v.Ticker, &v.Title, &v.Favorite, &v.Created); err != nil {
			return err
		}
		if asAdmin(r, u) {
			v.Thread = ""
			v.Favorite = false
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return ok(w, out)
}

// loadReport 所有正文、导出和副本核验共用归属与冻结摘要检查，软删除后不再公开。
func (s *server) loadReport(r *http.Request, u user, byTask bool) (report, error) {
	var v report
	id, err := idOf(r)
	if err != nil {
		return v, err
	}
	column := "id"
	if byTask {
		column = "task_id"
	}
	var raw, digest []byte
	err = s.db.QueryRowContext(r.Context(), "SELECT "+columns+",content,snapshot,digest FROM fs_reports WHERE "+column+"=? AND owner_id=? AND deleted_at IS NULL", id, u.ID).Scan(&v.ID, &v.Task, &v.Thread, &v.Version, &v.Ticker, &v.Title, &v.Favorite, &v.Created, &v.Content, &raw, &digest)
	if err != nil {
		return v, err
	}
	f, err := agent.DecodeFrozen(u.ID, raw, digest, v.Content)
	if err != nil {
		return v, fail(409, "报告快照校验失败，已停止读取")
	}
	v.Snapshot = &f
	v.Hash = hex.EncodeToString(digest)
	return v, nil
}

// report 仅返回当前用户可见的归档详情。
func (s *server) report(w http.ResponseWriter, r *http.Request, u user) error {
	v, err := s.loadReport(r, u, false)
	if err != nil {
		return err
	}
	return ok(w, v)
}

// draft 逐行复核用户副本，保留原报告和证据不变。
func (s *server) draft(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		Markdown string `json:"markdown"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Markdown) == "" || filing.UTF16Len(in.Markdown) > 32000 || strings.Count(in.Markdown, "\n") >= 500 {
		return bad("副本不能为空，最多 32000 字、500 行")
	}
	v, err := s.loadReport(r, u, true)
	if err != nil {
		return err
	}
	return ok(w, agent.CheckDraft(v.Content, in.Markdown))
}

// replay 读取原研究时点的证据与结果，不重新调用外部服务。
func (s *server) replay(w http.ResponseWriter, r *http.Request, u user) error {
	t, err := s.getTask(r, u)
	if err != nil {
		return err
	}
	var state agent.State
	var hash string
	if t.Status == agent.Completed {
		v, err := s.loadReport(r, u, true)
		if err != nil {
			return err
		}
		state = v.Snapshot.State
		hash = v.Hash
	} else {
		var raw []byte
		if err = s.db.QueryRowContext(r.Context(), "SELECT checkpoint FROM fs_tasks WHERE id=? AND owner_id=?", t.ID, u.ID).Scan(&raw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &state); err != nil {
			return err
		}
	}
	period := ""
	if len(state.Evidence) > 0 {
		period = state.Evidence[0].Period
	}
	snap, err := json.Marshal(response{"fullCode": state.FullCode, "reportPeriod": period, "riskAssessment": state.Risk, "marketSeries": state.Quotes, "snapshotHash": hash})
	if err != nil {
		return err
	}
	evidence, metrics := []string{}, []string{}
	for _, x := range state.Evidence {
		b, err := json.Marshal(x)
		if err != nil {
			return err
		}
		evidence = append(evidence, string(b))
	}
	for _, x := range state.Metrics {
		b, err := json.Marshal(x)
		if err != nil {
			return err
		}
		metrics = append(metrics, string(b))
	}
	return ok(w, response{"taskId": t.ID, "snapshotJson": string(snap), "evidenceJson": evidence, "metricsJson": metrics, "snapshotHash": hash})
}

// feedback 把纠错类型和描述关联到可访问的研究任务。
func (s *server) feedback(w http.ResponseWriter, r *http.Request, u user) error {
	t, err := s.getTask(r, u)
	if err != nil {
		return err
	}
	var data struct {
		Type   string `json:"feedback_type"`
		Detail string `json:"detail"`
	}
	if err = decode(w, r, &data); err != nil {
		return err
	}
	if !slices.Contains([]string{"数字错", "引用错", "逻辑错", "信息过期", "证据不足", "其他"}, data.Type) || filing.UTF16Len(data.Detail) > 1000 {
		return bad("请选择反馈类型，说明不超过 1000 字")
	}
	result, err := s.db.ExecContext(r.Context(), "INSERT INTO fs_feedback(owner_id,task_id,category,detail) VALUES(?,?,?,?)", u.ID, t.ID, data.Type, data.Detail)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	return ok(w, response{"feedbackId": id, "taskId": t.ID})
}

// favorite 仅更新当前用户所属报告的收藏标记。
func (s *server) favorite(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := idOf(r)
	if err != nil {
		return err
	}
	val, err := strconv.ParseBool(r.URL.Query().Get("favorite"))
	if err != nil {
		return bad("请指定收藏状态")
	}
	result, err := s.db.ExecContext(r.Context(), "UPDATE fs_reports SET favorite=? WHERE id=? AND owner_id=? AND deleted_at IS NULL", val, id, u.ID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		if err = s.db.QueryRowContext(r.Context(), "SELECT favorite FROM fs_reports WHERE id=? AND owner_id=? AND deleted_at IS NULL", id, u.ID).Scan(&val); err != nil {
			return err
		}
	}
	return ok(w, response{"reportId": id, "favorite": val})
}

// remove 区分本人删除和管理员操作，使用软删除保留任务记录。
func (s *server) remove(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := idOf(r)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	query := "UPDATE fs_reports SET deleted_at=UTC_TIMESTAMP(6) WHERE id=? AND deleted_at IS NULL"
	args := []any{id}
	if asAdmin(r, u) {
		if err = checkAdmin(r.Context(), tx, u.ID); err != nil {
			return err
		}
		if err = addAudit(r.Context(), tx, u.ID, "DELETE_REPORT", id, "软删除报告"); err != nil {
			return err
		}
	} else {
		query += " AND owner_id=?"
		args = append(args, u.ID)
	}
	r1, err := tx.ExecContext(r.Context(), query, args...)
	if err != nil {
		return err
	}
	if n, _ := r1.RowsAffected(); n != 1 {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM fs_documents WHERE report_id=?", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return ok(w, true)
}

// export 校验归属后从归档内容生成指定格式，响应禁止缓存。
func (s *server) export(w http.ResponseWriter, r *http.Request, u user) error {
	v, err := s.loadReport(r, u, false)
	if err != nil {
		return err
	}
	format := r.URL.Query().Get("format")
	data, mime, err := exporter.Encode(v.Content, format)
	if err != nil {
		return bad("可选格式为 md、pdf 和 docx")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"FinSight-%s-v%d.%s\"", v.Ticker, v.Version, format))
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
	return nil
}
