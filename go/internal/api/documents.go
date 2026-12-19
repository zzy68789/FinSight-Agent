package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/zzy68789/FinSight-Agent/go/internal/document"
)

type source struct {
	name   string   // 展示用文档名
	pages  []string // 按页抽取的纯文本
	hash   [32]byte // 用户内去重用的内容摘要
	report any      // 关联报告编号，外部上传时为空
}

// storeSources 逐用户限制资料量，先解析完整批次再提交，失败保留旧资料。单份核验从不调用此方法。
func (s *server) storeSources(ctx context.Context, uid int64, items []source, replace bool) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lock int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM fs_users WHERE id=? FOR UPDATE", uid).Scan(&lock); err != nil {
		return err
	}
	if replace {
		if _, err = tx.ExecContext(ctx, "DELETE FROM fs_documents WHERE owner_id=?", uid); err != nil {
			return err
		}
	}
	for _, item := range items {
		if item.report != nil {
			if err = tx.QueryRowContext(ctx, "SELECT id FROM fs_reports WHERE owner_id=? AND id=? AND deleted_at IS NULL FOR SHARE", uid, item.report).Scan(&lock); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(item.pages)
		if err != nil {
			return err
		}
		if len(raw) > 5<<20 {
			return bad("文档提取文字过多，请缩小范围")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO fs_documents(owner_id,name,pages,digest,report_id) VALUES(?,?,?,?,?)
  ON DUPLICATE KEY UPDATE name=name`, uid, item.name, raw, item.hash[:], item.report)
		if err != nil {
			return err
		}
	}
	var count, size int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(OCTET_LENGTH(pages)),0) FROM fs_documents WHERE owner_id=?", uid).Scan(&count, &size); err != nil {
		return err
	}
	if count > 24 || size > 16<<20 {
		return bad("个人资料上限为 24 份或 16 MiB 提取文字")
	}
	return tx.Commit()
}

// upload 先完成所有文件的限额和文本提取检查，再统一更新当前用户资料。
func (s *server) upload(w http.ResponseWriter, r *http.Request, u user) error {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return document.ErrBusy
	}
	files, _, err := readParts(w, r, "files", "", 5)
	if err != nil {
		return err
	}
	items := []source{}
	for _, f := range files {
		pages, err := s.PDF.Pages(r.Context(), f.data, 120)
		if err != nil {
			return err
		}
		if strings.TrimSpace(strings.Join(pages, "")) == "" {
			return document.ErrPDF
		}
		name := []rune(strings.Map(func(c rune) rune {
			if unicode.IsControl(c) || c == '\\' || c == '/' {
				return '_'
			}
			return c
		}, f.name))
		items = append(items, source{string(name[:min(180, len(name))]), pages, sha256.Sum256(f.data), nil})
	}
	// 兼容旧接口的覆盖语义，新版工作台显式选择追加。
	if err = s.storeSources(r.Context(), u.ID, items, r.URL.Query().Get("append") != "true"); err != nil {
		return err
	}
	return s.documents(w, r, u)
}

// indexReport 把当前账号有权读取的报告转为可检索文本。
func (s *server) indexReport(w http.ResponseWriter, r *http.Request, u user) error {
	v, err := s.loadReport(r, u, false)
	if err != nil {
		return err
	}
	id, title, body := v.ID, v.Title, v.Content
	if err = s.storeSources(r.Context(), u.ID, []source{{title, []string{body}, sha256.Sum256([]byte(body)), id}}, false); err != nil {
		return err
	}
	return ok(w, true)
}

// documents 只列出当前用户的资料索引。
func (s *server) documents(w http.ResponseWriter, r *http.Request, u user) error {
	rows, err := s.db.QueryContext(r.Context(), "SELECT id,name,JSON_LENGTH(pages),OCTET_LENGTH(pages),report_id,created_at FROM fs_documents WHERE owner_id=? ORDER BY id DESC", u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []response{}
	for rows.Next() {
		var id int64
		var name string
		var count, size int
		var report *int64
		var date time.Time
		if err = rows.Scan(&id, &name, &count, &size, &report, &date); err != nil {
			return err
		}
		out = append(out, response{"id": id, "name": name, "pages": count, "bytes": size, "reportId": report, "createdAt": date})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return ok(w, out)
}

// clear 删除当前账号的指定资料或清空个人空间，不影响其他账号。
func (s *server) clear(w http.ResponseWriter, r *http.Request, u user) error {
	query := "DELETE FROM fs_documents WHERE owner_id=?"
	args := []any{u.ID}
	if r.PathValue("id") != "" {
		id, err := idOf(r)
		if err != nil {
			return err
		}
		query += " AND id=?"
		args = append(args, id)
	}
	if _, err := s.db.ExecContext(r.Context(), query, args...); err != nil {
		return err
	}
	return ok(w, true)
}
