import { groupNumber } from './filing.js'

export const verdicts = { SAME: '金额一致', ADJUSTED: '已核实调整', REVIEW: '需人工复核' }

export function signed(value) {
  if (value == null) return '—'
  return (/^[0-9.]+$/.test(value) && /[1-9]/.test(value) ? '+' : '') + groupNumber(value)
}

export function rate(value) {
  return value == null ? '不适用' : value + '%'
}

// 文件顺序由服务端根据报告年度判定。浏览器按摘要匹配原件，不信任文件名或选择顺序。
export async function matchPdf(files, pair) {
  const matched = {}
  for (const file of files) {
    const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
    const key = Array.from(new Uint8Array(digest), (n) => n.toString(16).padStart(2, '0')).join('')
    matched[key] = file
  }
  const sorted = [pair.previous, pair.current].map((d) => matched[d.sha256])
  if (sorted.some((f) => !f) || sorted[0] === sorted[1])
    throw Error('文件摘要与服务端不一致，请重新选择两份原件')
  return sorted
}

export function comparisonText({ current, previous, rows }) {
  const uploaded = !current.url
  const source = (doc) =>
    [
      doc.company +
        ' ' +
        doc.year +
        ' 年报第 ' +
        doc.page +
        ' 页 · 单位为' +
        doc.unit +
        (doc.url ? ' · ' + doc.url : ''),
      'SHA-256 ' + doc.sha256,
    ].join('\n')
  return [
    previous.year + ' 年数据在相邻两份年报中的对照 · ' + current.company + '（' + current.ticker + '）',
    uploaded
      ? '本次上传的两份原件，未核实文件真伪和披露时间。'
      : '公开年报摘录，页码从 PDF 第一页开始计数。',
    source(previous),
    source(current),
    '',
    ...rows.flatMap((r) => [
      r.name + ' · ' + verdicts[r.state],
      '原披露 ' + r.original + ' ' + previous.unit,
      ...(r.beforeAdjustment == null ? [] : ['新年报调整前 ' + r.beforeAdjustment + ' ' + current.unit]),
      '新年报上期比较数 ' +
        r.comparative +
        ' ' +
        current.unit +
        '，与原披露相差 ' +
        signed(r.deltaYuan) +
        ' 元',
      '新年报本期 ' + r.current + ' ' + current.unit + '，按同表比较数复算同比 ' + rate(r.reportedRate),
      r.impact == null
        ? '比较基数不适用或仍有差异，未计算口径影响。'
        : '按原披露额试算同比 ' +
          rate(r.unadjustedRate) +
          '，两种算法相差 ' +
          signed(r.impact) +
          ' 个百分点',
      '',
    ]),
    '差额按元计算。以本期数减去比较基数后再除以比较基数，两个同比均按原始精度计算后相减。',
    '一致只表示所列数值一致。表内调整不能说明经营变化的原因。仅作研究辅助，不构成投资建议。',
  ].join('\n')
}
