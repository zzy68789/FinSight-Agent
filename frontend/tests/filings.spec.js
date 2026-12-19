import { test, expect } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { randomUUID } from 'node:crypto'
import { readFile } from 'node:fs/promises'

const button = (page, name) =>
  page.getByRole('button', { name, exact: typeof name === 'string' }).first()
const noOverflow = async (page) => {
  const measure = () => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  await expect.poll(measure, { timeout: 1500 }).toBeLessThanOrEqual(1)
}
const violations = async (page) => {
  const { violations: issues } = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  return issues.map((v) => [
    v.id,
    v.nodes.slice(0, 4).map((n) => n.target.join(' ') + ': ' + n.failureSummary),
  ])
}
test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(button(page, '修正 2 处并复核')).toBeVisible()
})

test('逐项回到原表，修正、撤销和清单导出保持一致', async ({ page }) => {
  const input = page.getByLabel('待核验文本')
  const before = await input.inputValue()
  await button(page, /^营业收入.*1720.*有差异/).click()
  const drawer = page.getByRole('dialog')
  await expect(drawer).toContainText('营业总收入')
  await expect(drawer).toContainText('168,838,102,514.79')
  await expect(drawer.getByRole('link')).toHaveAttribute('href', /1225114741.PDF#page=6/)
  await button(page, '定位原文').click()
  expect(await input.evaluate((e) => e.value.slice(e.selectionStart, e.selectionEnd))).toBe(
    '1720.54 亿元',
  )
  await button(page, '修正 2 处并复核').click()
  await expect(page.getByText('5 项一致')).toBeVisible()
  await expect(input).toHaveValue(/下降4.53%/)
  const received = page.waitForEvent('download')
  await button(page, '下载清单').click()
  const file = await received
  const content = await readFile(await file.path(), 'utf8')
  expect(content).toContain('1688.38亿元')
  expect(content).toContain('1225114741.PDF#page=6')
  expect(content).toContain('仅作研究辅助，不构成投资建议')
  await button(page, '撤销').click()
  await expect(input).toHaveValue(before)
  await input.fill('2025年营业收入1720.54亿元。\n归母净利润823.20。')
  await expect(button(page, '下载清单')).toHaveCount(0)
  await button(page, '核验数字').click()
  await expect(page.getByText('1 项待核实')).toBeVisible()
  await button(page, '修正 1 处并复核').click()
  await expect(page.getByText('1 项待核实')).toBeVisible()
  await expect(input).toHaveValue(/净利润823.20。/)
})
test('日期截断、负数季度、切换样本及全部指标', async ({ page }) => {
  await page.getByLabel('研究截止日').fill('2026-04-16')
  await expect(page.getByText('截止日尚未披露这份年报')).toBeVisible()
  await expect(page.getByLabel('待核验文本')).toHaveCount(0)
  await expect(button(page, '创建研究')).toBeDisabled()
  await button(page, '切换到披露日').click()
  await expect(button(page, '核验数字')).toBeEnabled()
  await page.getByLabel('选择公司').selectOption('000333')
  await expect(button(page, /营业收入 4,564.52/)).toBeVisible()
  await button(page, /经营现金流净额 533.46 -11/).click()
  await button(page, /第 4 季度 经营现金流净额/).click()
  await expect(page.getByRole('dialog')).toContainText('-3,720,155 千元')
  await expect(page.getByRole('dialog')).toContainText('247,891 千元')
  await page.keyboard.press('Escape')
  await button(page, '全部指标').click()
  await button(page, /毛利率 26.39/).click()
  await expect(page.getByRole('dialog')).toContainText('335,989,528')
  await page.keyboard.press('Escape')
  await page.getByLabel('载入示例').selectOption('2')
  await expect(page.getByText('6 项一致')).toBeVisible()
  await page.getByLabel('选择年报').selectOption('2024')
  await expect(page.getByText('此年报未列上年单季数据', { exact: false })).toBeVisible()
})
test('共享一个披露前时点不泄露文字，错误链接需手动返回', async ({ page }) => {
  await page.goto('/?ticker=600519&year=2025&asOfDate=2026-04-16')
  await expect(page.getByText('截止日尚未披露这份年报')).toBeVisible()
  await expect(page.getByLabel('待核验文本')).toHaveCount(0)
  await button(page, '切换到披露日').click()
  await expect(button(page, '修正 2 处并复核')).toBeVisible()
  await page.getByLabel('选择公司').selectOption('000333')
  await expect(button(page, /营业收入 4,564.52/)).toBeVisible()
  await page.getByLabel('待核验文本').fill('未公开原稿。')
  await page.evaluate(() =>
    Object.defineProperty(navigator, 'clipboard', {
      value: {
        writeText: async (v) => {
          window.copiedLink = v
        },
      },
    }),
  )
  await button(page, '复制年报与截止日链接').click()
  const link = await page.evaluate(() => window.copiedLink)
  expect(link).toBe(new URL('/?ticker=000333&year=2025&asOfDate=2026-03-31', page.url()).href)
  await expect(page).toHaveURL(link)
  await page.goto(link)
  await expect(button(page, /营业收入 4,564.52/)).toBeVisible()
  await expect(page.getByLabel('待核验文本')).not.toHaveValue('未公开原稿。')
  await page.goto('/?ticker=000333&year=2025&asOfDate=2026-02-29')
  await expect(page.getByText(/截止日无效/)).toBeVisible()
  await expect(page.getByLabel('待核验文本')).toHaveCount(0)
  await button(page, '返回默认年报').click()
  await expect(button(page, '修正 2 处并复核')).toBeVisible()
})
test('切换工作台保留手稿，退出登录清空各份手稿与账号输入', async ({ page }) => {
  await button(page, '登录').click()
  await button(page, '没有账号？创建个人账号').click()
  await page.getByLabel('用户名').fill('demo_' + randomUUID().slice(0, 12))
  await page.getByLabel('邮箱（选填）').fill('test-' + randomUUID() + '@example.invalid')
  await page.getByLabel('密码').fill(randomUUID())
  await button(page, '注册并登录').click()
  await expect(button(page, '退出登录')).toBeVisible()
  const draft = page.getByLabel('待核验文本')
  await draft.fill('未公开原稿 A')
  await page.getByLabel('选择公司').selectOption('000333')
  await expect(button(page, /营业收入 4,564.52/)).toBeVisible()
  await draft.fill('未公开原稿 B')
  await button(page, '两期对照').click()
  await expect(page).toHaveURL(/tab=reconcile/)
  await button(page.getByRole('navigation'), '财报核验').click()
  await expect(draft).toHaveValue('未公开原稿 B')
  await button(page, '退出登录').click()
  await expect(button(page, /营业收入 4,564.52/)).toBeVisible()
  await expect(draft).not.toHaveValue('未公开原稿 B')
  await page.getByLabel('选择公司').selectOption('600519')
  await expect(button(page, '修正 2 处并复核')).toBeVisible()
  await expect(draft).not.toHaveValue('未公开原稿 A')
  await button(page, '登录').click()
  await expect(page.getByLabel('用户名')).toHaveValue('')
  await button(page, '没有账号？创建个人账号').click()
  await expect(page.getByLabel('邮箱（选填）')).toHaveValue('')
})
test('新请求覆盖迟到的旧核验', async ({ page }) => {
  let release
  const wait = new Promise((r) => {
    release = r
  })
  await page.route('**/filings/verify', async (route) => {
    if (route.request().postDataJSON().text === '营业收入为1元') await wait
    await route.continue()
  })
  const input = page.getByLabel('待核验文本')
  await input.fill('营业收入为1元')
  const submitted = page.waitForRequest('**/filings/verify')
  await button(page, '核验数字').click()
  await submitted
  await input.fill('营业收入为1688.38亿元')
  await button(page, '核验数字').click()
  await expect(page.getByText('1 项一致')).toBeVisible()
  release()
  await expect(page.locator('.check-row')).toHaveCount(1)
  await expect(input).toHaveValue('营业收入为1688.38亿元')
})
test('桌面与窄屏无整页横向滚动，首页和原表支持键盘及无障碍检查', async ({ page }) => {
  for (const width of [1440, 1024, 768, 390, 320]) {
    await page.setViewportSize({ width, height: 860 })
    await noOverflow(page)
  }
  await page.setViewportSize({ width: 1280, height: 950 })
  expect.soft(await violations(page)).toEqual([])
  const trigger = button(page, /^营业收入.*1720.*有差异/)
  await trigger.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog')).toBeVisible()
  expect.soft(await violations(page)).toEqual([])
  await page.keyboard.press('Escape')
  await expect(trigger).toBeFocused()
})
for (const width of [1440, 390]) {
  test('登录、创建、正文引用、事件回放、反馈、报告与登出，宽度 ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: 940 })
    const requests = []
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('request', (req) => requests.push(req.url()))
    await page.getByLabel('选择公司').selectOption('000333')
    await expect(button(page, /营业收入 4,564.52/)).toBeVisible()
    await button(page, '创建研究').click()
    await button(page, '没有账号？创建个人账号').click()
    await page.getByLabel('用户名').fill('pw_' + randomUUID().slice(0, 12))
    await page.getByLabel('密码').fill(randomUUID())
    await button(page, '注册并登录').click()
    await expect(page.getByText('披露日 2026-03-31', { exact: false })).toBeVisible()
    await button(page, '启动研究').click()
    await expect(page.getByRole('heading', { name: '美的集团 · 2025 年报对照' })).toBeVisible()
    expect(requests.some((r) => r.endsWith('/api/clear') || r.endsWith('/api/upload'))).toBeFalsy()
    await noOverflow(page)
    await button(page, '复核副本').click()
    await expect(page.getByText(/\d+ 项核验一致/)).toBeVisible()
    const copy = page.getByLabel('报告副本', { exact: false })
    const original = await copy.inputValue()
    await button(page, '对调本期与上期').click()
    await expect(page.getByText('1 处待核对')).toBeVisible()
    await button(page, /定位第 \d+ 行/).click()
    await expect(copy).toBeFocused()
    expect(await copy.evaluate((el) => el.value.slice(el.selectionStart, el.selectionEnd))).toContain(
      '4071.50 亿元 | 4564.52 亿元',
    )
    await noOverflow(page)
    expect.soft(await violations(page)).toEqual([])
    await button(page, '修正该行并复核').click()
    await expect(page.getByText(/\d+ 项核验一致/)).toBeVisible()
    expect(await copy.inputValue()).toEqual(original)
    await button(page, '换错证据').click()
    await expect(page.getByText('1 处待核对')).toBeVisible()
    await button(page, '研究报告').click()
    await expect(page.locator('.report-body')).toContainText('14.03%E3E4')
    await button(page, '复核副本').click()
    await expect(page.getByText('1 处待核对')).toBeVisible()
    await button(page, '混淆收入口径').click()
    await expect(page.locator('.comparison.correct')).toContainText('营业收入为 4564.52 亿元')
    await button(page, '还原副本').click()
    await expect(page.getByText(/\d+ 项核验一致/)).toBeVisible()
    await copy.fill(original.replace('2025 年全年', '2024 年全年'))
    await expect(page.getByText('改动后需要重新核验')).toBeVisible()
    await button(page, '核验副本').click()
    await expect(page.getByText('1 处待核对')).toBeVisible()
    await button(page, '研究报告').click()
    await page.getByRole('link', { name: 'E3', exact: true }).first().click()
    await expect(page.locator('#source-3')).toBeFocused()
    await expect(page.locator('#source-3')).toContainText('归母净利润')
    await button(page, '回放快照').click()
    await expect(page.getByText(/已回放 16 个持久化事件/)).toBeVisible()
    await page.getByText('规划与工具用量').click()
    await expect(page.getByText('get_annual_filing', { exact: true }).first()).toBeVisible()
    await button(page, '审查').click()
    await expect(page.getByText('通过', { exact: true })).toHaveCount(3)
    await button(page, '保存反馈').click()
    await expect(page.getByText(/反馈已关联/)).toBeVisible()
    await button(page.getByRole('navigation'), '报告库').click()
    await expect(page.getByRole('heading', { name: '美的集团 · 2025 年报对照' })).toBeVisible()
    await button(page, '收藏').click()
    await expect(button(page, '已收藏')).toBeVisible()
    await noOverflow(page)
    await page.getByRole('link', { name: '独立研究页' }).click()
    await expect(page.getByText('报告正文', { exact: true })).toBeVisible()
    await noOverflow(page)
    await page.getByLabel('筛选报告证据').fill('无关词')
    await expect(page.getByText('没有匹配的证据。')).toBeVisible()
    await page.getByRole('link', { name: 'E3', exact: true }).first().click()
    await expect(page.locator('#evidence-3')).toBeFocused()
    await page.getByRole('link', { name: '返回报告库' }).click()
    await expect(page.getByRole('heading', { name: '报告预览' })).toBeVisible()
    await button(page, '退出登录').click()
    await expect(button(page, '登录')).toBeVisible()
    await expect(page.getByRole('heading', { name: '报告预览' })).toHaveCount(0)
    expect(errors).toEqual([])
  })
}

