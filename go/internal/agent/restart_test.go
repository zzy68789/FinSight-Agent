package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestProcessRecovery 在隔离库中阻塞只读工具，杀掉测试创建的那个进程。重新启动两个实例，
// 验证另一进程接管原动作，最终只落一份报告。此测试需要独占测试库及 LOCK TABLES 权限。
func TestProcessRecovery(t *testing.T) {
	path := os.Getenv("FINSIGHT_PROCESS_BIN")
	if path == "" {
		t.Skip("指定 FINSIGHT_PROCESS_BIN 为当前版本已编译的 API")
	}
	binary, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	e, owner := isolated(t)
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	if _, err = e.DB.Exec("INSERT INTO fs_documents(owner_id,name,pages,digest) VALUES(?,?,?,?)", owner, "私有测试资料", `["600519 公司发布年度报表，归母净利润与经营活动现金流量。"]`, strings.Repeat("x", 32)); err != nil {
		t.Fatal(err)
	}
	launch := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, binary)
		for _, v := range os.Environ() {
			if strings.HasPrefix(v, "FINSIGHT_DB_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "FINSIGHT_ADDR=127.0.0.1:0", "FINSIGHT_WORKERS=1", "FINSIGHT_CACHE="+t.TempDir())
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		})
		return cmd
	}
	until := func(query string, id int64) {
		for {
			var ready int
			if err := e.DB.QueryRowContext(ctx, query, id).Scan(&ready); err != nil {
				t.Fatal(err)
			}
			if ready > 0 {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal("等待预期状态超时")
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	req := example()
	req.Mode = "document"
	req.Date = Today(time.Now())
	req.Question = "检索资料中归母净利润与经营活动现金流量"
	id, err := e.Submit(ctx, owner, req, "restart")
	if err != nil {
		t.Fatal(err)
	}
	locker, err := e.DB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Close()
	if _, err = locker.ExecContext(ctx, "LOCK TABLES fs_documents WRITE"); err != nil {
		t.Fatal(err)
	}
	defer locker.ExecContext(context.Background(), "UNLOCK TABLES")
	child := launch()
	until(`SELECT COUNT(*) FROM fs_turns WHERE task_id=? AND turn_no=2 AND tool='search_private_documents' AND status='PLANNED'`, id)
	var before string
	if err = e.DB.QueryRow("SELECT HEX(action_hash) FROM fs_turns WHERE task_id=? AND turn_no=2", id).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	var killed *exec.ExitError
	if !errors.As(child.Wait(), &killed) {
		t.Fatal("测试进程未被中断")
	}
	if _, err = locker.ExecContext(ctx, "UNLOCK TABLES"); err != nil {
		t.Fatal(err)
	}
	launch()
	launch()
	until("SELECT COUNT(*) FROM fs_tasks WHERE id=? AND status IN ('COMPLETED','FAILED','INSUFFICIENT_EVIDENCE')", id)
	var after string
	var attempts, reports, plans, completions int
	err = e.DB.QueryRow(`SELECT HEX(a.action_hash), t.retry_count, (SELECT COUNT(*) FROM fs_reports WHERE task_id=t.id),
 (SELECT COUNT(*) FROM fs_events WHERE task_id=t.id AND turn_no=2 AND step='tool_started'),
 (SELECT COUNT(*) FROM fs_events WHERE task_id=t.id AND step='run_completed')
 FROM fs_tasks t JOIN fs_turns a ON t.id=a.task_id WHERE t.id=? AND a.turn_no=2`, id).Scan(&after, &attempts, &reports, &plans, &completions)
	if err != nil || before != after || attempts != 1 || reports != 1 || plans != 1 || completions != 1 {
		t.Fatalf("进程接管结果不正确 %d/%d/%d/%d %v", attempts, reports, plans, completions, err)
	}
}
