import { useState } from 'react'
import { ArrowUpRight, Plus, RefreshCw } from 'lucide-react'
import type { Task } from '../domain'
import { states, time, modes, isDone } from '../domain'
import { ErrorLine, Wait, useShell, useLoad } from '../ui'
import '../work.css'

export default function Tasks() {
  const { go } = useShell()
  const [revision, reload] = useState(0)
  const { value, error } = useLoad<Task[]>('/tasks', revision)
  return (
    <div className="page">
      <div className="page-title">
        <div>
          <h1>任务记录</h1>
          <p>最近 100 次研究，按创建时间倒序排列。时间均为北京时间。</p>
        </div>
        <div className="actions">
          <button className="button" onClick={() => reload(revision + 1)}>
            <RefreshCw />
            刷新
          </button>
          <button className="button primary" onClick={() => go({ view: 'research' })}>
            <Plus />
            新建研究
          </button>
        </div>
      </div>
      <ErrorLine text={error} />
      {!value && !error ? (
        <Wait />
      ) : !value?.length ? (
        <div className="sheet empty">还没有研究任务。点击新建研究，从公开年报开始。</div>
      ) : (
        <div className="sheet list-sheet">
          {value.map((t) => (
            <article key={t.taskId} className="list-item">
              <div className="item-main">
                <div className="eyeline">
                  <code>
                    #{t.taskId} · {t.request.ticker}
                  </code>
                  <span>{modes[t.request.search_mode]}</span>
                  <span>{time(t.createdAt)}</span>
                </div>
                <h2>{t.request.research_question}</h2>
                <p className="hint">
                  截至 {t.request.as_of_date} · {t.sequence} 个事件 · 恢复 {t.retryCount} 次
                </p>
                {!!t.stopReason && <p className="hint UNVERIFIED">{t.stopReason}</p>}
              </div>
              <div className="actions">
                <strong className="status">{states[t.status]}</strong>
                <button className="button compact" onClick={() => go({ view: 'research', task: t.taskId })}>
                  {isDone(t.status) ? '回放轨迹' : '接续进度'}
                </button>
                {t.reportId && (
                  <button className="link" onClick={() => go({ view: 'reports', report: t.reportId! })}>
                    报告
                    <ArrowUpRight />
                  </button>
                )}
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  )
}
