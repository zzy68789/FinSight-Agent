package agent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
	"github.com/zzy68789/FinSight-Agent/go/internal/testdb"
)

// 每次使用独立随机账号，仅清理该账号的测试数据，禁止清库。
func isolated(t *testing.T) (*Engine, int64) {
	t.Helper()
	conn := testdb.Open(t)
	catalog, err := filing.Load()
	if err != nil {
		t.Fatal(err)
	}
	result, err := conn.Exec("INSERT INTO fs_users(username,password_hash) VALUES(?,?)", "test_"+NewID(), "test")
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := result.LastInsertId()
	t.Cleanup(func() {
		for _, table := range []string{"fs_events", "fs_turns"} {
			if _, err := conn.Exec("DELETE FROM "+table+" WHERE task_id IN (SELECT id FROM fs_tasks WHERE owner_id=?)", owner); err != nil {
				t.Error(err)
			}
		}
		for _, table := range []string{"fs_documents", "fs_reports", "fs_tasks", "fs_threads"} {
			if _, err := conn.Exec("DELETE FROM "+table+" WHERE owner_id=?", owner); err != nil {
				t.Error(err)
			}
		}
		if _, err := conn.Exec("DELETE FROM fs_users WHERE id=?", owner); err != nil {
			t.Error(err)
		}
	})
	return New(conn, catalog, nil, nil), owner
}

func example() Request {
	return Request{Ticker: "600519", Year: 2025, Date: "2026-04-17", Mode: "filing", Question: "复核归母净利润与经营现金流", Thread: "sample"}
}
func mustClaim(t *testing.T, e *Engine, id int64) *task {
	t.Helper()
	task, err := e.claim(t.Context())
	if err != nil || task == nil || task.id != id {
		t.Fatalf("未能接手预期的测试任务 %d，须使用没有其他消费者的测试库: %v", id, err)
	}
	return task
}