for (const width of [1440, 390]) {
  test('切换分解顺序，带入研究问题并回放专用计算工具，宽度 ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: 960 })
    await button(page, '利润拆解').click()
    const panel = page.locator('#profit-bridge')
    await expect(panel).toBeFocused()
    await expect(panel).toContainText('-39.08')
    await expect(panel).toContainText('-10.40')
    await button(page, '先换净利率').click()
    await expect(panel).toContainText('-10.05')
    await expect(panel).toContainText('-29.03')
    await expect(panel).toContainText('-39.08')
    await page.getByText('查看原值与计算口径').click()
    await expect(panel).toContainText('归母净利率等于归母净利润除以营业收入')
    await noOverflow(page)
    await button(page, '生成拆解报告').click()
    await button(page, '没有账号？创建个人账号').click()
    await page.getByLabel('用户名').fill('chart_' + randomUUID().slice(0, 12))
    await page.getByLabel('密码').fill(randomUUID())
    await button(page, '注册并登录').click()
    await expect(button(page, '利润变动拆解')).toHaveAttribute('aria-pressed', 'true')
    await button(page, '利润与现金流').click()
    await expect(page.getByLabel('研究问题', { exact: true })).toHaveValue(/现金流/)
    await button(page, '利润变动拆解').click()
    await expect(page.getByLabel('研究问题', { exact: true })).toHaveValue(/拆解/)
    await button(page, '启动研究').click()
    await expect(page.getByRole('heading', { name: '归母净利润变动拆解' })).toBeVisible()
    await expect(page.locator('.report-body')).toContainText('-29.03 亿元')
    await expect(page.locator('.report-body')).toContainText('-39.08 亿元')
    await noOverflow(page)
    await button(page, '复核副本').click()
    await expect(page.getByText(/\d+ 项核验一致/)).toBeVisible()
    await button(page, '回放快照').click()
    await page.getByText('规划与工具用量').click()
    await expect(page.getByText('decompose_profit_change', { exact: true }).first()).toBeVisible()
    await noOverflow(page)
  })
}

