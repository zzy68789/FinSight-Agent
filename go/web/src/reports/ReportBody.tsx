import { Fragment, useState } from 'react'
import type { ReactNode } from 'react'
import { ArrowUpRight, ChevronRight } from 'lucide-react'
import type { Evidence, Quote, Result } from '../domain'
import { group } from '../domain'
import { SourceLink } from '../ui'

// 只解释服务器模板的标题、表格、原件链接和证据编号。用户原文不进入 HTML。
export function ReportBody({ body, open }: { body: string; open: (id: number) => void }) {
  function line(s: string) {
    return s.split(/(\[E\d+\]|\[查看原件\]\(https:\/\/static\.cninfo\.com\.cn\/[^)]+\))/g).map((part, i) => {
      const ref = part.match(/^\[E(\d+)\]$/)
      if (ref)
        return (
          <button className="ref" key={i} aria-label={'证据 E' + ref[1]} onClick={() => open(Number(ref[1]))}>
            E{ref[1]}
          </button>
        )
      if (part.startsWith('[查看原件]('))
        return (
          <SourceLink key={i} url={part.slice(7, -1)}>
            查看原件
          </SourceLink>
        )
      return <Fragment key={i}>{part}</Fragment>
    })
  }
  const lines = body.split('\n')
  const output: ReactNode[] = []
  for (let i = 0; i < lines.length; i++) {
    const text = lines[i]
    if (!text.trim() || text.startsWith('# ')) continue
    if (text.startsWith('|')) {
      const table: string[][] = []
      const id = i
      for (; i < lines.length && lines[i].startsWith('|'); i++) {
        if (!lines[i].startsWith('|:'))
          table.push(
            lines[i]
              .slice(1, -1)
              .split('|')
              .map((c) => c.trim()),
          )
      }
      i--
      output.push(
        <div key={id} className="table-scroll" tabIndex={0} aria-label="财务数据表">
          <table>
            <thead>
              <tr>
                {table[0]?.map((cell, k) => (
                  <th key={k}>{cell}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {table.slice(1).map((row, j) => (
                <tr key={j}>
                  {row.map((cell, k) => (
                    <td key={k}>{line(cell)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      )
    } else if (text.startsWith('## ')) {
      output.push(<h2 key={i}>{text.slice(3)}</h2>)
    } else if (text.startsWith('> ')) {
      output.push(
        <p className="disclaimer" key={i}>
          {text.slice(2)}
        </p>,
      )
    } else {
      output.push(
        <p key={i} className={text.startsWith('- [E') ? 'src-p' : ''}>
          {line(text.replace(/^- /, ''))}
        </p>,
      )
    }
  }
  return <article className="report-body">{output}</article>
}
const typeName: Record<string, string> = {
  CNINFO_ANNUAL: '公开年报',
  TUSHARE: 'TuShare',
  WEB: '新闻线索',
  PRIVATE_REPORT: '个人报告',
  PRIVATE_PDF: '个人资料',
}
export function EvidenceDetail({ value: v }: { value: Evidence }) {
  return (
    <div className="stack">
      <div>
        <h3>{v.sourceName}</h3>
        <p className="hint">
          {typeName[v.sourceType]}
          {v.pageNumber > 0 ? ' · 第 ' + v.pageNumber + ' 页' : ''}
        </p>
      </div>
      <p className="callout">{v.excerpt}</p>
      <dl className="pairs">
        <dt>来源日期</dt>
        <dd>{v.asOf.slice(0, 10)}</dd>
        {!!v.rawValue && (
          <>
            <dt>原始数值</dt>
            <dd>{group(v.rawValue)}</dd>
            <dt>归一化数值</dt>
            <dd>{group(v.normalizedValue)}</dd>
          </>
        )}
        {!!v.score && (
          <>
            <dt>BM25 检索分</dt>
            <dd>{v.score}</dd>
          </>
        )}
        <dt>条目标识</dt>
        <dd>
          <code className="break">{v.metricName}</code>
        </dd>
      </dl>
      {v.url && (
        <SourceLink url={v.url}>
          {v.pageNumber ? '打开原件第 ' + v.pageNumber + ' 页' : '在新窗口查看来源'}
        </SourceLink>
      )}
    </div>
  )
}

export function EvidenceList({ items, open }: { items: Evidence[]; open: (id: number) => void }) {
  const [filter, set] = useState('')
  const entries = items
    .map((v, i) => ({ v, id: i + 1 }))
    .filter(({ v, id }) =>
      [v.metricName, v.sourceName, v.excerpt, 'E' + id]
        .join(' ')
        .toLowerCase()
        .includes(filter.trim().toLowerCase()),
    )
  return (
    <div>
      <input
        type="search"
        aria-label="查找证据"
        placeholder="输入指标、来源或证据编号"
        value={filter}
        onChange={(e) => set(e.target.value)}
      />
      {entries.map(({ v, id }) => (
        <button key={id} className="evidence-row" onClick={() => open(id)}>
          <strong>E{id}</strong>
          <div>
            <p>{v.excerpt}</p>
            <small>
              {v.sourceName} {v.pageNumber > 0 ? '· 第 ' + v.pageNumber + ' 页' : ''}
            </small>
          </div>
          <ChevronRight />
        </button>
      ))}
      {!entries.length && <p className="empty">这份报告中没有匹配的证据。</p>}
    </div>
  )
}
function Prices({ series, etf }: { series: Quote[]; etf: boolean }) {
  const [idx, choose] = useState(series.length - 1)
  const value = series[idx] || series.at(-1)!
  const low = Math.min(...series.map((v) => +v.low)),
    high = Math.max(...series.map((v) => +v.high))
  const y = (n: string) => 8 + (150 * (high - +n)) / (high - low || 1)
  const step = 600 / series.length
  return (
    <section className="prices">
      <div className="row">
        <h3>未复权行情 · 元</h3>
        <small>{series.length} 个交易日</small>
      </div>
      <svg role="img" aria-label="区间每日开盘、收盘、最高价和最低价" viewBox="0 0 600 170">
        {[8, 58, 108, 158].map((v) => (
          <path key={v} d={`M 0 ${v} H 600`} stroke="#d7e5dd" strokeDasharray="4 3" />
        ))}
        {series.map((p, i) => {
          const x = step * (i + 0.5),
            color = +p.close >= +p.open ? '#127660' : '#a85c39',
            width = Math.min(step * 0.7, 24)
          return (
            <g key={p.date} onPointerEnter={() => choose(i)} fill={color}>
              <rect
                x={step * i}
                y="0"
                width={step}
                height="170"
                fill={i === idx ? '#e3efe9' : 'transparent'}
              />
              <line x1={x} y1={y(p.high)} x2={x} y2={y(p.low)} stroke={color} />
              <rect
                x={x - width / 2}
                width={width}
                height={Math.max(1, Math.abs(y(p.open) - y(p.close)))}
                y={Math.min(y(p.open), y(p.close))}
              />
            </g>
          )
        })}
      </svg>
      <label>
        交易日 {value.date}
        <input
          type="range"
          max={series.length - 1}
          min={0}
          value={idx}
          onChange={(e) => choose(+e.target.value)}
        />
      </label>
      <p>
        开 {value.open}　高 {value.high}　低 {value.low}　收 {value.close}
        {etf && '　同日单位净值 ' + (value.nav || '暂无')}
      </p>
      <small>
        成交量 {value.volume || '—'} 手 · 成交额 {value.amount || '—'} 千元
      </small>
      {etf && value.navPublished && (
        <p>
          净值公告 {value.navPublished}　累计净值 {value.accumNav || '暂无'}
        </p>
      )}
      {etf && (value.netAsset || value.totalNetAsset) && (
        <p>
          资产净值 {value.netAsset || '暂无'}　合计资产净值 {value.totalNetAsset || '暂无'}{' '}
          <small>（接口原值，未换算）</small>
        </p>
      )}
    </section>
  )
}
export function Calculations({ state, open }: { state: Result; open: (id: number) => void }) {
  const risk = state.riskAssessment
  return (
    <div className="stack">
      {state.marketSeries?.length ? <Prices series={state.marketSeries} etf={state.etf} /> : null}
      {state.metrics.length > 0 && (
        <section>
          <h3>指标与计算依据</h3>
          {state.metrics.map((m) => (
            <details className="metric" key={m.metricName}>
              <summary>
                {m.metricName} <strong>{m.displayValue}</strong>
              </summary>
              <p>
                {m.formula} · {m.formulaVersion}
              </p>
              <p className="hint">{m.reason}</p>
              {state.evidence.map((v, i) =>
                m.evidenceRefs.includes(v.metricName) ? (
                  <button key={i} className="ref" onClick={() => open(i + 1)}>
                    E{i + 1}
                    <ArrowUpRight size={12} />
                  </button>
                ) : null,
              )}
            </details>
          ))}
        </section>
      )}
      <div>
        <h3>规则风险评分</h3>
        <p className="hint">
          {risk.warnings.length === risk.dimensions.length
            ? '所有维度缺少证据，暂不解读综合分。'
            : `综合 ${risk.finalScore} / 10 · ${risk.riskLevel}。缺失维度用 6 分占位，不能视为低风险。`}
        </p>
        {risk.dimensions.map((d) => (
          <div className="risk" key={d.name}>
            <div className="row">
              <strong>{d.name}</strong>
              <span>
                {d.score} / 10 · 权重 {d.weight}%
              </span>
            </div>
            <p className="hint">{d.reason}</p>
          </div>
        ))}
      </div>
    </div>
  )
}
