import { test, expect } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { readFile } from 'node:fs/promises'

const base = new URL('../../docs/recovery/index.html', import.meta.url).href
const scenarios = [
  ['写入证据时', '已完成', 18, 6, 1],
  ['写入报告时', '已完成', 20, 5, 0],
  ['工具预算耗尽', '证据不足', 7, 2, 1],
  ['连续三次中断', '失败', 10, 4, 3],
  ['两个实例接管', '已完成', 17, 6, 1],
]

test('本地实录可用键盘定位、切换五组中断并下载限定字段', async ({ page }) => {
  const network = [],
    errors = []
  page.on('request', (req) => {
    if (/^https?:/i.test(req.url())) network.push(req.url())
  })
  page.on('pageerror', (err) => errors.push(err.message))
  await page.goto(base)
  await expect(page.locator('#sequence')).toHaveText('#05')
  await page.locator('#lanes [aria-pressed="true"]').focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.locator('#selected')).toHaveText('从检查点恢复')
  await expect(page.locator('#event-text')).toContainText('已登记 2 次工具调用')
  await page.keyboard.press('End')
  await expect(page.locator('#sequence')).toHaveText('#18')
  await expect(page.locator('#next')).toBeDisabled()
  await page.keyboard.press('Home')
  await expect(page.locator('#previous')).toBeDisabled()
  for (const [name, status, events, calls, interrupted] of scenarios) {
    await page.getByRole('button', { name: new RegExp(name) }).click()
    await expect(page.locator('#outcome')).toHaveText(status)
    await expect(page.locator('#lanes button')).toHaveCount(events)
    await page.locator('summary').click()
    await expect(page.locator('#journal li')).toHaveCount(calls)
    await expect(page.locator('#journal .stopped')).toHaveCount(interrupted)
  }
  await expect(page.locator('#explain')).toContainText('两端各收到 13 条')
  const file = page.waitForEvent('download')
  await page.getByRole('link', { name: '下载记录' }).click()
  const raw = await readFile(await (await file).path(), 'utf8')
  expect(raw).not.toMatch(
    /password|ownerId|eventId|requestPayload|api_key|token|threadId|taskId|finalReport/i,
  )
  expect(JSON.parse(raw).cases.map((c) => c.reports)).toEqual([1, 1, 0, 0, 1])
  expect(network).toEqual([])
  expect(errors).toEqual([])
})

test('实际终止点的深链接和小屏操作', async ({ page }) => {
  await page.goto(base + '#exhausted/10')
  await expect(page.locator('#sequence')).toHaveText('#10')
  await expect(page.locator('#outcome')).toHaveText('失败')
  await page.getByRole('button', { name: '上一个事件' }).click()
  await expect(page.locator('#sequence')).toHaveText('#09')
  await page.getByRole('button', { name: '下一个事件' }).click()
  await expect(page.locator('#event-text')).toContainText('第三次执行已超时')
  for (const width of [320, 390, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    for (const [name, , events] of scenarios) {
      await page.getByRole('button', { name: new RegExp(name) }).click()
      await expect(page.locator('#lanes button')).toHaveCount(events)
      await page.locator('summary').click()
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth - innerWidth),
      ).toBeLessThanOrEqual(1)
    }
  }
  const audit = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect(audit.violations.map((v) => [v.id, v.nodes[0].target, v.nodes[0].failureSummary])).toEqual([])
})
