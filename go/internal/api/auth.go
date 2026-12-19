package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

type credentials struct {
	Username string `json:"username"` // 用户名
	Password string `json:"password"` // 仅用于本次注册或验证的明文，不记录日志
	Email    string `json:"email"`    // 可选联系邮箱
}

var username = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_-]{3,48}$`)

const userFields = "u.id,u.username,u.email,u.role,u.status,u.created_at"

var invalid = fail(401, "用户名或密码不正确，或账号不可用")

func ip(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// tokenID 从当前请求计算会话摘要，数据库不存明文令牌。
func tokenID(r *http.Request) []byte {
	name, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(name, "Bearer") || len(token) != 43 {
		return nil
	}
	digest := sha256.Sum256([]byte(token))
	return digest[:]
}

// session 同时校验令牌有效期和账号状态，角色以数据库当前值为准。
func (s *server) session(r *http.Request) (user, error) {
	var u user
	key := tokenID(r)
	denied := fail(401, "请先登录，或重新登录已过期的账号")
	if key == nil {
		return u, denied
	}
	err := s.db.QueryRowContext(r.Context(), `SELECT `+userFields+` FROM fs_sessions a JOIN fs_users u ON a.user_id=u.id
 WHERE a.digest=? AND a.expires_at>UTC_TIMESTAMP(6) AND u.status='ACTIVE'`, key).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Status, &u.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return u, denied
	}
	return u, err
}

// CreateUser 供注册和服务器本地初始化使用。公开注册固定普通权限，密码以字节限制，禁止静默截断。
func CreateUser(ctx context.Context, db *sql.DB, name, password, email string, isAdmin bool) (int64, error) {
	if !username.MatchString(name) {
		return 0, bad("用户名为 3 至 48 个汉字、字母、数字、下划线或短横线")
	}
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return 0, bad("密码至少 8 个字符，最多 72 字节")
	}
	if email != "" {
		addr, err := mail.ParseAddress(email)
		if err != nil || addr.Address != email || len(email) > 254 {
			return 0, bad("邮箱格式不正确")
		}
	}
	role := "USER"
	if isAdmin {
		role = "ADMIN"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	result, err := db.ExecContext(ctx, "INSERT INTO fs_users(username,email,password_hash,role) VALUES(?,?,?,?)", name, email, hash, role)
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return 0, fail(409, "用户名已被使用")
	}
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// auth 限制登录与注册的请求频率和计算并发，成功后签发独立会话。
func (s *server) auth(w http.ResponseWriter, r *http.Request, _ user) error {
	if !s.limits.allow("auth:"+ip(r), 40) {
		return busy()
	}
	var c credentials
	if err := decode(w, r, &c); err != nil {
		return err
	}
	c.Username = strings.TrimSpace(c.Username)
	c.Email = strings.TrimSpace(c.Email)
	ctx := r.Context()
	select {
	case s.authSlots <- struct{}{}:
		defer func() { <-s.authSlots }()
	default:
		return busy()
	}
	var u user
	var hash []byte
	create := strings.HasSuffix(r.URL.Path, "/register")
	if create {
		if !s.Registration {
			return fail(403, "此服务已关闭公开注册")
		}
		if _, err := CreateUser(ctx, s.db, c.Username, c.Password, c.Email, false); err != nil {
			return err
		}
	}
	err := s.db.QueryRowContext(ctx, `SELECT `+userFields+`,u.password_hash FROM fs_users u WHERE u.username=?`, c.Username).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Status, &u.Created, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// 空账号同样执行一次昂贵校验，避免明显的时延差。
		_, _ = bcrypt.GenerateFromPassword([]byte("unknown"), bcrypt.DefaultCost)
		return invalid
	}
	if err != nil {
		return err
	}
	if !create && (len(c.Password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil) || u.Status != "ACTIVE" {
		return invalid
	}
	var random [32]byte
	rand.Read(random[:])
	u.Token = base64.RawURLEncoding.EncodeToString(random[:])
	digest := sha256.Sum256([]byte(u.Token))
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var active string
	if err = tx.QueryRowContext(ctx, "SELECT status FROM fs_users WHERE id=? FOR UPDATE", u.ID).Scan(&active); err != nil {
		return err
	}
	if active != "ACTIVE" {
		return invalid
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO fs_sessions(digest,user_id,expires_at) VALUES(?,?,TIMESTAMPADD(HOUR,24,UTC_TIMESTAMP(6)))`, digest[:], u.ID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// 到期时间由会话查询强制校验。清理单独提交，避免并发登录时锁住新会话插入区间。
	_, _ = s.db.ExecContext(ctx, "DELETE FROM fs_sessions WHERE expires_at<=UTC_TIMESTAMP(6) LIMIT 100")
	return ok(w, u)
}

// logout 仅注销当前账号本次提交的会话。
func (s *server) logout(w http.ResponseWriter, r *http.Request, u user) error {
	if _, err := s.db.ExecContext(r.Context(), "DELETE FROM fs_sessions WHERE user_id=? AND digest=?", u.ID, tokenID(r)); err != nil {
		return err
	}
	return ok(w, true)
}