async function startDocument(page) {
  await button(page, '上传年报').click()
  await expect(page.getByRole('dialog')).toContainText('不会加入知识库')
  await button(page, '没有账号？创建个人账号').click()
  await page.getByLabel('用户名').fill('doc_' + randomUUID().slice(0, 12))
  await page.getByLabel('密码').fill(randomUUID())
  await button(page, '注册并登录').click()
  await expect(button(page, /选择年报 PDF/)).toBeVisible()
}
test('原件独立核验要求登录，拒绝空文件或伪装成 PDF 的文本', async ({ page }) => {
  await startDocument(page)
  const input = page.locator('input[type=file]')
  await input.setInputFiles({ name: '空文件.pdf', mimeType: 'application/pdf', buffer: Buffer.from('') })
  await expect(page.getByRole('alert')).toContainText('非空')
  await input.setInputFiles({
    name: '错误.pdf',
    mimeType: 'application/pdf',
    buffer: Buffer.from('bad content'),
  })
  await expect(page.getByRole('alert')).toContainText('有效的年报 PDF')
  await expect(page.getByLabel('核验原稿')).toHaveCount(0)
  await expect(button(page, /选择年报 PDF/)).toBeEnabled()
})

for (const width of [1440, 390]) {
  test('原件不在公开目录，按页核验、逐字修正、撤销与移除，宽度 ' + width, async ({ page }) => {
    test.skip(!process.env.FILINGS_DIR, '需先准备官方年报原件并指定 FILINGS_DIR')
    await page.setViewportSize({ width, height: 930 })
    const requests = []
    page.on('request', (req) => requests.push(req.url()))
    await startDocument(page)
    expect.soft(await violations(page)).toEqual([])
    await noOverflow(page)
    await page.locator('input[type=file]').setInputFiles(process.env.FILINGS_DIR + '/600600-2025.pdf')
    await expect(page.getByRole('heading', { name: '青岛啤酒 · 2025 年报' })).toBeVisible()
    const open = page.getByRole('link', { name: /打开原件第 5 页/ })
    await expect(open).toHaveAttribute('href', /^blob:http:.*#page=5$/)
    const blob = await open.getAttribute('href')
    if (width === 390) await page.locator('summary').first().click()
    await expect(page.locator('.facts').getByText('32,473,493,664', { exact: false })).toBeVisible()
    const analysis = page.locator('#profit-bridge')
    await expect(analysis.getByRole('heading', { name: '归母净利润变动拆解' })).toBeVisible()
    await button(page, '先换净利率').click()
    await expect(analysis).toContainText('如果只替换归母净利率')
    await expect(analysis.getByRole('button', { name: '生成拆解报告' })).toHaveCount(0)
    await expect(page.getByText('324.73', { exact: true })).toBeVisible()
    await button(page, '填入上年金额试错').click()
    const input = page.getByLabel('核验原稿')
    const before = await input.inputValue()
    await input.fill(before + '\n🚦 请核对。')
    await button(page, '核验数字').click()
    await expect(page.getByText('3 项有差异 · 1 项待核实')).toBeVisible()
    await noOverflow(page)
    await button(page, /经营现金流净额.*有差异/).click()
    expect(await input.evaluate((e) => e.value.slice(e.selectionStart, e.selectionEnd))).toBe(
      '51.55 亿元',
    )
    expect.soft(await violations(page)).toEqual([])
    await button(page, '修正 3 处并复核').click()
    await expect(page.getByText('3 项一致 · 1 项待核实')).toBeVisible()
    await expect(input).toHaveValue(/324\.73亿元。[\s\S]+45\.88亿元。[\s\S]+45\.93亿元。\n🚦 请核对。/)
    const receiving = page.waitForEvent('download')
    await button(page, '下载清单').click()
    const file = await receiving
    const content = await readFile(await file.path(), 'utf8')
    expect(content).toContain('600600-2025.pdf')
    expect(content).toContain('上期 32137830111 元')
    expect(content).not.toContain('披露日')
    await button(page, '撤销修正').click()
    await expect(input).toHaveValue(before + '\n🚦 请核对。')
    await button(page.getByRole('navigation'), '财报核验').click()
    await button(page, '上传年报').click()
    await expect(input).toHaveValue(before + '\n🚦 请核对。')
    await page.setViewportSize({ width: 320, height: 850 })
    await noOverflow(page)
    if (width === 390) await button(page, '移除原件').click()
    else await button(page, '退出登录').click()
    await expect(input).toHaveCount(0)
    expect(
      await page.evaluate(
        (url) =>
          fetch(url).then(
            () => true,
            () => false,
          ),
        blob,
      ),
    ).toBeFalsy()
    expect(requests.some((url) => /\/api\/(clear|upload|research-runs)$/.test(url))).toBeFalsy()
  })
}

test('年报问答按原值复算、定位来源、拒绝跨期并隔离编辑中的旧响应', async ({ page }) => {
  const launcher = button(page, '问年报')
  await launcher.click()
  const dialog = page.getByRole('dialog', { name: '问这份年报' })
  const input = dialog.getByLabel('年报问题')
  await expect(input).toBeFocused()
  await button(dialog, /每卖出一百元/).click()
  await expect(dialog.getByText('48.76%', { exact: true })).toBeVisible({ timeout: 18000 })
  await expect(dialog.getByText('-1.70 个百分点', { exact: true })).toBeVisible()
  await expect(dialog.getByRole('link', { name: /第 6 页/ })).toHaveCount(2)
  await expect(dialog.getByRole('link').first()).toHaveAttribute(
    'href',
    /^https:\/\/static.cninfo.com.cn\/.+#page=6$/,
  )
  await dialog.locator('summary').click()
  await expect(dialog).toContainText('最终选择 归母净利率')
  expect.soft(await violations(page)).toEqual([])
  await page.setViewportSize({ width: 320, height: 760 })
  await noOverflow(page)
  expect(await dialog.evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1)
  await input.fill('2022 年营收是多少？')
  await input.press('Control+Enter')
  await expect(dialog).toContainText('本次未计算')
  await expect(dialog.getByRole('link')).toHaveCount(0)
  await expect(dialog).not.toContainText('48.76%')
  await page.route(
    '**/filings/ask',
    async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 220))
      await route.fulfill({ json: { code: 0, data: { title: '过时结果' } } }).catch(() => {})
    },
    { times: 1 },
  )
  const starting = page.waitForRequest('**/filings/ask')
  await input.fill('营业收入')
  await button(dialog, '提问').click()
  await starting
  await input.fill('下一个问题')
  await expect(button(dialog, '提问')).toBeEnabled()
  await page.waitForTimeout(300)
  await expect(dialog).not.toContainText('过时结果')
  await page.keyboard.press('Escape')
  await expect(dialog).not.toBeVisible()
  await expect(launcher).toBeFocused()
  await page.getByLabel('选择公司').selectOption('000333')
  await expect(page.getByLabel('选择公司')).toHaveValue('000333')
  await expect(page.locator('#filing-title .name-field')).toHaveText(/^\s*美的集团/)
  await launcher.click()
  await expect(input).toHaveValue('')
  await expect(dialog).toContainText('000333')
})

