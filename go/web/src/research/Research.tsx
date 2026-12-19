import { useEffect, useRef, useState } from 'react'
import { ArrowRight, FileText, History, Play, RefreshCw, Square } from 'lucide-react'
import { get, message, post } from '../api'
import type { Mode, RunEvent, Study, Task } from '../domain'
import { compareQuestion, bridgeQuestion, isDone, modes, states } from '../domain'
import { ErrorLine, Loading, Wait, useAction, useShell } from '../ui'
import { subscribe } from './events'
import { Timeline } from './Timeline'
import '../work.css'

export default function Research({ preset, taskId }: { preset?: Study; taskId?: number }) {
  const { notices, options, go } = useShell()
  const first = notices[0]
  const [req, update] = useState<Study>(
    preset || {
      ticker: first.ticker,
      filing_year: first.year,
      as_of_date: first.published,
      search_mode: 'filing',
      research_depth: 'standard',
      time_horizon: '1Y',
      research_question: compareQuestion,
    },
  )
  const [active, setActive] = useState<number | undefined>(taskId)
  const [events, setEvents] = useState<RunEvent[]>([])
  const [original, record] = useState<Study>()
  const [removed, setRemoved] = useState(false)
  const report = removed ? undefined : events.at(-1)?.payload.reportId
  const elapsed =
    events.length > 1 ? Date.parse(events.at(-1)!.createdAt) - Date.parse(events[0].createdAt) : 0
  const [connection, setConnection] = useState('')
  const [status, setStatus] = useState(taskId ? 'RUNNING' : '')
  const [fault, setFault] = useState('')
  const [reconnect, retry] = useState(0)
  const key = useRef({ request: '', value: '' })
  const { busy, error, run } = useAction()
  const locked = busy || Boolean(status && !isDone(status))
  const forFiling = req.search_mode === 'filing'
  const hasETF = /^(5|1[568])/.test(req.ticker)
  const coverage = notices.find(
    (n) => n.ticker === req.ticker.replace(/\..*$/, '') && (!req.filing_year || n.year === req.filing_year),
  )
  const atDate = coverage && coverage.published <= req.as_of_date
  useEffect(() => {
    if (!active) return
    const ctrl = new AbortController()
    const { signal } = ctrl
    setFault('')
    setConnection('')
    setEvents([])
    async function receive(id: number) {
      const task = await get<Task>('/tasks/' + id, { signal })
      if (signal.aborted) return
      setRemoved(task.status === 'COMPLETED' && !task.reportId)
      record(task.request)
      update(task.request)
      setStatus(task.status)
      await subscribe(
        id,
        signal,
        (batch) => {
          if (signal.aborted) return
          setConnection('')
          setEvents((prev) => prev.concat(batch))
          const last = batch.at(-1)
          if (last?.payload.status) setStatus(last.payload.status)
        },
        (n) => setConnection(`网络中断，正在续传（${n}/3）`),
      )
    }
    receive(active).catch((e) => {
      if (!signal.aborted) {
        setFault(message(e))
        setConnection('')
        setStatus('')
      }
    })
    return () => ctrl.abort()
  }, [active, reconnect])
  function patch(changes: Partial<Study>) {
    update((prev) => ({ ...prev, ...changes }))
  }
  function mode(value: Mode) {
    patch({
      search_mode: value,
      filing_year: value === 'filing' ? first.year : 0,
      as_of_date: value === 'filing' ? first.published : options.today,
    })
  }
  function submit(newVersion = false) {
    run(async () => {
      const body = { ...req, thread_id: newVersion ? req.thread_id : undefined }
      const serial = JSON.stringify(body)
      if (key.current.request !== serial) key.current = { request: serial, value: crypto.randomUUID() }
      const created = await post<{ taskId: number }>('/research-runs?async=true', body, {
        headers: { 'Idempotency-Key': key.current.value },
      })
      key.current.request = ''
      record(undefined)
      setActive(created.taskId)
      setStatus('QUEUED')
      setEvents([])
      history.replaceState(null, '', '/?view=research&task=' + created.taskId)
    })
  }
  async function cancel() {
    await post('/research-runs/' + active + '/cancel')
  }
  return (
    <div className="page">
      <div className="page-title">
        <div>
          <h1>研究工作台</h1>
          <p>限定研究时点和取数范围。通过数字、引用和合规检查后，报告会自动归档。</p>
        </div>
        <button className="button" onClick={() => go({ view: 'tasks' })}>
          <History />
          任务记录
        </button>
      </div>
      <div className="work-grid">
        <section className="sheet padded stack">
          <h2>研究问题</h2>
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault()
              submit()
            }}
          >
            <fieldset className="stack" disabled={locked}>
              <div className="form-grid">
                <label>
                  证券代码
                  <input
                    required
                    value={req.ticker}
                    pattern="([0-9]{6})(\.[sS][hHzZ])?"
                    onChange={(e) => patch({ ticker: e.target.value.trim().toUpperCase() })}
                    placeholder="如 600519 或 510300"
                  />
                </label>
                <label>
                  数据范围
                  <select value={req.search_mode} onChange={(e) => mode(e.target.value as Mode)}>
                    {Object.entries(modes).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
              {forFiling && (
                <div className="quick-links">
                  {notices.map((n) => (
                    <button
                      key={n.ticker + n.year}
                      type="button"
                      aria-pressed={req.ticker === n.ticker && req.filing_year === n.year}
                      onClick={() =>
                        patch({ ticker: n.ticker, filing_year: n.year, as_of_date: n.published })
                      }
                    >
                      {n.company} {n.year}
                    </button>
                  ))}
                </div>
              )}
              <div className="form-grid">
                <label>
                  研究截止日
                  <input
                    type="date"
                    value={req.as_of_date}
                    max={options.today}
                    min="1990-01-01"
                    required
                    onChange={(e) => patch({ as_of_date: e.target.value })}
                  />
                </label>
                {forFiling ? (
                  <label>
                    报告年度
                    <select
                      value={req.filing_year}
                      onChange={(e) => patch({ filing_year: Number(e.target.value) })}
                    >
                      <option value={0}>截至该日最新一期</option>
                      {[...new Set(notices.map((n) => n.year))].map((year) => (
                        <option key={year} value={year}>
                          {year} 年
                        </option>
                      ))}
                    </select>
                  </label>
                ) : (
                  <label>
                    行情与新闻区间
                    <select
                      value={req.time_horizon}
                      onChange={(e) => patch({ time_horizon: e.target.value })}
                    >
                      {['1M', '3M', '6M', '1Y', '2Y', '3Y', '5Y'].map((v) => (
                        <option key={v} value={v}>
                          {v}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              </div>
              <label>
                研究内容
                <textarea
                  required
                  maxLength={500}
                  rows={4}
                  value={req.research_question}
                  onChange={(e) => patch({ research_question: e.target.value })}
                />
              </label>
              <div className="quick-links">
                {(forFiling
                  ? [
                      ['财务对照', compareQuestion],
                      ['利润拆解', bridgeQuestion],
                      ['正反条件', '从同一份年报列出盈利和经营现金流的正反条件，分别给出证据。'],
                    ]
                  : req.search_mode === 'document'
                    ? [['检索资料', '从我的资料中检索该公司营业收入与利润的原始依据']]
                    : [
                        [
                          '行情观察',
                          hasETF ? '对照区间行情与已披露的同日净值。' : '观察区间内的行情涨跌幅。',
                        ],
                        ['公告检索', '检索近期公告和新闻线索。'],
                      ]
                ).map(([label, value]) => (
                  <button type="button" key={label} onClick={() => patch({ research_question: value })}>
                    {label}
                  </button>
                ))}
              </div>
              <div>
                <label>
                  研究深度
                  <select
                    value={req.research_depth}
                    onChange={(e) =>
                      patch({ research_depth: e.target.value as Study['research_depth'], budget: undefined })
                    }
                  >
                    <option value="quick">快速 · 最多 6 轮 / 60 秒</option>
                    <option value="standard">标准 · 最多 8 轮 / 180 秒</option>
                    <option value="deep">深入 · 最多 12 轮 / 240 秒</option>
                  </select>
                </label>
              </div>
            </fieldset>
            <div className="hint callout">
              {forFiling
                ? hasETF
                  ? 'ETF 请使用公开数据或混合检索。'
                  : !coverage
                    ? '这家公司或年度未收录，任务会在证据检查时停止。'
                    : !atDate && req.filing_year
                      ? '截止日早于披露日，任务会停止并记录原因。'
                      : '只用正式披露的年报摘录，支持指标对照、利润拆解和正反条件复核。'
                : req.search_mode === 'document'
                  ? '仅检索当前账号在截止日前入库的资料，不访问外部服务。正文需包含证券代码或已识别的公司名。'
                  : `公开年报可直接使用。行情与财务接口${options.market ? '已配置' : '未开启'}，新闻检索${options.news ? '已配置' : '未开启'}。行情最多展示区间内最近 60 个交易日。`}
              {options.model && req.search_mode !== 'document' ? ' 模型仅接收研究问题，辅助选择工具。' : ''}
            </div>
            <ErrorLine text={error} />
            <div className="actions">
              <button
                type="submit"
                className="button primary"
                disabled={locked || !req.research_question.trim() || (forFiling && hasETF)}
              >
                {locked ? <Loading /> : <Play />}
                {locked ? '正在研究' : '开始研究'}
              </button>
              {req.thread_id && (
                <button
                  type="button"
                  disabled={locked || !req.research_question.trim() || (forFiling && hasETF)}
                  className="button"
                  onClick={() => submit(true)}
                >
                  生成同会话新版本
                </button>
              )}
              {active && locked && !isDone(status) && (
                <button type="button" className="link" disabled={busy} onClick={() => run(cancel)}>
                  <Square />
                  取消执行
                </button>
              )}
            </div>
          </form>
        </section>
        <section className="sheet padded">
          <div className="row">
            <h2>执行轨迹 {active && <small>#{active}</small>}</h2>
            <strong className="status" role="status">
              {states[status] || ''}
            </strong>
          </div>
          {active && original && (
            <div className="task-summary">
              <p className="hint">
                {original.ticker} · 截至 {original.as_of_date}
                {elapsed > 0 && isDone(status)
                  ? ' · 用时 ' + (elapsed < 1000 ? elapsed + ' ms' : (elapsed / 1000).toFixed(1) + ' 秒')
                  : ''}
              </p>
              {req !== original && (
                <p className="hint">
                  当前显示上次任务「{original.research_question}」的轨迹，表单更改尚未提交。
                </p>
              )}
              {removed && <p className="hint">报告已移出报告库。仍可查看原执行轨迹或生成新版本。</p>}
              {!!report && (
                <button className="button primary" onClick={() => go({ view: 'reports', report })}>
                  <FileText />
                  打开已归档报告
                </button>
              )}
            </div>
          )}
          {connection && <p className="hint">{connection}</p>}
          {fault && (
            <>
              <ErrorLine text={fault} />
              <button className="link" onClick={() => retry((v) => v + 1)}>
                <RefreshCw />
                重新连接
              </button>
            </>
          )}
          {active ? (
            events.length ? (
              <Timeline events={events} />
            ) : (
              !fault && <Wait label="正在连接任务" />
            )
          ) : (
            <div className="guide">
              <h3>任务开始后在这里查看</h3>
              <p>
                服务先识别研究目标，按问题选择只读工具，再检查数据来源与披露时间。缺少关键数字时会明确停止。
              </p>
              <p>可以关闭页面，稍后在任务记录中继续查看。已完成的报告保留证据与指标快照。</p>
              <button className="link" onClick={() => go({ view: 'tasks' })}>
                查看历史任务 <ArrowRight />
              </button>
            </div>
          )}
        </section>
      </div>
    </div>
  )
}
