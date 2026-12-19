// Package testdb 仅用于集成测试。进程恢复用例会短暂锁住测试库的资料表。
package testdb

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/db"
)

// Open 限制目标库名并串行化不同 go test 包，禁止占用已有任务。
func Open(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("FINSIGHT_TEST_MYSQL") != "1" {
		t.Skip("需要显式设置 FINSIGHT_TEST_MYSQL=1 和独立的 *_test 库")
	}
	cfg, err := db.Env()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.Database, "_test") {
		t.Fatal("测试仅连接以 _test 结尾的专用库")
	}
	ctx := t.Context()
	conn, err := db.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	lock, err := conn.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	end := time.Now().Add(60 * time.Second)
	for {
		var ok int
		if err = lock.QueryRowContext(ctx, `SELECT GET_LOCK(CONCAT('fs-test:',LEFT(SHA2(DATABASE(),256),44)),5)`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		if ok == 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("未获得测试库独占锁")
		}
	}
	t.Cleanup(func() {
		_, _ = lock.ExecContext(context.Background(), `SELECT RELEASE_LOCK(CONCAT('fs-test:',LEFT(SHA2(DATABASE(),256),44)))`)
	})
	if err = db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM fs_tasks WHERE status IN ('QUEUED','RUNNING')").Scan(&n); err != nil || n != 0 {
		t.Fatal("测试库有未完成任务或不可读，请提供独立空闲测试库", err)
	}
	return conn
}
