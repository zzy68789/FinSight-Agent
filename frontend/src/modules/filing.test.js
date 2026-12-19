import test from 'node:test'
import assert from 'node:assert/strict'
import { checklist, groupNumber, repair, filingCoordinates, resolveFilingLink } from './filing.js'

test('分享参数只保留公开坐标，拒绝不存在的证券、日期与重复参数', () => {
  const items = [{ ticker: '000333', year: 2025, published: '2026-03-31', text: '未公开原稿' }]
  const args = filingCoordinates(items[0], '2026-03-30')
  assert.deepEqual(args, { ticker: '000333', year: '2025', asOfDate: '2026-03-30' })
  assert.equal(resolveFilingLink(items, {}).date, '2026-03-31')
  assert.deepEqual(resolveFilingLink(items, args), { item: items[0], date: '2026-03-30' })
  for (const fields of [
    { ticker: '600519' },
    { ticker: ['000333'] },
    { asOfDate: '2026-02-29' },
    { year: undefined },
    { year: 2025 },
    { asOfDate: '2026-2-5' },
  ]) {
    assert.equal(resolveFilingLink(items, { ...args, ...fields }), null)
  }
})

test('按浏览器的 UTF-16 偏移逆序修订，保留人工核实项和换行', () => {
  const text = '🧾 营业收入 1 亿元。\n经营现金流净额 -30.10 万元。其他 5%。'
  const change = (actual, expected) => ({
    status: 'MISMATCH',
    start: text.indexOf(actual),
    end: text.indexOf(actual) + actual.length,
    actual,
    expected,
  })
  const checks = [
    change('1 亿元', '1688.38亿元'),
    change('-30.10 万元', '8万元'),
    { status: 'UNVERIFIED' },
  ]
  assert.equal(repair(text, checks), '🧾 营业收入 1688.38亿元。\n经营现金流净额 8万元。其他 5%。')
  assert.equal(checks[0].actual, '1 亿元')
  assert.throws(() => repair(text + '…', [...checks, checks[0]]), /原文已变化/)
  assert.throws(() => repair(' ' + text, checks), /原文已变化/)
  assert.throws(() => repair(text, [{ ...checks[0], expected: null }]), /原文已变化/)
})

test('大额数字从字符串分组，不经浮点数丢失末位', () => {
  assert.equal(groupNumber('-12345678901234567890.09'), '-12,345,678,901,234,567,890.09')
  assert.equal(groupNumber('0.00'), '0.00')
  assert.equal(groupNumber(null), '—')
})

test('上传件清单保留原件摘要和页码，不冒充公告披露信息', () => {
  const result = {
    company: '案例公司',
    year: 2025,
    ticker: '600001',
    sha256: 'xyz',
    facts: [
      {
        id: 'cash',
        quarter: 0,
        name: '经营现金流净额',
        sources: [
          { name: '原表', year: 2025, page: 6, raw: '-2', priorRaw: '0', unit: '千元', url: '#page=6' },
        ],
      },
    ],
    checks: [
      {
        metric: 'cash',
        quarter: 0,
        actual: '1元',
        expected: '-2000元',
        status: 'MISMATCH',
        reason: '金额不符',
      },
    ],
  }
  const text = checklist(result, null, '经营现金流净额1元。', result, 'my\nfile.pdf')
  assert.match(text, /文件 my file\.pdf/)
  assert.match(text, /SHA-256 xyz/)
  assert.match(text, /2025 年报第 6 页 · 原表 -2 千元（上期 0 千元）/)
  assert.doesNotMatch(text, /披露日|undefined|#page=|null/)
})
