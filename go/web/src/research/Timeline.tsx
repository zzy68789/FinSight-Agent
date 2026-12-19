import { CheckCircle2, CircleAlert, Clock } from 'lucide-react'
import type { RunEvent } from '../domain'
import { eventNames, reading, toolNames } from './events'
const goals: Record<string, string> = {
  COMPARISON: '财务对照',
  BRIDGE: '利润拆解',
  READING: '个人资料',
  NEWS: '新闻检索',
  MARKET: '行情观察',
  FACT: '年报问答',
  NO_ANSWER: '超出研究范围',
}
const elapsed = (n: number) => (n > 0 ? n + ' ms' : '不足 1 ms')

export function Timeline({ events }: { events: RunEvent[] }) {
  const selected = events.filter(
    (e, i) => (e.type !== 'synthesis_started' && e.type !== 'tool_started') || i === events.length - 1,
  )
  const decision = events.find((e) => e.payload.decision)?.payload.decision
  return (
    <div className="timeline">
      {decision && (
        <details className="planner">
          <summary>
            {decision.mode === 'MODEL' ? '模型选择' : decision.mode === 'RULE' ? '本地规划' : '规则校验'} ·{' '}
            {goals[decision.selected] || decision.selected}
          </summary>
          <p className="hint">{decision.reason}</p>
          {decision.model && (
            <p className="hint">
              {decision.model} · {decision.inputTokens + decision.outputTokens} tokens ·{' '}
              {elapsed(decision.elapsedMs)}
            </p>
          )}
        </details>
      )}
      <ol>
        {selected.map((event) => {
          const data = event.payload
          const title = data.toolName
            ? toolNames[data.toolName] || data.toolName
            : eventNames[event.type] || event.type
          const desc = reading(event)
          const Icon =
            data.warning || data.reason || data.reviewStatus === 'FAIL'
              ? CircleAlert
              : event.type === 'tool_started'
                ? Clock
                : CheckCircle2
          return (
            <li key={event.sequence}>
              <Icon className={Icon === CircleAlert ? 'UNVERIFIED' : 'MATCH'} />
              <div>
                <div className="row">
                  <strong>{title}</strong>
                  {data.durationMs != null && <small>{elapsed(data.durationMs)}</small>}
                </div>
                {desc && <p className="hint">{desc}</p>}
                {data.result?.evidence?.length ? (
                  <details>
                    <summary>{data.result.evidence.length} 条证据</summary>
                    {data.result.evidence.map((x, i) => (
                      <p key={i} className="hint">
                        {x.excerpt}
                      </p>
                    ))}
                  </details>
                ) : null}
                {data.result?.metrics?.length ? (
                  <details>
                    <summary>{data.result.metrics.length} 项指标</summary>
                    {data.result.metrics.map((x) => (
                      <div key={x.metricName} className="row hint">
                        <span>{x.metricName}</span>
                        <strong>{x.displayValue}</strong>
                      </div>
                    ))}
                  </details>
                ) : null}
              </div>
            </li>
          )
        })}
      </ol>
      {!!events.length && (
        <details className="event-list">
          <summary>完整事件序列（{events.length}）</summary>
          {events.map((e) => (
            <div className="row" key={e.sequence}>
              <code>
                #{e.sequence} {e.type}
              </code>
              <small>{new Date(e.createdAt).toLocaleTimeString('zh-CN')}</small>
            </div>
          ))}
        </details>
      )}
    </div>
  )
}
