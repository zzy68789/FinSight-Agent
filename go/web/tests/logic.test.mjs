import assert from 'node:assert/strict'
import test from 'node:test'
import { EventReader } from '../src/research/events.ts'
import { parseLink, repair } from '../src/filings/logic.ts'
import { difference } from '../src/reports/compare.ts'
import { group } from '../src/domain.ts'

const frame = (sequence, taskId = 7, schemaVersion = 1) =>
  'id: ' +
  sequence +
  '\r\ndata: ' +
  JSON.stringify({
    step: 'tool_completed',
    data: { sequence, taskId, schemaVersion, turnNo: 2, summary: '核对收入' },
  }) +
  '\r\n\r\n'
test('断点重放包含重复包、心跳，逐字符拆包仍然只交付一次', () => {
  const stream = new EventReader(7, 1)
  const output = [
    ...(': alive\n\n' + frame(1) + frame(2) + frame(2) + frame(3) + 'data: [DONE]\n\n'),
  ].flatMap((c) => stream.feed(c))
  assert.deepEqual(
    output.map((e) => e.sequence),
    [2, 3],
  )
  assert.equal(output[0].payload.summary, '核对收入')
  assert.equal(stream.ended, true)
})
test('无法确认归属、序号或版本的消息不能合并', () => {
  for (const msg of [frame(2), frame(1, 42), frame(1, 7, 2), frame(1).replace('id: 1', 'id: 2')]) {
    const stream = new EventReader(7)
    assert.throws(() => stream.feed(msg), /不匹配|缺口/)
    assert.equal(stream.sequence, 0)
  }
})
test('分享链接拒绝日期溢出、重复参数、缺字段与未知股票', () => {
  const entry = { ticker: '000333', year: 2024, published: '2025-04-03' }
  const read = (query) => parseLink([entry], query, '2026-01-01')
  const link = '?ticker=000333&year=2024&asOfDate='
  assert.deepEqual(read(link + '2025-02-28'), { entry, date: '2025-02-28' })
  for (const bad of [
    link + '2025-02-29',
    link + '2025-04-03&ticker=000333',
    link + '2026-01-02',
    '?ticker=000333',
    link.replace('000333', '000001') + '2025-01-01',
  ]) {
    assert.equal(read(bad), null)
  }
})
test('按 UTF-16 逆序替换，保持原句、换行、空格及待核实项', () => {
  const text = '📊 营业收入 1 亿元。\n净利润 2 亿元，同比增长 5%。'
  const check = (actual, expected, status = 'MISMATCH') => ({
    start: text.indexOf(actual),
    end: text.indexOf(actual) + actual.length,
    actual,
    expected,
    status,
  })
  const first = check('1', '234.00')
  const second = check('增长 5%', '下降 4%')
  assert.equal(
    repair(text, [first, check('2', '500', 'UNVERIFIED'), second]),
    '📊 营业收入 234.00 亿元。\n净利润 2 亿元，同比下降 4%。',
  )
  assert.throws(() => repair(text, [first, first]), /重新核验/)
  assert.throws(() => repair(text + ' ', [{ ...first, actual: 'x' }]), /重新核验/)
})
test('对照版本只标记发生变化的行', () => {
  assert.deepEqual(difference('第一行\r\n旧行\n\n最后', '新增\n第一行\n新行\n最后'), [
    { kind: 'add', text: '新增' },
    { kind: 'same', text: '第一行' },
    { kind: 'remove', text: '旧行' },
    { kind: 'add', text: '新行' },
    { kind: 'same', text: '最后' },
  ])
})
test('金额按字符串分组保留大整数与末位零', () => {
  assert.equal(group('-123456789012345678.00', '元'), '-123,456,789,012,345,678.00元')
  assert.equal(group(null, '元'), '—')
})
