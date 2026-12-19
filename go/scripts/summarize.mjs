// 从 benchmark-linux.sh 的逐轮记录复算中位数。不同并发度、工作量和失败请求分开统计。
import { readFile } from 'node:fs/promises'
import assert from 'node:assert/strict'
if (!process.argv[2]) throw Error('请传入结果文件的路径')
const rows = (await readFile(process.argv[2], 'utf8'))
  .trim()
  .split('\n')
  .map((line) => JSON.parse(line))
const groups = { java: [], go: [] }
let s
for (const r of rows) {
  if (r.phase === 'begin') {
    assert.equal(r.round, groups[r.kind].length + 1)
    s = {}
    groups[r.kind].push(s)
  } else {
    const key = r.phase + (r.role ? '_' + r.role : '')
    assert.ok(!s[key], '重复样本 ' + key)
    s[key] = r
  }
}
const all = Object.values(groups).flat()
assert.ok(groups.java.length === groups.go.length && groups.java.length)
for (const sample of all) {
  assert.equal(sample.verify.success, 600)
  assert.equal(sample.verify.concurrency, 6)
  assert.equal(sample.report.success, 16)
  assert.equal(sample.report.concurrency, 1)
  assert.equal(sample.concurrent.total, 24)
  assert.equal(sample.concurrent.concurrency, 4)
  const { success, deadlock, other } = sample.concurrent
  assert.equal(success + deadlock + other, 24)
}
const med = (a) => {
  assert.ok(a.every(Number.isFinite))
  const values = a.toSorted((a, b) => a - b)
  return (values[Math.floor((values.length - 1) / 2)] + values[Math.floor(values.length / 2)]) / 2
}
console.log('| 指标 | Java | Go | Go 相对变化 |')
console.log('| --- | ---: | ---: | ---: |')
function row(title, take) {
  const j = med(groups.java.map(take)),
    g = med(groups.go.map(take))
  console.log(
    '| ' +
      title +
      ' | ' +
      j.toFixed(2) +
      ' | ' +
      g.toFixed(2) +
      ' | ' +
      (j ? (100 * (g / j - 1)).toFixed(1) + '%' : '—') +
      ' |',
  )
}
row('接口就绪时间（ms）', (s) => s.ready.ms)
for (const [phase, name] of [
  ['idle', '空闲'],
  ['loaded', '固定负载结束'],
]) {
  row(name + ' · 后端 RSS（MiB）', (s) => s[phase + '_app'].rss_kib / 1024)
  row(name + ' · 数据库 RSS（MiB）', (s) => s[phase + '_mysql'].rss_kib / 1024)
  row(
    name + ' · 两进程 RSS 之和（MiB）',
    (s) => (s[phase + '_app'].rss_kib + s[phase + '_mysql'].rss_kib) / 1024,
  )
}
for (const [role, name] of [
  ['app', '后端'],
  ['mysql', '数据库'],
]) {
  row(
    '固定负载 · ' + name + ' CPU 时间（秒）',
    (s) => (s['loaded_' + role].cpu_us - s['idle_' + role].cpu_us) / 1e6,
  )
}
row('核验 · P50（ms）', (s) => s.verify.p50_ms)
row('核验 · P95（ms）', (s) => s.verify.p95_ms)
row('报告 · P50（ms）', (s) => s.report.p50_ms)
row('报告 · P95（ms）', (s) => s.report.p95_ms)
if (all.some((s) => s.first_pdf)) {
  for (const s of all) {
    assert.equal(s.first_pdf.success, 1)
    assert.equal(s.repeat_pdf.success, 3)
  }
  row('第一次上传年报（ms）', (s) => s.first_pdf.p50_ms)
  row('后三次上传 · P50（ms）', (s) => s.repeat_pdf.p50_ms)
  row('上传结束时后端容器累计峰值（MiB）', (s) => s.pdf_app.peak_b / 1048576)
}
for (const [key, group] of Object.entries(groups)) {
  console.log('\n' + key + ' 每轮并发成功、死锁、其他失败')
  console.log(
    group.map((s) => [s.concurrent.success, s.concurrent.deadlock, s.concurrent.other].join('/')).join('，'),
  )
}
