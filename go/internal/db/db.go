// Package db 提供 Go 版独立的 MySQL 连接池与可校验迁移，不读取 Java 的数据源配置。
package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Config struct {
	Addr     string // 服务器地址和端口
	Database string // Go 专用库名
	User     string // 仅在本库授权的用户名
	Password string // 通过环境或文件注入，禁止写入日志
	TLS      bool   // 开启时校验证书链与主机名
}

// Env 允许 Docker Secret 和本地环境变量二选一，缺失时不猜默认口令。
func Env() (Config, error) {
	get := func(key string) string { return os.Getenv("FINSIGHT_DB_" + key) }
	c := Config{get("ADDR"), get("NAME"), get("USER"), get("PASSWORD"), get("TLS") == "true"}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:3306"
	}
	if c.Database == "" {
		c.Database = "finsight_go"
	}
	if c.User == "" {
		c.User = "finsight_go"
	}
	if v := get("TLS"); v != "" && v != "true" && v != "false" {
		return c, errors.New("FINSIGHT_DB_TLS 应为 true 或 false")
	}
	if name := get("PASSWORD_FILE"); name != "" {
		if c.Password != "" {
			return c, errors.New("数据库密码和密码文件只能选择一个")
		}
		b, err := os.ReadFile(name)
		if err != nil {
			return c, errors.New("无法读取数据库密码文件")
		}
		c.Password = strings.TrimRight(string(b), "\r\n")
	}
	if c.Password == "" || strings.EqualFold(c.User, "root") {
		return c, errors.New("请配置数据库专用账号与密码，勿使用 root")
	}
	if _, _, e := net.SplitHostPort(c.Addr); e != nil || !regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`).MatchString(c.Database) {
		return c, errors.New("数据库地址或名称无效")
	}
	return c, nil
}

// Open 所有时间戳按 UTC 处理。连接参数分字段传入，口令不经过 URL 拼接。
func Open(ctx context.Context, c Config) (*sql.DB, error) {
	d := mysql.NewConfig()
	d.User = c.User
	d.Passwd = c.Password
	d.Net = "tcp"
	d.Addr = c.Addr
	d.DBName = c.Database
	d.ParseTime = true
	d.Loc = time.UTC
	d.Timeout = 4 * time.Second
	d.ReadTimeout = 12 * time.Second
	d.WriteTimeout = 12 * time.Second
	d.Params = map[string]string{"time_zone": "'+00:00'"}
	if c.TLS {
		d.TLSConfig = "true"
	}
	conn, err := mysql.NewConnector(d)
	if err != nil {
		return nil, errors.New("数据库配置错误")
	}
	pool := sql.OpenDB(conn)
	pool.SetMaxOpenConns(12)
	pool.SetMaxIdleConns(4)
	pool.SetConnMaxLifetime(4 * time.Minute)
	pool.SetConnMaxIdleTime(time.Minute)
	if err = pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, errors.New("无法连接 MySQL，请核对地址、账号、密码、TLS 和库名")
	}
	return pool, nil
}

// Migrate 用同一物理连接持有库级迁移锁。DDL 在 MySQL 中自动提交，各语句必须支持中断后重入。
func Migrate(ctx context.Context, pool *sql.DB) error {
	c, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	var acquired int
	if e := c.QueryRowContext(ctx, "SELECT GET_LOCK(CONCAT('fs:',LEFT(SHA2(DATABASE(),256),44)),8)").Scan(&acquired); e != nil || acquired != 1 {
		return errors.New("无法获取数据库迁移锁")
	}
	defer c.ExecContext(context.Background(), "SELECT RELEASE_LOCK(CONCAT('fs:',LEFT(SHA2(DATABASE(),256),44)))")
	if _, err = c.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS fs_migrations (
 name VARCHAR(128) PRIMARY KEY COMMENT '迁移文件名',
 digest CHAR(64) NOT NULL COMMENT '已执行文件摘要',
 applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '应用时间 UTC'
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='Go 版迁移记录'`); err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		raw, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		h := sha256.Sum256(raw)
		digest := hex.EncodeToString(h[:])
		var prev string
		err = c.QueryRowContext(ctx, "SELECT digest FROM fs_migrations WHERE name=?", name).Scan(&prev)
		if err == nil {
			if prev != digest {
				return fmt.Errorf("已应用迁移 %s 发生变化", name)
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		for _, ddl := range strings.Split(string(raw), ";") {
			if strings.TrimSpace(ddl) != "" {
				if _, err = c.ExecContext(ctx, ddl); err != nil {
					return fmt.Errorf("迁移 %s 失败: %w", name, err)
				}
			}
		}
		if _, err = c.ExecContext(ctx, "INSERT INTO fs_migrations(name,digest) VALUES(?,?)", name, digest); err != nil {
			return err
		}
	}
	return nil
}
