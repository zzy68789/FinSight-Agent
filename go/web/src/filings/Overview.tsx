import { useState } from 'react'
import { ArrowRight, ArrowUpRight, ChevronRight, FileCheck2, FileText } from 'lucide-react'
import { group } from '../domain'
import type { Bridge, Fact, Notice, Verification } from '../domain'
import { SourceLink } from '../ui'
import { byKey } from './logic'

// 坐标轴只负责布局，提示框和导出仍使用后端原始展示值。
export function scale(values: number[]) {
  const top = Math.max(...values, 0),
    bottom = Math.min(...values, 0)
  const span = top - bottom || 1
  const base = 10 ** Math.floor(Math.log10(span / 4))
  const step = ([1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].find((n) => n * base >= span / 4) || 10) * base
  const lo = Math.floor(bottom / step),
    hi = Math.max(lo + 1, Math.ceil(top / step))
  const y = (x: number) => (100 * (hi * step - x)) / (step * (hi - lo))
  return { ticks: Array.from({ length: hi - lo + 1 }, (_, i) => Number(((hi - i) * step).toFixed(4))), y }
}
function QuarterBars({ facts, year, open }: { facts: Fact[]; year: number; open: (f: Fact) => void }) {
  const [over, setOver] = useState(0)
  const hasPrior = facts.some((f) => f.previous != null)
  const { ticks, y } = scale(facts.flatMap((f) => [Number(f.previous), Number(f.value)]))
  const bar = (value: string | null, previous: boolean) =>
    value != null ? (
      <span
        className={previous ? 'bar prev' : 'bar current'}
        style={{
          top: Math.min(y(0), y(Number(value))) + '%',
          height: Math.abs(y(0) - y(Number(value))) + '%',
        }}
      />
    ) : null
  const current = facts.find((f) => f.quarter === over)
  return (
    <>
      <div className="chart-caption">
        <span>单季金额 · 亿元</span>
        <div className="legend">
          {hasPrior && <span className="year-prev">{year - 1}</span>}
          <span>{year}</span>
        </div>
      </div>
      <div className="quarter-chart">
        {ticks.map((t) => (
          <div key={t} className={'tick' + (t === 0 ? ' zero' : '')} style={{ top: y(t) + '%' }}>
            <span>{group(String(t))}</span>
          </div>
        ))}
        <div className="quarters">
          {facts.map((f) => (
            <button
              key={f.quarter}
              className="quarter"
              aria-label={`Q${f.quarter} 第 ${f.quarter} 季度${f.name} ${f.value} 亿元${f.previous ? '，上年 ' + f.previous + ' 亿元' : ''}，查看原表`}
              onPointerEnter={() => setOver(f.quarter)}
              onPointerLeave={() => setOver(0)}
              onFocus={() => setOver(f.quarter)}
              onBlur={() => setOver(0)}
              onClick={() => open(f)}
            >
              {bar(f.previous, true)}
              {bar(f.value, false)}
              <span className="q-label">Q{f.quarter}</span>
            </button>
          ))}
        </div>
        {current && (
          <div className={'chart-tip ' + (over <= 2 ? 'right' : 'left')}>
            <strong>第 {over} 季度</strong>
            <span>
              {year} 年　{group(current.value)} 亿
            </span>
            {current.previous != null && (
              <span>
                {year - 1} 年　{group(current.previous)} 亿
              </span>
            )}
          </div>
        )}
      </div>
    </>
  )
}

