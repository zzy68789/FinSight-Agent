package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

var (
	ErrConflict = errors.New("幂等标识已用于不同请求")
	ErrQueue    = errors.New("仍有多个任务执行中，请稍后提交")
	ErrInput    = errors.New("无效的幂等标识")
	errLease    = errors.New("租约已失效")
	errAction   = errors.New("原有轮次与当前状态不兼容")
)

type Engine struct {
	DB      *sql.DB           // 共享业务连接池
	Catalog *filing.Catalog   // 只读年报目录
	Model   *choice.Client    // 可选的目标选择器
	Sources *Providers        // 只读外部数据适配器
	wake    chan struct{}     // 可合并的新任务通知
	mu      sync.Mutex        // 保护订阅通知通道的更换
	changed [64]chan struct{} // 按任务号分组的事件唤醒通道
}

// New 共享数据源和连接池，任务进度由数据库保存。
func New(db *sql.DB, c *filing.Catalog, m *choice.Client, p *Providers) *Engine {
	e := &Engine{DB: db, Catalog: c, Model: m, Sources: p, wake: make(chan struct{}, 8)}
	for i := range e.changed {
		e.changed[i] = make(chan struct{})
	}
	return e
}

// Watch 只作为本进程唤醒信号。数据库中的有序日志是唯一消费依据，跨实例连接会定期补读。
func (e *Engine) Watch(id int64) <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.changed[uint64(id)%64]
}

// signal 通知本进程的订阅方重新查库，通知本身不携带事件正文。
func (e *Engine) signal(id int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	i := uint64(id) % 64
	close(e.changed[i])
	e.changed[i] = make(chan struct{})
}

// Frozen 保留当时的输入、证据顺序与公式状态，可脱离在线数据源复核副本。
type Frozen struct {
	Request Request `json:"request"` // 固定的研究请求
	State   State   `json:"state"`   // 该轮完整检查点
}

// Digest 摘要覆盖请求、状态和所有者，避免把不同用户的检查点混用。
func (f Frozen) Digest(owner int64) ([32]byte, error) {
	raw, err := json.Marshal(struct {
		Owner    int64
		Snapshot Frozen
	}{owner, f})
	return sha256.Sum256(raw), err
}

type task struct {
	Frozen                          // 执行时持有的请求与状态
	id, owner, epoch, seq int64     // 任务号、用户号、租约代次与末事件序号
	deadline              time.Time // 含排队时间的绝对截止时刻
}

type event struct {
	step string  // 事件类型
	turn int     // 所属轮次
	data Payload // 随业务变更一起提交的内容
}

