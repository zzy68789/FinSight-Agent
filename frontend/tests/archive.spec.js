import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import AxeBuilder from '@axe-core/playwright'

const button = (node, name) => node.getByRole('button', { name, exact: true })
const link = (node, name) => node.getByRole('link', { name, exact: true })
async function inspect(page) {
  const checks = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect
    .soft(
      checks.violations.map((v) => [
        v.id,
        v.nodes.slice(0, 2).map((n) => n.target.join(' ') + ' ' + n.failureSummary),
      ]),
    )
    .toEqual([])
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(1)
}

// 用真正的同一会话生成两个版本，另起一个不同公司的会话，验证跨页选择和筛选隔离。
async function seed(page) {
  const api = page.request
  const username = 'lib_' + randomUUID().slice(0, 10)
  const password = randomUUID()
  const created = await api.post('/api/auth/register', {
    data: { username, password, email: username + '@example.invalid' },
  })
  expect((await created.json()).code).toBe(0)
  const auth = await api.post('/api/auth/login', { data: { username, password } })
  const headers = { Authorization: 'Bearer ' + (await auth.json()).data.token }
  const thread = randomUUID()
  for (const [ticker, question] of [
    ['000333', '复核年报的经营现金流与归母净利润。'],
    ['000333', '拆解归母净利润的变动，分别计算收入与净利率的贡献。改变替换顺序，结果有何差异？'],
    ['600519', '贵州茅台本年营业收入与上年同期有什么差别？'],
  ]) {
    const run = await api.post('/api/research-runs', {
      headers,
      data: {
        ticker,
        filing_year: 2025,
        as_of_date: '2026-04-17',
        search_mode: 'filing',
        thread_id: ticker === '000333' ? thread : randomUUID(),
        research_question: question,
      },
    })
    expect(await run.text()).toContain('run_completed')
  }
  await page.goto('/?tab=reports')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('用户名').fill(username)
  await dialog.getByLabel('密码').fill(password)
  await button(dialog, '登录').click()
  await expect(page.locator('.register-choice')).toHaveCount(3)
}
for (const width of [1440, 390]) {
  test('报告库与任务记录的版本、筛选、收藏、页码及返回路径，宽度 ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    const failures = []
    page.on('pageerror', (e) => failures.push(e.message))
    await seed(page)
    const reports = page.locator('.register-choice')
    await expect(reports.first()).toContainText('贵州茅台')
    const field = page.getByLabel('搜索报告', { exact: true })
    await field.fill('拆解归母')
    await field.press('Enter')
    await expect(reports).toHaveCount(1)
    await reports.first().click()
    await expect(reports.first()).toContainText('V2')
    await button(page, '收藏').click()
    await expect(button(page, '已收藏')).toBeVisible()
    await field.fill('')
    await expect(reports).toHaveCount(3)
    await page.getByLabel('仅看收藏').check()
    await expect(reports).toHaveCount(1)
    await button(page, '已收藏').click()
    await expect(page.getByText('没有匹配的报告。')).toBeVisible()
    await expect(page.locator('.register-paper')).toHaveCount(0)
    await button(page, '清除筛选').click()
    await expect(reports).toHaveCount(3)
    await reports.nth(1).click()
    await button(page, '当前会话').click()
    await expect(reports).toHaveCount(2)
    const file = page.waitForEvent('download')
    await button(page, 'PDF').click()
    expect((await file).suggestedFilename()).toMatch(/\.pdf$/i)
    await expect(page.getByText('PDF 文件已生成')).toBeVisible()
    await inspect(page)
    await link(page, 'E3').first().click()
    await expect(page.locator('#evidence-3')).toBeFocused()
    await expect(page.locator('#evidence-3')).toContainText('归母净利润')
    await expect(page.locator('#evidence-3')).toContainText('2026-03-31')
    await expect(page.locator('#evidence-3 a')).toHaveAttribute('href', /#page=9$/)
    await expect(page.locator('#evidence-3 a')).toContainText('第 9 页')
    await page.locator('#evidence-3 .inline-back').click()
    await expect(page.locator('.paper-column')).toBeInViewport()
    await inspect(page)
    await page.getByLabel('对比基线').selectOption({ index: 1 })
    await button(page, '版本对比').click()
    await expect(page.getByRole('table', { name: '报告版本逐行对比' })).toContainText('基线 V1')
    await expect(page.locator('.diff-row.added')).not.toHaveCount(0)
    await expect(page.locator('.diff-row.added pre:last-child').first()).toContainText('拆解')
    await button(page, '返回正文').first().click()
    await link(page, '返回报告库').click()
    await expect(page.locator('.register-choice[aria-pressed=true]')).toContainText('V2')
    await button(page.getByRole('navigation'), '任务记录').click()
    await expect(page.getByText(/已回放 16 个持久化事件/)).toBeVisible()
    await page.getByLabel('任务状态').selectOption('FAILED')
    await expect(page.getByText('没有匹配的任务。')).toBeVisible()
    await expect(page.locator('.run-flow')).toHaveCount(0)
    await button(page, '清除筛选').click()
    await expect(reports).toHaveCount(3)
    const query = page.getByLabel('搜索研究问题')
    await query.fill('拆解')
    await query.press('Enter')
    await expect(reports).toHaveCount(1)
    await expect(page.locator('.task-query')).toContainText('拆解归母')
    await expect(link(page, '查看报告')).toBeVisible()
    await page.getByText('原始步骤日志').click()
    await expect(page.locator('.record-logs details')).toHaveCount(16)
    await inspect(page)
    await link(page, '查看报告').click()
    await expect(page.getByRole('heading', { name: '美的集团', exact: true })).toBeVisible()
    await expect(page.locator('.version-ticket.active')).toContainText('V2')
    expect(failures).toEqual([])
  })
}
