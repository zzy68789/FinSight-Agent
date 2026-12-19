import { test } from 'node:test'
import assert from 'node:assert/strict'
import { reportSections } from './reportMarkdown.js'

test('报告工作台、独立研究页与报告库使用相同的证据编号和附录分界', () => {
  const content =
    '<!-- FinSight generation-mode: sample -->\n# 研究\n\n毛利率 [E1][E12]\n\n## 引用与数据快照\n\n[E1]'
  for (const [mode, prefix] of [
    ['library', '/reports/72#evidence-'],
    ['archive', '#evidence-'],
    ['research', '#source-'],
  ]) {
    const [body, appendix] = reportSections(content, mode, 72)
    assert.ok(body.includes(`href="${prefix}12">E12</a>`))
    assert.ok(appendix.includes(`href="${prefix}1">E1</a>`))
    assert.doesNotMatch(body, /FinSight|数据快照/)
    assert.match(appendix, /引用与数据快照/)
  }
})

test('旧报告中的外链隔离、图片转文字、代码及原有链接不改写', () => {
  const [body] = reportSections(
    '![原图](https://example.org/img)\n\n`[E1]` [[E2]](https://example.org) [E3] <b>金额</b>',
    'library',
    'x"',
  )
  assert.match(body, /原图/)
  assert.doesNotMatch(body, /<img|<b>|\/reports\//)
  assert.match(body, /<code>\[E1\]<\/code>/)
  assert.match(body, /rel="noopener noreferrer">\[E2\]<\/a>/)
  assert.match(body, /href="#evidence-3"/)
})