// appendEvents 调用者已锁定任务行，序号与对应的业务变更同事务生效。
func (t *task) appendEvents(ctx context.Context, tx *sql.Tx, events ...event) error {
	for _, ev := range events {
		data, err := json.Marshal(ev.data)
		if err != nil {
			return err
		}
		t.seq++
		if _, err = tx.ExecContext(ctx, "INSERT INTO fs_events(task_id,seq,step,turn_no,payload) VALUES(?,?,?,?,?)", t.id, t.seq, ev.step, ev.turn, data); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE fs_tasks SET seq=? WHERE id=?", t.seq, t.id)
	return err
}

// Submit 持久化后才通知工作协程。幂等键按账号隔离，对未指定会话的重试也只生成一个任务。
func (e *Engine) Submit(ctx context.Context, owner int64, r Request, key string) (int64, error) {
	if key != "" && !Identifier.MatchString(key) {
		return 0, ErrInput
	}
	if err := r.Normalize(time.Now()); err != nil {
		return 0, errors.Join(ErrInput, err)
	}
	body, err := json.Marshal(r)
	if err != nil {
		return 0, err
	}
	hash := sha256.Sum256(body)
	tx, err := e.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var id int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM fs_users WHERE id=? AND status='ACTIVE' FOR UPDATE", owner).Scan(&id); err != nil {
		return 0, err
	}
	if key != "" {
		var saved []byte
		err = tx.QueryRowContext(ctx, "SELECT id,request_hash FROM fs_tasks WHERE owner_id=? AND dedup=?", owner, key).Scan(&id, &saved)
		if err == nil {
			if !bytes.Equal(saved, hash[:]) {
				return 0, ErrConflict
			}
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM fs_tasks WHERE owner_id=? AND status IN ('QUEUED','RUNNING')", owner).Scan(&count); err != nil {
		return 0, err
	}
	if count >= 8 {
		return 0, ErrQueue
	}
	if r.Thread == "" {
		r.Thread = NewID()
	}
	body, err = json.Marshal(r)
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO fs_threads(owner_id,thread_id) VALUES(?,?) ON DUPLICATE KEY UPDATE version=version", owner, r.Thread); err != nil {
		return 0, err
	}
	code, etf := Security(r.Ticker)
	t := task{owner: owner, Frozen: Frozen{r, State{Schema: Schema, FullCode: code, ETF: etf, Company: r.Ticker, Done: []string{}, Evidence: []Evidence{}, Metrics: []Metric{}, Notes: []string{}}}}
	cp, err := json.Marshal(t.State)
	if err != nil {
		return 0, err
	}
	digest, err := t.Digest(owner)
	if err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO fs_tasks(owner_id,thread_id,dedup,request_hash,request_body,question,ticker,status,checkpoint,checkpoint_hash,deadline)
 VALUES(?,?,NULLIF(?,''),?,?,?,?,'QUEUED',?,?,TIMESTAMPADD(SECOND,?,UTC_TIMESTAMP(6)))`, owner, r.Thread, key, hash[:], body, r.Question, r.Ticker, cp, digest[:], r.Budget.Timeout)
	if err != nil {
		return 0, err
	}
	if t.id, err = result.LastInsertId(); err != nil {
		return 0, err
	}
	if err = t.appendEvents(ctx, tx, event{"run_created", 0, Payload{"threadId": r.Thread, "ticker": r.Ticker, "budget": Payload{"maxTurns": r.Budget.Turns, "maxToolCalls": r.Budget.Calls, "timeoutSeconds": r.Budget.Timeout}, "status": "QUEUED"}}); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	select {
	case e.wake <- struct{}{}:
	default:
	}
	return t.id, nil
}

// stop 在持有任务锁时同步记录终态、停止原因和结束事件。
func (t *task) stop(ctx context.Context, tx *sql.Tx, status, reason string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE fs_tasks SET status=?,stop_reason=?,lease_until=NULL WHERE id=?", status, reason, t.id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE fs_turns SET status='ABORTED' WHERE task_id=? AND status='PLANNED'", t.id); err != nil {
		return err
	}
	return t.appendEvents(ctx, tx, event{"run_stopped", len(t.State.Done), Payload{"reason": reason, "status": status}})
}

// Cancel 对已结束的任务幂等。状态切换后旧工作协程再无写入权。
func (e *Engine) Cancel(ctx context.Context, owner, id int64) (string, error) {
	tx, err := e.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	t := task{id: id, owner: owner}
	var status string
	if err = tx.QueryRowContext(ctx, "SELECT seq,status FROM fs_tasks WHERE id=? AND owner_id=? FOR UPDATE", id, owner).Scan(&t.seq, &status); err != nil {
		return "", err
	}
	if Terminal(status) {
		return status, nil
	}
	if err = t.stop(ctx, tx, "CANCELLED", "任务已由用户取消"); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	e.signal(id)
	return "CANCELLED", nil
}

// claim 使用短事务领取排队或租约过期的任务，先验证原始上下文，绝不猜测不认识的检查点。
func (e *Engine) claim(ctx context.Context) (*task, error) {
	tx, err := e.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var t task
	var req, cp, sum []byte
	var retries int
	var status string
	var expired bool
	err = tx.QueryRowContext(ctx, `SELECT id,owner_id,seq,epoch,request_body,checkpoint,checkpoint_hash,deadline,status,retry_count,deadline<=UTC_TIMESTAMP(6)
 FROM fs_tasks WHERE status='QUEUED' OR (status='RUNNING' AND lease_until<=UTC_TIMESTAMP(6))
 ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&t.id, &t.owner, &t.seq, &t.epoch, &req, &cp, &sum, &t.deadline, &status, &retries, &expired)
	if err != nil {
		return nil, err
	}
	reason := ""
	if json.Unmarshal(req, &t.Request) != nil || json.Unmarshal(cp, &t.State) != nil || t.State.Schema != Schema {
		reason = "检查点版本或格式不兼容"
	}
	digest, err := t.Digest(t.owner)
	if err != nil || !bytes.Equal(digest[:], sum) {
		reason = "检查点或研究请求校验不通过"
	}
	if status == "RUNNING" {
		retries++
		if retries > 3 {
			reason = "超过最大恢复次数"
		}
	}
	if expired {
		reason = "任务已超过时间预算"
	}
	if reason != "" {
		if err = t.stop(ctx, tx, "FAILED", reason); err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		e.signal(t.id)
		return nil, nil
	}
	t.epoch++
	if _, err = tx.ExecContext(ctx, `UPDATE fs_tasks SET status='RUNNING',epoch=?,retry_count=?,lease_until=TIMESTAMPADD(SECOND,12,UTC_TIMESTAMP(6)) WHERE id=?`, t.epoch, retries, t.id); err != nil {
		return nil, err
	}
	if status == "RUNNING" {
		err = t.appendEvents(ctx, tx, event{"run_resumed", len(t.State.Done), Payload{"attempt": retries, "completedTurns": len(t.State.Done)}})
		if err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	e.signal(t.id)
	return &t, nil
}

// fenced 每次提交都重读状态、代次、租约和事件序号，避免旧实例覆盖接管实例或用户取消。
func (e *Engine) fenced(ctx context.Context, t *task, fn func(*sql.Tx) error) error {
	tx, err := e.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var seq int64
	err = tx.QueryRowContext(ctx, `SELECT seq FROM fs_tasks WHERE id=? AND status='RUNNING' AND epoch=? AND lease_until>UTC_TIMESTAMP(6) FOR UPDATE`, t.id, t.epoch).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) || err == nil && seq != t.seq {
		return errLease
	}
	if err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	e.signal(t.id)
	return nil
}

// renew 仅续签仍处于本代有效期内的租约。
func (e *Engine) renew(ctx context.Context, id, epoch int64) error {
	result, err := e.DB.ExecContext(ctx, `UPDATE fs_tasks SET lease_until=TIMESTAMPADD(SECOND,12,UTC_TIMESTAMP(6))
 WHERE id=? AND epoch=? AND status='RUNNING' AND lease_until>UTC_TIMESTAMP(6)`, id, epoch)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errLease
	}
	return nil
}
