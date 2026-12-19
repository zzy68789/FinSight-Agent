import type { Check, Fact, Notice, Verification } from '../domain.ts'
import { statusNames } from '../domain.ts'

export function parseLink(catalog: Notice[], query: string, today: string) {
  const q = new URLSearchParams(query)
  const keys = ['ticker', 'year', 'asOfDate']
  if (keys.every((k) => !q.has(k))) return { entry: catalog[0], date: catalog[0].published }
  if (keys.some((k) => q.getAll(k).length !== 1)) return null
  const entry = catalog.find((n) => n.ticker === q.get('ticker') && String(n.year) === q.get('year'))
  const date = q.get('asOfDate') || ''
  const day = new Date(date + 'T00:00:00Z')
  if (
    !entry ||
    !/^[1-9]\d{3}-\d\d-\d\d$/.test(date) ||
    !Number.isFinite(day.getTime()) ||
    day.toISOString().slice(0, 10) !== date ||
    date > today
  )
    return null
  return { entry, date }
}
export const byKey = (facts: Fact[], id: string | null, quarter = 0) =>
  facts.find((x) => x.id === id && x.quarter === quarter)
export function titleOf(f?: Fact, c?: Check) {
  if (!f) return '口径待确认'
  return [f.quarter ? 'Q' + f.quarter : '', f.name, c?.dimension === 'CHANGE' ? '同比' : '']
    .filter(Boolean)
    .join(' ')
}

// 练习文本只使用后端事实，刻意混入总收入、单位和变动方向等常见差错。
export function sample(n: Notice, facts: Fact[], index = 0) {
  const at = (key: string) => byKey(facts, key)!
  const r = at('revenue'),
    p = at('profit'),
    c = at('cash')
  function direction(f: Fact, flip = false) {
    return (
      (f.change!.startsWith('-') !== flip ? '下降 ' : '增长 ') + f.change!.replace('-', '') + f.changeUnit
    )
  }
  const prefix = n.company + ' ' + n.year + ' 年'
  switch (index) {
    case 1:
      return `${prefix}第四季度经营现金流净额为 ${byKey(facts, 'cash', 4)!.value!.replace('-', '')} 亿元。\n经营现金流净额 ${c.previous} 亿元。\n归母净利润 ${p.value} 万元。\n净利润 ${p.value} 亿元。`
    case 2:
      return `${prefix}营业收入 ${r.value} 亿元，同比${direction(r)}。\n毛利率 ${at('grossMargin').value}%，同比${direction(at('grossMargin'))}。\n资产负债率 ${at('debtRatio').value}%，总资产 ${at('assets').value} 亿元。`
    default:
      return `${prefix}营业收入为 ${at('totalRevenue').value} 亿元，同比${direction(r)}。\n归母净利润为 ${p.value} 亿元，同比${direction(p, true)}。\n经营现金流净额为 ${c.value} 亿元。`
  }
}

// 只替换经过二次定位确认的区间，保留用户原有文字、空白与单位。
export function repair(text: string, checks: Check[]) {
  let next = text,
    end = text.length
  for (const c of checks.filter((c) => c.status === 'MISMATCH').sort((a, b) => b.start - a.start)) {
    if (
      c.start < 0 ||
      c.end > end ||
      c.start >= c.end ||
      text.slice(c.start, c.end) !== c.actual ||
      !c.expected
    )
      throw Error('原文已发生变化，请重新核验')
    next = next.slice(0, c.start) + c.expected + next.slice(c.end)
    end = c.start
  }
  return next
}
export function checklist(n: Notice, cutoff: string, v: Verification, text: string) {
  const lines = v.checks.map((c, i) => {
    const f = byKey(v.facts, c.metric, c.quarter)
    return [
      `${i + 1}. ${titleOf(f, c)} · ${statusNames[c.status]}`,
      `原文「${c.actual}」  复算「${c.expected || '待核实'}」`,
      c.reason,
      ...(f?.sources || []).map(
        (s) =>
          `  ${s.year} 年报第 ${s.page} 页 · ${s.name} ${s.raw} ${s.unit}${s.priorRaw ? '，比较列 ' + s.priorRaw : ''}${s.originalPrior ? '，调整前 ' + s.originalPrior : ''} ${v.url ? s.url : ''}`,
      ),
    ].join('\n')
  })
  return [
    n.company + '（' + n.ticker + '）' + n.year + ' 年报核验清单',
    v.url ? `截至 ${cutoff} · 披露日 ${n.published}\n${v.url}` : '临时上传的年报摘要',
    `SHA-256 ${v.sha256}`,
    '\n核验原文',
    text,
    '\n逐项记录',
    lines.join('\n\n'),
    '\n仅核验所列数字，不覆盖叙述和因果。仅作研究辅助，不构成投资建议。',
  ].join('\n')
}
