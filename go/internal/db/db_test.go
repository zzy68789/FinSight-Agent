package db_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/zzy68789/FinSight-Agent/go/internal/db"
	"github.com/zzy68789/FinSight-Agent/go/internal/testdb"
)

func TestDatabaseSecrets(t *testing.T) {
	for _, k := range []string{"NAME", "ADDR", "USER", "TLS", "PASSWORD", "PASSWORD_FILE"} {
		t.Setenv("FINSIGHT_DB_"+k, "")
	}
	if _, err := db.Env(); err == nil {
		t.Fatal("缺少密码")
	}
	file := filepath.Join(t.TempDir(), "database-secret")
	if err := os.WriteFile(file, []byte("factory-test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FINSIGHT_DB_PASSWORD_FILE", file)
	t.Setenv("FINSIGHT_DB_TLS", "true")
	c, err := db.Env()
	if err != nil || c.Password != "factory-test" || !c.TLS {
		t.Fatal("没有读取文件或 TLS 配置")
	}
	for _, item := range []struct{ key, value string }{{"ADDR", "unqualified"}, {"NAME", "invalid database"}, {"USER", "root"}, {"PASSWORD", "duplicate"}, {"TLS", "skip-verify"}} {
		t.Run(item.key, func(t *testing.T) {
			t.Setenv("FINSIGHT_DB_"+item.key, item.value)
			if _, err := db.Env(); err == nil {
				t.Fatal("无效配置未拦截")
			}
		})
	}
}

func TestMigrationReentry(t *testing.T) {
	pool := testdb.Open(t)
	ctx := t.Context()
	var name, digest string
	if err := pool.QueryRow("SELECT name,digest FROM fs_migrations ORDER BY name LIMIT 1").Scan(&name, &digest); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := db.Migrate(ctx, pool); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	// 只修改测试库中此版本的校验列，函数退出时恢复原值。
	if _, err := pool.Exec("UPDATE fs_migrations SET digest='invalid' WHERE name=?", name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec("UPDATE fs_migrations SET digest=? WHERE name=? AND digest='invalid'", digest, name); err != nil {
			t.Error(err)
		}
	}()
	if err := db.Migrate(ctx, pool); err == nil {
		t.Fatal("未拒绝迁移漂移")
	}
}
