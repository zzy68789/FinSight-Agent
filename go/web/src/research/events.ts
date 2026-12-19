import { ApiError, request } from '../api.ts'
import type { EventData, RunEvent } from '../domain.ts'

interface WireEvent {
  step: string
  data: EventData & {
    taskId: number
    turnNo: number
    sequence: number
    timestamp: string
    schemaVersion: number
  }
}

// 跨数据块保留未收完的消息，支持 CRLF、SSE 心跳与断点回放。
export class EventReader {
  private pending = ''
  private readonly task: number
  sequence: number
  ended = false
  constructor(task: number, start = 0) {
    this.task = task
    this.sequence = start
  }
  feed(chunk: string) {
    this.pending += chunk
    if (this.pending.length > 4_000_000) throw Error('事件过大')
    const records = this.pending.split(/\r?\n\r?\n/)
    this.pending = records.pop() || ''
    const events: RunEvent[] = []
    for (const record of records) {
      const lines = record.split(/\r?\n/)
      const data = lines
        .filter((x) => x.startsWith('data:'))
        .map((x) => x.slice(5).trimStart())
        .join('\n')
      if (!data) continue
      if (data === '[DONE]') {
        this.ended = true
        break
      }
      const id = Number(lines.find((x) => x.startsWith('id:'))?.slice(3))
      const event: WireEvent = JSON.parse(data)
      const d = event.data
      if (
        !Number.isSafeInteger(id) ||
        id <= 0 ||
        id !== d.sequence ||
        d.taskId !== this.task ||
        d.schemaVersion !== 1
      )
        throw Error('任务事件不匹配')
      if (id <= this.sequence) continue
      if (id !== this.sequence + 1) throw Error('任务事件有缺口')
      events.push({
        taskId: this.task,
        sequence: id,
        turnNo: d.turnNo,
        type: event.step,
        createdAt: d.timestamp,
        payload: d,
      })
      this.sequence = id
    }
    return events
  }
}

function pause(ms: number, signal: AbortSignal) {
  return new Promise<void>((resolve) => {
    const done = () => {
      clearTimeout(t)
      signal.removeEventListener('abort', done)
      resolve()
    }
    const t = window.setTimeout(done, ms)
    signal.addEventListener('abort', done, { once: true })
  })
}

// 只有交付给界面的完整事件才推进游标。重连走 GET，不重复创建任务。
export async function subscribe(
  id: number,
  signal: AbortSignal,
  onBatch: (items: RunEvent[]) => void,
  onRetry: (attempt: number) => void,
) {
  let last = 0
  for (let attempt = 0; !signal.aborted; attempt++) {
    try {
      const res = await request(`/research-runs/${id}/events`, {
        headers: { 'Last-Event-ID': String(last), Accept: 'text/event-stream' },
        signal,
      })
      if (!res.body) throw Error('无法读取研究进度')
      const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
      const stream = new EventReader(id, last)
      try {
        while (!signal.aborted) {
          const chunk = await reader.read()
          if (chunk.done) break
          const items = stream.feed(chunk.value)
          if (items.length) {
            onBatch(items)
            last = stream.sequence
          }
          if (stream.ended) return
        }
      } finally {
        await reader.cancel().catch(() => {})
      }
      if (signal.aborted) return
      throw Error('研究连接已断开')
    } catch (e) {
      if (signal.aborted) return
      if (e instanceof ApiError && [400, 401, 403, 404].includes(e.status)) throw e
      if (attempt >= 3) throw Error('连接已中断，任务仍可从任务记录继续查看')
      onRetry(attempt + 1)
      await pause(400 * 2 ** attempt, signal)
    }
  }
}

export const toolNames: Record<string, string> = {
  resolve_security: '识别证券',
  get_annual_filing: '读取年报',
  get_published_statements: '核对已披露报表',
  get_market_series: '读取行情与净值',
  search_private_documents: '检索个人资料',
  search_dated_news: '筛选已发布新闻',
  calculate_financial_metrics: '复算财务指标',
  decompose_profit_change: '拆解利润变动',
  build_bull_bear_cases: '核对正反条件',
  assess_financial_risk: '评估风险证据',
  check_evidence_coverage: '检查证据覆盖',
}
export const eventNames: Record<string, string> = {
  run_created: '创建任务',
  run_resumed: '恢复执行',
  plan_created: '制定计划',
  tool_started: '调用工具',
  tool_completed: '完成工具',
  replanned: '调整计划',
  synthesis_started: '开始撰写',
  synthesis_completed: '生成草稿',
  review_completed: '核对数字、引用与合规',
  run_completed: '归档报告',
  run_stopped: '停止执行',
}
export function reading(event: RunEvent) {
  const d = event.payload
  return (
    d.warning ||
    d.summary ||
    d.plan?.reason ||
    d.reason ||
    d.decision?.reason ||
    d.plan?.goal ||
    d.reviewStatus ||
    (event.type === 'run_completed' ? '已保存到报告库' : '')
  )
}
