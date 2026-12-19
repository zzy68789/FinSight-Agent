package api

import (
	"context"
	"database/sql"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// users 列出账号元数据，省略会话令牌和密码散列。
func (s *server) users(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.db.QueryContext(r.Context(), "SELECT "+userFields+" FROM fs_users u ORDER BY id DESC LIMIT 200")
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []user{}
	for rows.Next() {
		var u user
		if err = rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Status, &u.Created); err != nil {
			return err
		}
		u.Email = ""
		items = append(items, u)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return ok(w, items)
}

// checkAdmin 在写入事务内再次验证操作者的管理员权限。
func checkAdmin(ctx context.Context, tx *sql.Tx, id int64) error {
	var role, status string
	if err := tx.QueryRowContext(ctx, "SELECT role,status FROM fs_users WHERE id=? FOR UPDATE", id).Scan(&role, &status); err != nil {
		return err
	}
	if role != "ADMIN" || status != "ACTIVE" {
		return fail(403, "无此管理权限")
	}
	return nil
}

// addAudit 让管理操作和对应的审计记录同时生效。
func addAudit(ctx context.Context, tx *sql.Tx, id int64, op string, target int64, detail string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO fs_admin_audit(actor_id,operation,target_id,detail) VALUES(?,?,?,?)", id, op, target, detail)
	return err
}

// setUser 管理操作与审计同事务，禁止自降级和自停用。权限变更后撤销目标的全部令牌。
func (s *server) setUser(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := idOf(r)
	if err != nil {
		return err
	}
	if id == u.ID {
		return fail(409, "不能修改自身权限或状态")
	}
	var data struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if err = decode(w, r, &data); err != nil {
		return err
	}
	column, value := "role", data.Role
	if strings.HasSuffix(r.Pattern, "/status") {
		column, value = "status", data.Status
		if value != "ACTIVE" && value != "DISABLED" {
			return bad("账号状态无效")
		}
	} else if value != "ADMIN" && value != "USER" {
		return bad("账号权限无效")
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = checkAdmin(ctx, tx, u.ID); err != nil {
		return err
	}
	var old string
	if err = tx.QueryRowContext(ctx, "SELECT "+column+" FROM fs_users WHERE id=? FOR UPDATE", id).Scan(&old); err != nil {
		return err
	}
	if old != value {
		if _, err = tx.ExecContext(ctx, "UPDATE fs_users SET "+column+"=? WHERE id=?", value, id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM fs_sessions WHERE user_id=?", id); err != nil {
			return err
		}
		if err = addAudit(ctx, tx, u.ID, "USER_"+strings.ToUpper(column), id, old+" → "+value); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return ok(w, response{"userId": id, column: value})
}

// audit 按时间返回管理动作和目标编号。
func (s *server) audit(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.db.QueryContext(r.Context(), "SELECT actor_id,operation,target_id,detail,created_at FROM fs_admin_audit ORDER BY id DESC LIMIT 100")
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []response{}
	for rows.Next() {
		var actor, target int64
		var op, detail string
		var created time.Time
		if err = rows.Scan(&actor, &op, &target, &detail, &created); err != nil {
			return err
		}
		items = append(items, response{"actor": actor, "operation": op, "target": target, "detail": detail, "createdAt": created})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return ok(w, items)
}

// stats 汇总健康和业务状态，不返回密钥或资料正文。
func (s *server) stats(w http.ResponseWriter, r *http.Request, _ user) error {
	var counts [5]int
	err := s.db.QueryRowContext(r.Context(), `SELECT (SELECT COUNT(*) FROM fs_tasks WHERE status='QUEUED'),
 (SELECT COUNT(*) FROM fs_tasks WHERE status='RUNNING'),(SELECT COUNT(*) FROM fs_tasks WHERE status='FAILED'),
 (SELECT COUNT(*) FROM fs_reports WHERE deleted_at IS NULL),(SELECT COUNT(*) FROM fs_feedback)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4])
	if err != nil {
		return err
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	db := s.db.Stats()
	return ok(w, response{"queued": counts[0], "running": counts[1], "failed": counts[2], "reports": counts[3], "feedback": counts[4], "goHeapBytes": stats.HeapAlloc, "dbOpen": db.OpenConnections, "dbInUse": db.InUse, "goroutines": runtime.NumGoroutine()})
}
