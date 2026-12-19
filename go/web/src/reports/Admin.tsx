import { useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { get } from '../api'
import { states, time } from '../domain'
import type { Account, ReportSummary, Task } from '../domain'
import { Confirm, Dialog, ErrorLine, Wait, useLoad, useShell } from '../ui'
import '../work.css'

interface Audit {
  actor: number
  operation: string
  target: number
  detail: string
  createdAt: string
}
interface Action {
  title: string
  detail: string
  url: string
  data?: Record<string, string>
}
type Log = { sequence: number; type: string; turnNo: number; createdAt: string }
const metrics: Record<string, string> = {
  queued: '等待任务',
  running: '执行中',
  failed: '执行失败',
  reports: '有效报告',
  feedback: '问题反馈',
  goHeapBytes: 'Go 堆内存',
  dbOpen: '数据库连接',
  dbInUse: '使用中连接',
  goroutines: '协程数',
}

export default function Admin() {
  const { user, toast } = useShell()
  const [tab, pick] = useState(0)
  const [rev, refresh] = useState(0)
  const [action, set] = useState<Action>()
  const [log, open] = useState<number>()
  const users = useLoad<Account[]>(tab === 0 ? '/admin/users' : null, rev)
  const tasks = useLoad<Task[]>(tab === 1 ? '/admin/tasks' : null, rev)
  const reports = useLoad<ReportSummary[]>(tab === 2 ? '/admin/reports' : null, rev)
  const audit = useLoad<Audit[]>(tab === 3 ? '/admin/audit' : null, rev)
  const stats = useLoad<Record<string, number>>('/admin/system/health', rev)
  const logs = useLoad<Log[]>(log ? '/admin/tasks/' + log + '/logs' : null)
  const current = [users, tasks, reports, audit][tab]
  function edit(v: Account, role: boolean) {
    const name = role ? '调整角色' : v.status === 'ACTIVE' ? '停用账号' : '启用账号'
    const value = role
      ? v.role === 'USER'
        ? 'ADMIN'
        : 'USER'
      : v.status === 'ACTIVE'
        ? 'DISABLED'
        : 'ACTIVE'
    set({
      title: name,
      detail: `把 ${v.username} 的${role ? '角色' : '状态'}改为 ${value}。变更会使该账号的现有会话失效。`,
      url: `/admin/users/${v.userId}/${role ? 'role' : 'status'}`,
      data: role ? { role: value } : { status: value },
    })
  }
  return (
    <div className="page">
      <div className="page-title">
        <div>
          <h1>服务管理</h1>
          <p>检查账号权限、运行状态与管理操作。任务日志仅展示事件元数据。</p>
        </div>
        <button className="button" onClick={() => refresh((v) => v + 1)}>
          <RefreshCw />
          刷新
        </button>
      </div>
      <ErrorLine text={stats.error} />
      {stats.value && (
        <dl className="sheet system">
          {Object.entries(metrics).map(([k, label]) => (
            <div key={k}>
              <dt>{label}</dt>
              <dd>
                {k === 'goHeapBytes' ? (stats.value![k] / 1048576).toFixed(1) + ' MiB' : stats.value![k]}
              </dd>
            </div>
          ))}
        </dl>
      )}
      <div className="sheet list-sheet">
        <div className="list-filter">
          <div className="segments">
            {['账号', '任务', '报告', '审计'].map((label, i) => (
              <button key={i} aria-pressed={i === tab} onClick={() => pick(i)}>
                {label}
              </button>
            ))}
          </div>
        </div>
        {current.error ? (
          <ErrorLine text={current.error} />
        ) : !current.value ? (
          <Wait />
        ) : !current.value.length ? (
          <div className="empty">目前没有记录</div>
        ) : null}
        {users.value?.map((v) => (
          <article key={v.userId} className="list-item">
            <div className="item-main">
              <h2>
                #{v.userId} {v.username}
              </h2>
              <p className="hint">
                {v.role === 'ADMIN' ? '管理员' : '普通账号'} · {v.status === 'ACTIVE' ? '正常' : '已停用'} ·{' '}
                {time(v.createdAt)}
              </p>
            </div>
            {user?.userId === v.userId ? (
              <small>当前账号</small>
            ) : (
              <div className="actions">
                <button className="button compact" onClick={() => edit(v, true)}>
                  {v.role === 'ADMIN' ? '设为普通账号' : '设为管理员'}
                </button>
                <button className="link" onClick={() => edit(v, false)}>
                  {v.status === 'ACTIVE' ? '停用' : '启用'}
                </button>
              </div>
            )}
          </article>
        ))}
        {tasks.value?.map((v) => (
          <div key={v.taskId} className="list-item">
            <span>
              #{v.taskId} · {v.request.ticker} · {states[v.status]} · {time(v.createdAt)}
            </span>
            <button className="link" onClick={() => open(v.taskId)}>
              事件记录
            </button>
          </div>
        ))}
        {reports.value?.map((v) => (
          <div className="list-item" key={v.reportId}>
            <span>
              #{v.reportId} · {v.title} · {time(v.createdAt)}
            </span>
            <button
              className="link"
              onClick={() =>
                set({
                  title: '删除报告',
                  detail: '将此版本从报告库与资料索引中移除，保留任务回放。',
                  url: '/admin/reports/' + v.reportId,
                })
              }
            >
              删除
            </button>
          </div>
        ))}
        {audit.value?.map((v, i) => (
          <div className="list-item" key={i}>
            <span>
              #{v.actor} · {v.operation} · 目标 #{v.target} · {v.detail}
            </span>
            <small>{time(v.createdAt)}</small>
          </div>
        ))}
      </div>
      {action && (
        <Confirm
          title={action.title}
          detail={action.detail}
          close={() => set(undefined)}
          confirm={async () => {
            await get(
              action.url,
              action.data ? { method: 'PATCH', body: JSON.stringify(action.data) } : { method: 'DELETE' },
            )
            toast('管理变更已记录')
            refresh((v) => v + 1)
          }}
        />
      )}
      {log && (
        <Dialog title={'任务 #' + log + ' 的事件'} close={() => open(undefined)}>
          <ErrorLine text={logs.error} />
          {logs.value?.map((ev) => (
            <div key={ev.sequence} className="row">
              <code>
                {ev.sequence}. {ev.type}
              </code>
              <small>{time(ev.createdAt)}</small>
            </div>
          ))}
        </Dialog>
      )}
    </div>
  )
}
