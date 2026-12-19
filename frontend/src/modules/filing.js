export const statusText = { MATCH: '一致', MISMATCH: '有差异', UNVERIFIED: '待核实' }
export const bridgeQuestion =
  '拆解归母净利润的变动，分别计算收入与净利率的贡献。改变替换顺序，结果有何差异？'
export const comparisonQuestion =
  '对照年报复核营业收入、归母净利润与经营现金流，利润和经营现金流是否同向变化？'

// 链接只承载公开年报坐标。显式参数无效时要让用户确认，不能悄悄换成另一家公司。
export function resolveFilingLink(items, query = {}) {
  const { ticker, year, asOfDate } = query
  if ([ticker, year, asOfDate].every((value) => value === undefined))
    return { item: items[0], date: items[0].published }
  if ([ticker, year, asOfDate].some((value) => typeof value !== 'string')) return null
  const item = items.find((n) => n.ticker === ticker && String(n.year) === year)
  if (!item || !/^[1-9]\d{3}-\d\d-\d\d$/.test(asOfDate)) return null
  const parsed = new Date(asOfDate + 'T00:00:00Z')
  if (!Number.isFinite(parsed.getTime()) || parsed.toISOString().slice(0, 10) !== asOfDate) return null
  return { item, date: asOfDate }
}
export function filingCoordinates(item, date) {
  return { ticker: item.ticker, year: String(item.year), asOfDate: date }
}

export function findFact(facts, id, quarter = 0) {
  return facts.find((f) => f.id === id && f.quarter === quarter)
}

export function labelFor(fact, check) {
  if (!fact) return '口径待确认'
  return [fact.quarter ? 'Q' + fact.quarter : '', fact.name, check?.dimension === 'CHANGE' ? '同比' : '']
    .filter(Boolean)
    .join(' ')
}

export function groupNumber(input) {
  if (input == null) return '—'
  const [integer, decimal] = String(input).split('.')
  const grouped = integer.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return decimal == null ? grouped : grouped + '.' + decimal
}

// 服务端已计算所有数值。练习文本有意替换口径、列或方向，不改变服务端事实。
export function sampleText(notice, facts, index = 0) {
  const current = (id) => findFact(facts, id)
  const revenue = current('revenue')
  const profit = current('profit')
  const cash = current('cash')
  const change = (metric, reverse = false) => {
    const down = metric.change.startsWith('-') !== reverse
    return (down ? '下降 ' : '增长 ') + metric.change.replace('-', '') + metric.changeUnit
  }
  const prefix = notice.company + ' ' + notice.year + ' 年'
  if (index === 1) {
    const q = findFact(facts, 'cash', 4)
    return `${prefix}第四季度经营现金流净额为 ${q.value.replace('-', '')} 亿元。
经营现金流净额 ${cash.previous} 亿元。
归母净利润 ${profit.value} 万元。
净利润 ${profit.value} 亿元。`
  }
  if (index === 2) {
    const margin = current('grossMargin')
    return `${prefix}营业收入 ${revenue.value} 亿元，同比${change(revenue)}。
毛利率 ${margin.value}%，同比${change(margin)}。
资产负债率 ${current('debtRatio').value}%，总资产 ${current('assets').value} 亿元。`
  }
  return `${prefix}营业收入为 ${current('totalRevenue').value} 亿元，同比${change(revenue)}。
归母净利润为 ${profit.value} 亿元，同比${change(profit, true)}。
经营现金流净额为 ${cash.value} 亿元。`
}

// 从后向前应用区间，避免前一处字符长度变化导致后续建议错位。
export function repair(text, checks) {
  let result = text
  let boundary = text.length
  for (const row of checks.filter((c) => c.status === 'MISMATCH').sort((a, b) => b.start - a.start)) {
    if (
      row.start < 0 ||
      row.end > boundary ||
      row.start >= row.end ||
      text.slice(row.start, row.end) !== row.actual ||
      !row.expected
    ) {
      throw new Error('原文已变化，请重新核验。')
    }
    result = result.slice(0, row.start) + row.expected + result.slice(row.end)
    boundary = row.start
  }
  return result
}

export function checklist(notice, cutoff, text, result, fileName = '') {
  const sourceInfo = fileName
    ? ['本次上传原件 · 不判断公开时间和文件真伪', '文件 ' + fileName.replace(/[\r\n]/g, ' ')]
    : [`研究截止日 ${cutoff} · 披露日 ${notice.published} · 合并报表`, '原件 ' + result.url]
  const rows = result.checks.map((row, i) => {
    const fact = findFact(result.facts, row.metric, row.quarter)
    const sources = (fact?.sources || []).map((s) =>
      `  - ${s.year} 年报第 ${s.page} 页 · ${s.name} ${s.raw} ${s.unit}${s.originalPrior != null ? '（上期调整后 ' + s.priorRaw + ' ' + s.unit + '，调整前 ' + s.originalPrior + ' ' + s.unit + '）' : s.priorRaw ? '（上期 ' + s.priorRaw + ' ' + s.unit + '）' : ''} ${fileName ? '' : s.url}`.trimEnd(),
    )
    return [
      `${i + 1}. ${labelFor(fact, row)} · ${statusText[row.status]}`,
      `  原文「${row.actual}」 复算「${row.expected ?? '无法判定'}」`,
      '  ' + row.reason,
      ...sources,
    ].join('\n')
  })
  return [
    `${notice.company}（${notice.ticker}）${notice.year} 年报数字核验清单`,
    ...sourceInfo,
    'SHA-256 ' + result.sha256,
    '\n核验原文',
    text,
    '\n逐项记录',
    rows.join('\n\n'),
    '\n仅核验所列数字，未覆盖叙述与因果。按原文小数位四舍五入。仅作研究辅助，不构成投资建议。',
  ].join('\n')
}

export function downloadChecklist(name, content) {
  const url = URL.createObjectURL(new Blob(['\uFEFF', content], { type: 'text/plain;charset=utf-8' }))
  const link = document.createElement('a')
  link.download = name + '.txt'
  link.href = url
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 2000)
}