export function Overview({
  n,
  data: v,
  open,
  all,
}: {
  n: Notice
  data: Verification
  open: (f: Fact) => void
  all: () => void
}) {
  const [key, pick] = useState('revenue')
  const metric = byKey(v.facts, key)!
  const quarters = v.facts.filter((f) => f.id === key && f.quarter > 0)
  return (
    <aside className="sheet overview">
      <div className="row">
        <h2>年报速览</h2>
        <button className="link" onClick={all}>
          全部指标 <ArrowUpRight />
        </button>
      </div>
      <div className="summary-table">
        <div className="summary-tr summary-label">
          <span>核心指标</span>
          <span>本期（亿元）</span>
          <span>同比</span>
        </div>
        {['revenue', 'profit', 'cash'].map((id) => {
          const f = byKey(v.facts, id)!
          return (
            <button key={id} className="summary-tr" aria-pressed={key === id} onClick={() => pick(id)}>
              <span>{f.name}</span>
              <strong>{group(f.value)}</strong>
              <strong>{group(f.change, '%')}</strong>
            </button>
          )
        })}
      </div>
      <div className="chart-block">
        <div className="row">
          <h3>{metric.name}</h3>
          <button className="link" onClick={() => open(metric)}>
            原表与计算 <ChevronRight />
          </button>
        </div>
        {quarters.length ? (
          <QuarterBars facts={quarters} year={n.year} open={open} />
        ) : (
          <div className="source-summary">
            <p>本期原表金额</p>
            <strong>
              {group(metric.sources[0].raw)} {v.unit}
            </strong>
            <p>上年比较列</p>
            <strong>
              {group(metric.sources[0].priorRaw)} {v.unit}
            </strong>
            <p className="hint">年报第 {metric.sources[0].page} 页 · 上传件只核验摘要中的年度数字。</p>
          </div>
        )}
      </div>
      <div className="source-foot">
        {v.url ? <FileText /> : <FileCheck2 />}
        <div>
          <strong>
            {n.company} {n.year} 年年度报告
          </strong>
          <small>原表单位为{v.unit} · 合并报表</small>
        </div>
        {v.url && <SourceLink url={v.url}>原件</SourceLink>}
      </div>
    </aside>
  )
}
export function BridgeView({
  n,
  b,
  launch,
  revenue,
}: {
  n: Notice
  b: Bridge
  launch?: () => void
  revenue: Fact
}) {
  const [first, setFirst] = useState(true)
  const path = first ? b.incomeFirst : b.marginFirst
  const max = Math.max(Math.abs(+path.incomeEffect), Math.abs(+path.marginEffect), 0.01)
  return (
    <section id="bridge" className="sheet bridge">
      <div className="row bridge-top">
        <div>
          <h2>归母净利润变动拆解</h2>
          <p className="hint">
            {n.year - 1} 至 {n.year} 年 · 合并报表 · 金额单位为亿元
          </p>
        </div>
        <div className="segments" aria-label="替换顺序">
          <button aria-pressed={first} onClick={() => setFirst(true)}>
            先换收入
          </button>
          <button aria-pressed={!first} onClick={() => setFirst(false)}>
            先换利润率
          </button>
        </div>
      </div>
      <div className="bridge-detail">
        <div className="delta">
          <span>归母净利润变动额</span>
          <div>
            <strong>{group(b.difference)}</strong> 亿元
          </div>
          <p>
            {group(b.previous)} <ArrowRight /> {group(b.current)}
          </p>
          {launch && (
            <button className="link" onClick={launch}>
              生成拆解报告 <ArrowUpRight />
            </button>
          )}
        </div>
        <div className="effects" aria-live="polite">
          {[path.incomeEffect, path.marginEffect].map((v, i) => (
            <div key={i}>
              <span>{i ? '利润率项' : '收入项'}</span>
              <div className="track">
                <span className={+v < 0 ? 'neg' : 'pos'} style={{ width: (Math.abs(+v) / max) * 49 + '%' }} />
              </div>
              <strong>{group(v)}</strong>
            </div>
          ))}
          <div>
            <span />
            <div className="axis">
              <span>减少</span>
              <span>0</span>
              <span>增加</span>
            </div>
          </div>
        </div>
        <div className="bridge-explain">
          <h3>如果只替换{first ? '营业收入' : '归母净利率'}</h3>
          <p>
            用{first ? '本年' : '上年'}营业收入 {group(first ? revenue.value : revenue.previous)} 亿元，乘
            {first ? '上年' : '本年'}归母净利率 {first ? b.priorRate : b.currentRate}%，得到假设利润{' '}
            <strong>{group(path.intermediate)} 亿元</strong>。
          </p>
          <details>
            <summary>查看计算口径</summary>
            <p>
              归母净利率 = 归母净利润 ÷ 营业收入。假设利润减去上年利润，得到{first ? '收入' : '利润率'}
              项。本年利润减去假设利润，得到另一项。按原值计算，展示尾差为 {path.rounding} 亿元。
            </p>
          </details>
        </div>
      </div>
      <p className="hint bridge-note">
        两项同时变化时，交互项计入后替换的一项。切换顺序会重新分配部分差额，总变动不变。算术拆解不能证明经营原因。
      </p>
    </section>
  )
}