func TestLeaseReplay(t *testing.T) {
	e, user := isolated(t)
	ctx := t.Context()
	id, err := e.Submit(ctx, user, example(), "sample")
	if err != nil {
		t.Fatal(err)
	}
	job := mustClaim(t, e, id)
	a, err := e.plan(ctx, job, 1, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec("UPDATE fs_tasks SET lease_until=UTC_TIMESTAMP(6) WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	receiver := New(e.DB, e.Catalog, nil, nil)
	next := mustClaim(t, receiver, id)
	if next.epoch != job.epoch+1 {
		t.Fatal("未提高租约代次")
	}
	fresh, err := receiver.plan(ctx, next, 1, resolve)
	if err != nil || fresh != a {
		t.Fatalf("恢复时改变了原动作: %v", err)
	}
	if !errors.Is(e.fail(ctx, job, "旧实例迟到的写入"), errLease) {
		t.Fatal("旧实例仍有写入权")
	}
	if err := receiver.process(ctx, next); err != nil {
		t.Fatal(err)
	}
	var body, status string
	var snapshot, digest []byte
	err = e.DB.QueryRow("SELECT t.status,r.content,r.snapshot,r.digest FROM fs_tasks t JOIN fs_reports r ON t.id=r.task_id WHERE t.id=?", id).Scan(&status, &body, &snapshot, &digest)
	if err != nil || status != Completed {
		t.Fatalf("未生成报告 %s %v", status, err)
	}
	if _, err = DecodeFrozen(user, snapshot, digest, body); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeFrozen(user, snapshot, digest, body+"修改"); err == nil {
		t.Fatal("报告篡改未被发现")
	}
	if _, err = DecodeFrozen(user+1, snapshot, digest, body); err == nil {
		t.Fatal("摘要未绑定用户")
	}
	var resumed, plans, final, count, maxSeq int
	err = e.DB.QueryRow(`SELECT SUM(step='run_resumed'),SUM(step='plan_created'),SUM(step='run_completed'),COUNT(*),MAX(seq) FROM fs_events WHERE task_id=?`, id).Scan(&resumed, &plans, &final, &count, &maxSeq)
	if err != nil || resumed != 1 || plans != 1 || final != 1 || count != maxSeq {
		t.Fatalf("事件序号不连续或重复 %d,%d,%d,%d,%d %v", resumed, plans, final, count, maxSeq, err)
	}
}

func TestIdempotencyAndVersioning(t *testing.T) {
	e, user := isolated(t)
	ctx := t.Context()
	var wg sync.WaitGroup
	ids := make([]int64, 16)
	for i := range ids {
		wg.Go(func() {
			id, err := e.Submit(ctx, user, example(), "duplicate")
			if err != nil {
				t.Error(err)
			}
			ids[i] = id
		})
	}
	wg.Wait()
	if len(slices.Compact(ids)) != 1 {
		t.Fatalf("重复提交 %v", ids)
	}
	req := example()
	req.Question = "另一个问题"
	if _, err := e.Submit(ctx, user, req, "duplicate"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := e.Submit(ctx, user, example(), ""); err != nil {
			t.Fatal(err)
		}
	}
	for range 6 {
		wg.Go(func() {
			job, err := e.claim(ctx)
			if err != nil || job == nil {
				t.Errorf("领取失败 %v", err)
				return
			}
			if err = e.process(ctx, job); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var versions string
	if err := e.DB.QueryRow("SELECT GROUP_CONCAT(version ORDER BY version) FROM fs_reports WHERE owner_id=?", user).Scan(&versions); err != nil || versions != "1,2,3,4,5,6" {
		t.Fatalf("版本不连续 %q %v", versions, err)
	}
}

func TestCancellationAndCorruption(t *testing.T) {
	e, user := isolated(t)
	ctx := t.Context()
	for _, scenario := range []string{"cancel", "state", "action", "budget", "time", "early", "recoveries"} {
		req := example()
		switch scenario {
		case "budget":
			req.Budget.Turns = 1
		case "early":
			req.Date = "2026-04-16"
		}
		id, err := e.Submit(ctx, user, req, scenario)
		if err != nil {
			t.Fatal(err)
		}
		job := mustClaim(t, e, id)
		want := "FAILED"
		switch scenario {
		case "cancel":
			if _, err := e.Cancel(ctx, user+1, id); !errors.Is(err, sql.ErrNoRows) {
				t.Fatal(err)
			}
			if _, err := e.Cancel(ctx, user, id); err != nil {
				t.Fatal(err)
			}
			if !errors.Is(e.process(ctx, job), errLease) {
				t.Fatal("取消未生效")
			}
			want = "CANCELLED"
		case "action":
			if _, err := e.plan(ctx, job, 1, resolve); err != nil {
				t.Fatal(err)
			}
			if _, err := e.DB.Exec("UPDATE fs_turns SET action=JSON_SET(action,'$.ticker','000333') WHERE task_id=?", id); err != nil {
				t.Fatal(err)
			}
			e.run(ctx, job)
		case "state", "time", "recoveries":
			field := map[string]string{"state": "checkpoint=JSON_SET(checkpoint,'$.schema','unknown')", "time": "deadline=UTC_TIMESTAMP(6)", "recoveries": "retry_count=3"}[scenario]
			if _, err := e.DB.Exec("UPDATE fs_tasks SET lease_until=UTC_TIMESTAMP(6),"+field+" WHERE id=?", id); err != nil {
				t.Fatal(err)
			}
			if v, err := e.claim(ctx); v != nil || err != nil {
				t.Fatalf("未关闭异常任务 %v", err)
			}
		case "budget", "early":
			e.run(ctx, job)
			if scenario == "early" {
				want = Insufficient
			}
		}
		var status string
		var count int
		if err = e.DB.QueryRow("SELECT status,(SELECT COUNT(*) FROM fs_reports WHERE task_id=t.id) FROM fs_tasks t WHERE id=?", id).Scan(&status, &count); err != nil || status != want || count != 0 {
			t.Fatalf("%s 发生错误 %s %d %v", scenario, status, count, err)
		}
	}
}

func TestWorkerShutdown(t *testing.T) {
	e, user := isolated(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	exit := make(chan bool)
	go func() { e.Serve(ctx, 2); close(exit) }()
	req := example()
	req.Question = "拆解利润"
	id, err := e.Submit(ctx, user, req, fmt.Sprint(user))
	if err != nil {
		t.Fatal(err)
	}
	for {
		wake := e.Watch(id)
		var status string
		if err = e.DB.QueryRow("SELECT status FROM fs_tasks WHERE id=?", id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if Terminal(status) {
			if status != Completed {
				t.Fatal(status)
			}
			break
		}
		select {
		case <-wake:
		case <-ctx.Done():
			t.Fatal("消费超时")
		}
	}
	cancel()
	<-exit
}