test('上传件问答不能回退到同公司的目录，来源只指向本次上传的 PDF', async ({ page }) => {
  test.skip(!process.env.FILINGS_DIR, '需先准备年报原件并指定 FILINGS_DIR')
  await startDocument(page)
  await page.locator('input[type=file]').setInputFiles(process.env.FILINGS_DIR + '/600519-2025.pdf')
  await button(page, '问年报').click()
  const dialog = page.getByRole('dialog', { name: '问这份年报' })
  const input = dialog.getByLabel('年报问题')
  await input.fill('营业收入')
  await button(dialog, '提问').click()
  await expect(dialog).toContainText('1688.38 亿元', { timeout: 18000 })
  await expect(dialog.getByRole('link')).toHaveAttribute('href', /^blob:http:.*#page=6$/)
  await input.fill('毛利率比去年相差多少？')
  await button(dialog, '提问').click()
  await expect(dialog).toContainText('缺少计算依据', { timeout: 18000 })
  await expect(dialog.getByRole('link')).toHaveCount(0)
  await expect(dialog).not.toContainText('1688.38')
  await button(dialog, '关闭年报问答').click()
  await button(page, '移除原件').click()
  await expect(button(page, '问年报')).toHaveCount(0)
})

test('同一年度两次列示，切换口径、阅读原表并导出复算基数', async ({ page }) => {
  await button(page, '两期对照').click()
  await expect(page).toHaveURL(/tab=reconcile/)
  await expect(page.getByText('3 项金额有调整，调整前均与原披露值一致。')).toBeVisible()
  const detail = page.locator('#reconciliation-detail')
  await expect(detail).toContainText('7.3321%')
  await expect(detail).toContainText('7.3180%')
  await expect(detail).toContainText('-0.0141 个百分点')
  await expect(button(page, /营业收入.*3,531,377\.31/)).toHaveAttribute('aria-pressed', 'true')
  await button(page, /经营现金流净额.*3,509,317/).click()
  await expect(detail).toContainText('+0.0581 个百分点')
  await expect(page.getByRole('link', { name: '第 7 页' })).toHaveAttribute(
    'href',
    /1222994233\.PDF#page=7$/,
  )
  await expect(page.getByRole('link', { name: '第 8 页' })).toHaveAttribute(
    'href',
    /1225038237\.PDF#page=8$/,
  )
  const download = page.waitForEvent('download')
  await button(page, '下载对照').click()
  const text = await readFile(await (await download).path(), 'utf8')
  expect(text).toContain('新年报调整前 26900977516.70 元')
  expect(text).toContain('同比 7.3180%')
  expect(text).toContain('仅作研究辅助，不构成投资建议')
  for (const width of [1440, 1024, 768, 519, 390, 320]) {
    await page.setViewportSize({ width, height: 900 })
    await noOverflow(page)
    await expect(button(page, '报告库')).toBeInViewport({ ratio: 0.99 })
    if (width === 1440 || width === 320) expect.soft(await violations(page)).toEqual([])
  }
  await page.reload()
  await expect(detail).toContainText('7.3321%')
  await expect(button(page, '两期对照')).toHaveAttribute('aria-current', 'page')
})

test('两份原件倒序上传后按文件内容匹配页码，拒绝无关文件且不残留到下一账号', async ({ page }) => {
  test.skip(!process.env.FILINGS_EXTRA, '需指定两期年报原件目录 FILINGS_EXTRA')
  const path = (name) => process.env.FILINGS_EXTRA + '/' + name + '.pdf'
  const previous = path('603288-2024')
  const current = path('603288-2025')
  await button(page, '两期对照').click()
  await button(page, '对照我的年报').click()
  await expect(page.getByRole('dialog')).toContainText('不会加入知识库')
  await button(page, '没有账号？创建个人账号').click()
  await page.getByLabel('用户名').fill('pair_' + randomUUID().slice(0, 12))
  await page.getByLabel('密码').fill(randomUUID())
  await button(page, '注册并登录').click()
  await expect(button(page, '退出登录')).toBeVisible()
  await expect(button(page, '对照我的年报')).toBeEnabled()
  const input = page.locator('main.comparison input[type=file]')
  await input.setInputFiles([current, previous])
  await expect(page.getByText('上传原件', { exact: true })).toBeVisible({ timeout: 12000 })
  await expect(page.locator('#reconciliation-detail')).toContainText('7.3180%')
  const sources = await page.locator('.originals a').evaluateAll(async (links) =>
    Promise.all(
      links.map(async (l) => {
        const buf = await (await fetch(l.href)).arrayBuffer()
        const sum = await crypto.subtle.digest('SHA-256', buf)
        return {
          page: l.hash,
          sha256: Array.from(new Uint8Array(sum), (n) => n.toString(16).padStart(2, '0')).join(''),
        }
      }),
    ),
  )
  expect(sources).toEqual([
    { page: '#page=7', sha256: '5a97b13534438f5e85249752ef492fbd9e23af73e67845e47bad1ab7d92e20ee' },
    { page: '#page=8', sha256: '2c7fba45257decc8edc4a0d8462c51accf146593f8c6097b26ed5ad52cf4115e' },
  ])
  const local = await page.locator('.originals a').first().getAttribute('href')
  await input.setInputFiles([previous, path('600887-2025')])
  await expect(page.getByRole('alert')).toContainText('证券代码不同')
  await expect(page.locator('.originals a').first()).toHaveAttribute('href', local)
  await input.setInputFiles([current])
  await expect(page.getByRole('alert')).toContainText('请同时选择')
  await button(page, '财报核验').click()
  await button(page, '两期对照').click()
  await expect(page.getByText('上传原件', { exact: true })).toBeVisible()
  await button(page, '返回样例').click()
  await expect(page.getByText('公开样例', { exact: true })).toBeVisible()
  expect(
    await page.evaluate(
      (u) =>
        fetch(u).then(
          () => true,
          () => false,
        ),
      local,
    ),
  ).toBe(false)
  await input.setInputFiles([previous, current])
  await expect(page.getByText('上传原件', { exact: true })).toBeVisible()
  await button(page, '退出登录').click()
  await button(page, '两期对照').click()
  await expect(page.getByText('公开样例', { exact: true })).toBeVisible()
  await expect(page.locator('.originals a').first()).toHaveAttribute('href', /^https:/)
})
