package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Serve 用固定数量的工作协程消费数据库队列，生命周期由进程控制，与浏览器连接解耦。
func (e *Engine) Serve(ctx context.Context, workers int) {
	var wg sync.WaitGroup
	for range min(max(workers, 1), 8) {
		wg.Go(func() {
			timer := time.NewTimer(0)
			defer timer.Stop()
			for ctx.Err() == nil {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				case <-e.wake:
				}
				for ctx.Err() == nil {
					t, err := e.claim(ctx)
					if errors.Is(err, sql.ErrNoRows) {
						break
					}
					if err != nil {
						if ctx.Err() == nil {
							slog.Error("暂时无法领取任务")
						}
						break
					}
					if t != nil {
						e.run(ctx, t)
					}
				}
				timer.Reset(time.Second)
			}
		})
	}
	wg.Wait()
}

// run 在任务截止前续租。进程中止或失去租约时停止本地执行。
func (e *Engine) run(parent context.Context, t *task) {
	// 发生异常时保留最近完整动作，过期后有界重试，日志不携带文档或用户原文。
	defer func() {
		if recover() != nil {
			slog.Error("研究执行异常，等待恢复", "task", t.id)
		}
	}()
	ctx, cancel := context.WithDeadline(parent, t.deadline)
	defer cancel()
	end := make(chan struct{})
	go func() {
		defer close(end)
		timer := time.NewTicker(4 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if e.renew(ctx, t.id, t.epoch) != nil {
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-end }()
	err := e.process(ctx, t)
	if parent.Err() != nil {
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = e.fail(parent, t, "已达到研究时长上限")
	}
	if errors.Is(err, errAction) {
		err = e.fail(parent, t, "已保存动作与请求或执行策略不一致")
	}
	if err != nil && !errors.Is(err, errLease) && !errors.Is(err, context.Canceled) {
		slog.Warn("轮次未提交，将在租约过期后重试", "task", t.id)
	}
}

// fail 只有当前代次仍然有效时才允许把任务标记为失败。
func (e *Engine) fail(ctx context.Context, t *task, reason string) error {
	return e.fenced(ctx, t, func(tx *sql.Tx) error { return t.stop(ctx, tx, "FAILED", reason) })
}

// process 每轮只执行一个工具。动作确定后先持久化，再读取外部信息。
func (e *Engine) process(ctx context.Context, t *task) error {
	for ctx.Err() == nil {
		tool := next(t.Request, t.State)
		if tool == "" {
			return e.finish(ctx, t)
		}
		turn := len(t.State.Done) + 1
		if turn > min(t.Request.Budget.Turns, t.Request.Budget.Calls) {
			return e.fail(ctx, t, "已达到轮次或工具调用上限")
		}
		a, err := e.plan(ctx, t, turn, tool)
		if err != nil {
			return err
		}
		start := time.Now()
		child, cancel := context.WithTimeout(ctx, 30*time.Second)
		state, obs, err := e.observe(child, t.owner, t.Frozen, a)
		cancel()
		if err != nil {
			return err
		}
		if err = e.record(ctx, t, a, state, obs, time.Since(start).Milliseconds()); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// plan 优先复用已打开的动作。模型请求与只读工具都在事务外执行，工具启动前动作已持久化。
func (e *Engine) plan(ctx context.Context, t *task, turn int, tool string) (Action, error) {
	var a Action
	var raw, sum []byte
	var status string
	err := e.DB.QueryRowContext(ctx, "SELECT action,action_hash,status FROM fs_turns WHERE task_id=? AND turn_no=?", t.id, turn).Scan(&raw, &sum, &status)
	if err == nil {
		if status != "PLANNED" || json.Unmarshal(raw, &a) != nil || a.Tool != tool {
			return a, errAction
		}
		canonical, err := json.Marshal(a)
		digest := sha256.Sum256(canonical)
		if err != nil || !bytes.Equal(digest[:], sum) {
			return a, errAction
		}
		return a, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return a, err
	}
	decision := t.State.Decision
	if turn == 1 {
		decision = e.decide(ctx, t.Request, t.State.ETF)
	}
	a = Action{tool, t.Request.Ticker, t.Request.Year, t.Request.Date, decision}
	raw, err = json.Marshal(a)
	if err != nil {
		return a, err
	}
	digest := sha256.Sum256(raw)
	err = e.fenced(ctx, t, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO fs_turns(task_id,turn_no,tool,action,action_hash,status) VALUES(?,?,?,?,?,'PLANNED')`, t.id, turn, a.Tool, raw, digest[:])
		if err != nil {
			return err
		}
		events := []event{}
		if turn == 1 {
			events = append(events, event{"plan_created", turn, Payload{"plan": Payload{"goal": t.Request.Question, "intent": decision.Selected, "searchMode": t.Request.Mode}, "decision": decision, "degraded": decision.Mode == "FALLBACK", "degradedReason": decision.Reason}})
		}
		events = append(events, event{"tool_started", turn, Payload{"toolName": tool, "action": a}})
		return t.appendEvents(ctx, tx, events...)
	})
	return a, err
}

// record 同一事务完成观察、检查点和事件。若提交结果不明确，由下一代工作进程重读数据库。
func (e *Engine) record(ctx context.Context, t *task, a Action, s State, obs observation, ms int64) error {
	turn := len(s.Done)
	cp, err := json.Marshal(s)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(obs)
	if err != nil {
		return err
	}
	f := Frozen{t.Request, s}
	sum, err := f.Digest(t.owner)
	if err != nil {
		return err
	}
	err = e.fenced(ctx, t, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE fs_turns SET status='COMPLETED',observation=?,duration_ms=?
  WHERE task_id=? AND turn_no=? AND status='PLANNED' AND tool=?`, raw, ms, t.id, turn, a.Tool)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return errAction
		}
		if _, err = tx.ExecContext(ctx, `UPDATE fs_tasks SET checkpoint=?,checkpoint_hash=?,lease_until=TIMESTAMPADD(SECOND,12,UTC_TIMESTAMP(6)) WHERE id=?`, cp, sum[:], t.id); err != nil {
			return err
		}
		events := []event{{"tool_completed", turn, Payload{"toolName": a.Tool, "result": obs.Result, "summary": obs.Summary, "durationMs": ms, "warning": obs.Warning}}}
		if target := next(t.Request, s); obs.Warning != "" && target != "" {
			events = append(events, event{"replanned", turn, Payload{"plan": Payload{"goal": t.Request.Question, "nextTool": target, "reason": obs.Warning}, "evidenceCount": len(s.Evidence)}})
		}
		return t.appendEvents(ctx, tx, events...)
	})
	if err == nil {
		t.State = s
	}
	return err
}

// finish 报告版本、快照、审查结果和任务终态一次提交。失败或证据不足时不创建报告。
func (e *Engine) finish(ctx context.Context, t *task) error {
	turn := len(t.State.Done)
	if !t.State.Covered || !hasCoverage(t.State) || t.State.Risk == nil {
		reason := strings.Join(t.State.Notes, "。")
		if reason == "" {
			reason = "没有足够的一致证据支持本次研究"
		}
		return e.fenced(ctx, t, func(tx *sql.Tx) error { return t.stop(ctx, tx, Insufficient, reason) })
	}
	title, body := render(t.Frozen)
	review, ok := evaluate(t.Frozen, body)
	raw, err := json.Marshal(t.Frozen)
	if err != nil {
		return err
	}
	sum, err := t.Digest(t.owner)
	if err != nil {
		return err
	}
	return e.fenced(ctx, t, func(tx *sql.Tx) error {
		if err := t.appendEvents(ctx, tx, event{"synthesis_started", turn, Payload{}}, event{"synthesis_completed", turn, Payload{"generationMode": "deterministic", "attempt": 1}}, event{"review_completed", turn, review}); err != nil {
			return err
		}
		if !ok {
			return t.stop(ctx, tx, "FAILED", "数字、引用或合规审查未通过")
		}
		var version int
		if err := tx.QueryRowContext(ctx, "SELECT version FROM fs_threads WHERE owner_id=? AND thread_id=? FOR UPDATE", t.owner, t.Request.Thread).Scan(&version); err != nil {
			return err
		}
		version++
		if _, err := tx.ExecContext(ctx, "UPDATE fs_threads SET version=? WHERE owner_id=? AND thread_id=?", version, t.owner, t.Request.Thread); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO fs_reports(task_id,owner_id,thread_id,version,ticker,title,content,snapshot,digest) VALUES(?,?,?,?,?,?,?,?,?)`, t.id, t.owner, t.Request.Thread, version, t.Request.Ticker, title, body, raw, sum[:])
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		status, err := tx.ExecContext(ctx, "UPDATE fs_tasks SET status='COMPLETED',lease_until=NULL WHERE id=? AND deadline>UTC_TIMESTAMP(6)", t.id)
		if err != nil {
			return err
		}
		if n, _ := status.RowsAffected(); n != 1 {
			return errLease
		}
		return t.appendEvents(ctx, tx, event{"run_completed", turn, Payload{"reportId": id, "threadId": t.Request.Thread, "version": version, "finalReport": body, "status": Completed}})
	})
}

// DecodeFrozen 按规范化结构验签，避免 MySQL 对 JSON 字段排序影响摘要。
func DecodeFrozen(owner int64, raw, digest []byte, body string) (Frozen, error) {
	var f Frozen
	if json.Unmarshal(raw, &f) != nil || f.State.Schema != Schema {
		return f, errAction
	}
	got, err := f.Digest(owner)
	if err != nil || !bytes.Equal(got[:], digest) {
		return f, errAction
	}
	if _, ok := evaluate(f, body); !ok {
		return f, errAction
	}
	return f, nil
}
