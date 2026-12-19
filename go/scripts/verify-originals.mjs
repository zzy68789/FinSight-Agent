// 走真实 HTTP 上传。校验固定的 16 份公开年报，所有文件通过摘要核对才允许发往本机临时实例。
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { randomUUID, createHash } from 'node:crypto'
import assert from 'node:assert/strict'

const port = Number(process.env.FINSIGHT_LOCAL_PORT)
if (process.env.FINSIGHT_DISPOSABLE !== '1' || !Number.isInteger(port) || port < 1024 || port > 65535)
  throw Error('请指定独立临时实例的本机端口')
const base = 'http://127.0.0.1:' + port + '/api'
const { FILINGS_DIR: dir, FILINGS_EXTRA: extra = dir } = process.env
if (!dir) throw Error('请提供 FILINGS_DIR')
async function fixture(path) {
  return JSON.parse(await readFile(new URL(path, import.meta.url), 'utf8'))
}
const primary = await fixture('../internal/filing/data/annual.json')
const outside = await fixture('../../backend/src/test/resources/filings/extra.json')
const metrics = ['revenue', 'profit', 'cash']
const sources = [
  ...primary.map((f) => ({
    ...f,
    dir,
    page: f.rows.revenue.page,
    values: metrics.map((k) => [f.rows[k].current, f.rows[k].prior]),
  })),
  {
    ticker: '600600',
    year: 2025,
    company: '青岛啤酒',
    page: 5,
    unit: '元',
    dir,
    sha256: '0d7e078c96df8cccaa6a4d835532e39d6ffb7ce7ccc0c8e5be72e62b25bb1a72',
    values: [
      ['32473493664', '32137830111'],
      ['4588101137', '4344983858'],
      ['4592509302', '5154661132'],
    ],
  },
  ...outside.map((f) => ({ ...f, dir: extra })),
]

async function original(f) {
  const data = await readFile(join(f.dir, f.ticker + '-' + f.year + '.pdf'))
  assert.equal(createHash('sha256').update(data).digest('hex'), f.sha256, '原件摘要不符')
  return new Blob([data], { type: 'application/pdf' })
}

async function post(path, body, status, headers) {
  const response = await fetch(base + path, {
    method: 'POST',
    body,
    headers,
    redirect: 'error',
    signal: AbortSignal.timeout(65000),
  })
  assert.equal(response.status, status, path + ' 预期 ' + status + ' 收到 ' + response.status)
  return (await response.json()).data
}

const username = 'original_' + randomUUID().slice(0, 12)
const creds = JSON.stringify({
  username,
  password: randomUUID(),
  email: username + '@example.invalid',
})
const json = { 'Content-Type': 'application/json' }
await post('/auth/register', creds, 200, json)
const { token } = await post('/auth/login', creds, 200, json)
assert.ok(token)
const headers = { Authorization: 'Bearer ' + token }
let checks = 0,
  accepted = 0,
  blocked = 0
for (const f of sources) {
  const body = new FormData()
  body.set('file', await original(f), 'annual.pdf')
  body.set('text', '营业收入 1 亿元。')
  const v = await post('/filings/document/verify', body, f.blocked ? 422 : 200, headers)
  if (f.blocked) {
    blocked++
    console.log(f.ticker, f.year, '已按预期拒判')
    continue
  }
  for (const key of ['ticker', 'company', 'year', 'unit', 'sha256'])
    assert.equal(v[key], f[key], f.ticker + ' ' + key)
  for (const [i, k] of metrics.entries()) {
    const item = v.facts.find((v) => v.id === k && !v.quarter).sources[0]
    assert.equal(item.page, f.rows?.[k]?.page ?? f.page, f.ticker + ' ' + k)
    assert.equal(item.unit, f.unit)
    const actual = [item.raw, item.priorRaw]
    if (item.originalPrior != null) actual.push(item.originalPrior)
    assert.deepEqual(actual, f.values[i], f.ticker + ' ' + k)
    checks += actual.length
  }
  accepted++
  console.log(f.ticker, f.year, '第 ' + f.page + ' 页，原值与比较列一致')
}
for (const pair of [
  [sources[0], sources[0]],
  [sources[0], sources.find((f) => f.ticker === '600600')],
]) {
  const body = new FormData()
  for (const f of pair) body.append('files', await original(f), 'annual.pdf')
  await post('/filings/document/compare', body, 422, headers)
}
assert.equal(accepted, 15)
assert.equal(blocked, 1)
console.log(JSON.stringify({ accepted, blocked, checks, rejectedPairs: 2 }))
