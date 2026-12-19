// 同一份客户端直接调用两个版本的 HTTP 接口。只允许回环地址，必须显式选择临时数据库环境。
import { randomUUID } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import assert from 'node:assert/strict'

const port = Number(process.env.FINSIGHT_LOCAL_PORT)
if (process.env.FINSIGHT_DISPOSABLE !== '1' || !Number.isInteger(port) || port < 1024 || port > 65535)
  throw Error('请使用独立的临时实例并指定本机端口')
const base = 'http://127.0.0.1:' + port + '/api'
async function send(path, body, token) {
  const headers = token ? { Authorization: 'Bearer ' + token } : {}
  const file = body instanceof FormData
  if (!file) headers['Content-Type'] = 'application/json'
  const res = await fetch(base + path, {
    method: 'POST',
    headers,
    body: file ? body : JSON.stringify(body),
    signal: AbortSignal.timeout(60000),
    redirect: 'error',
  })
  assert.equal(res.status, 200, path + ' 未返回 200，实际 ' + res.status)
  return res
}
const username = 'bench_' + randomUUID().slice(0, 12)
const credentials = {
  username,
  password: randomUUID(),
  email: username + '@example.invalid',
}
await send('/auth/register', credentials)
  .then((r) => r.json())
  .then((r) => assert.equal(r.code, 0))
const token = (await send('/auth/login', credentials).then((r) => r.json())).data.token
assert.ok(token)

const check = {
  ticker: '600519',
  year: 2025,
  asOfDate: '2026-04-17',
  text: '贵州茅台 2025 年营业收入为 1720.54 亿元，同比下降 1.21%。归母净利润 823.20 亿元，同比增长 4.53%。经营现金流净额为 615.22 亿元。',
}
async function verify() {
  const { data } = await send('/filings/verify', check).then((r) => r.json())
  assert.deepEqual(
    data.checks.map((c) => c.status),
    ['MISMATCH', 'MATCH', 'MATCH', 'MISMATCH', 'MATCH'],
  )
  assert.equal(data.facts.length, 23)
}
const cases = [
  ['600519', 2025, '2026-04-17'],
  ['000333', 2025, '2026-03-31'],
  ['600519', 2024, '2025-12-31'],
  ['000333', 2024, '2025-12-31'],
]
const completed = new Set()
async function report(i) {
  const [ticker, filing_year, as_of_date] = cases[i % 4]
  const question =
    Math.floor(i / 4) % 2 === 0
      ? '对照年报复核营业收入、归母净利润与经营现金流，利润和经营现金流是否同向变化？'
      : '拆解归母净利润的变动，分别计算收入与净利率的贡献。改变替换顺序，结果有何差异？'
  const body = {
    ticker,
    filing_year,
    as_of_date,
    search_mode: 'filing',
    thread_id: randomUUID(),
    research_question: question,
  }
  const res = await send('/research-runs', body, token)
  assert.ok(res.headers.get('content-type')?.startsWith('text/event-stream'))
  const eventsText = await res.text()
  const lines = eventsText
    .split(/\r?\n/)
    .filter((x) => x.startsWith('data:'))
    .map((x) => x.slice(5).trim())
  if (lines.pop() !== '[DONE]') {
    if (lines.length > 0 && eventsText.includes('Deadlock found')) throw Error('deadlock')
    throw Error('stream_incomplete')
  }
  const events = lines.map((json) => JSON.parse(json))
  events.forEach((e, j) => assert.equal(e.data.sequence, j + 1))
  const end = events.at(-1),
    review = events.findLast((e) => e.step === 'review_completed')
  assert.equal(review?.data.reviewStatus, 'PASS')
  assert.equal(end.step, 'run_completed')
  assert.ok(end.data.reportId && !completed.has(end.data.reportId))
  assert.match(end.data.finalReport, /仅作研究辅助，不构成投资建议/)
  if (question.startsWith('拆解')) assert.match(end.data.finalReport, /拆解|替换/)
  completed.add(end.data.reportId)
}

async function phase(name, total, concurrency, action) {
  const times = []
  const start = performance.now()
  let index = 0
  await Promise.all(
    Array.from({ length: concurrency }, async () => {
      while (index < total) {
        const i = index++,
          t = performance.now()
        await action(i)
        times.push(performance.now() - t)
      }
    }),
  )
  const elapsed = performance.now() - start
  times.sort((a, b) => a - b)
  const fix = (x) => Number(x.toFixed(2))
  const percentile = (q) => fix(times[Math.ceil(times.length * q) - 1])
  console.log(
    JSON.stringify({
      phase: name,
      success: times.length,
      concurrency,
      elapsed_ms: fix(elapsed),
      rps: fix((total * 1000) / elapsed),
      p50_ms: percentile(0.5),
      p95_ms: percentile(0.95),
    }),
  )
}
if (process.argv[2] === 'pdf') {
  const original = await readFile(process.argv[3])
  async function upload() {
    const data = new FormData()
    data.set('file', new Blob([original], { type: 'application/pdf' }), 'annual.pdf')
    data.set('text', '营业收入 324.73 亿元。归母净利润 1 亿元。第一季度营业收入 1 亿元。')
    const v = await send('/filings/document/verify', data, token).then((r) => r.json())
    assert.equal(v.data.company, '青岛啤酒')
    assert.deepEqual(
      v.data.checks.map((c) => c.status),
      ['MATCH', 'MISMATCH', 'UNVERIFIED'],
    )
  }
  await phase('first_pdf', 1, 1, upload)
  await phase('repeat_pdf', 3, 1, upload)
} else if (process.argv[2] === 'concurrent') {
  // 并发正确性单独计数，失败的请求不参与延迟计算，不打印服务端原始报错或测试令牌。
  const counts = { success: 0, deadlock: 0, other: 0 }
  for (let i = 0; i < 6; i++) {
    const group = await Promise.allSettled(Array.from({ length: 4 }, (_, j) => report(i * 4 + j)))
    for (const result of group) {
      if (result.status === 'fulfilled') counts.success++
      else if (result.reason?.message === 'deadlock') counts.deadlock++
      else counts.other++
    }
  }
  console.log(
    JSON.stringify({
      phase: 'concurrent',
      total: 24,
      concurrency: 4,
      ...counts,
    }),
  )
} else {
  for (let i = 0; i < 24; i++) await verify()
  await report(0)
  await report(4)
  await phase('verify', 600, 6, verify)
  await phase('report', 16, 1, report)
}
