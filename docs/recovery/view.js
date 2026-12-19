// 只处理本地固定测试脚本导出的最小事件集合，不访问业务服务。
const byId = (id) => document.getElementById(id)
const node = (tag, text, cls) => {
  const el = document.createElement(tag)
  if (text !== undefined) el.textContent = text
  if (cls) el.className = cls
  return el
}
const pad = (n) => String(n).padStart(2, '0')
const drills = {
  evidence: [
    '写入证据时',
    '重试也占用工具额度',
    '读取年报时进程中断，证据写入回滚。新进程沿用原计划重读年报，共保存 12 条证据，编号无重复。',
  ],
  report: [
    '写入报告时',
    '审核通过后仍可能回滚',
    '进程在写入报告前中断，事务回滚。恢复后复用已提交的证据和计算结果，重做综合与审核，最后只保存了一份报告。',
  ],
  budget: [
    '工具预算耗尽',
    '额度耗尽后停止执行',
    '任务最多允许两次调用。第二次已经登记，结果未知。系统按已消耗处理，恢复时直接停止，没有发起第三次调用或生成报告。',
  ],
  exhausted: [
    '连续三次中断',
    '第三次中断后停止',
    '测试在同一条证据写入处连续中断三次。调度器复核最后一次心跳，结束挂起的轮次，记录一条停止事件。没有第四次执行。',
  ],
  handoff: [
    '两个实例接管',
    '两端收到相同事件',
    '模拟旧版调度器在任务变为 RETRYING 后离开。两个 JVM 分别从序号 4 之后订阅，等到两端均已接入再让任务过期。只有一个实例继续执行。',
  ],
}
const toolNames = {
  resolve_security: '确认证券主体',
  get_annual_filing: '读取公开年报',
  calculate_financial_metrics: '计算财务指标',
  assess_financial_risk: '评估风险',
  check_evidence_coverage: '检查证据覆盖',
}
const eventNames = {
  run_created: '创建研究任务',
  plan_created: '制定研究计划',
  tool_started: '开始调用工具',
  tool_completed: '提交工具结果',
  synthesis_started: '开始综合',
  synthesis_completed: '完成草稿',
  review_completed: '完成审核',
  run_completed: '报告已入库',
  run_stopped: '研究已停止',
}
const titleOf = (e) =>
  e.resumed
    ? '从检查点恢复'
    : e.tool
      ? (e.type === 'tool_started' ? '开始' : '完成') + toolNames[e.tool]
      : eventNames[e.type] || e.type
const describe = (c, e) => {
  if (c.cuts.includes(e.seq))
    return c.mode === 'report'
      ? '审核已通过，报告写入仍受读锁阻塞。脚本此时终止进程，数据库里没有这次任务的报告。'
      : '工具开始事件已落库，证据写入被读锁阻塞。脚本此时终止进程，这次调用的结果仍然未知。'
  if (e.resumed)
    return (
      '从第 ' +
      e.turn +
      ' 轮已提交的检查点继续，沿用原计划。此前已登记 ' +
      e.cost +
      ' 次工具调用，还剩 ' +
      (c.budget - e.cost) +
      ' 次额度。'
    )
  if (e.type === 'run_stopped')
    return c.mode === 'budget'
      ? '两次工具额度已用完。未提交的年报结果不会进入证据表。'
      : '调度器在行锁下确认第三次执行已超时，写入停止事件，释放租约。'
  if (e.type === 'run_created')
    return (
      '研究对象为 ' +
      (c.ticker === '000333' ? '美的集团' : '贵州茅台') +
      '（' +
      c.ticker +
      '）。本次研究限定在 2025 年报，最多允许 ' +
      c.budget +
      ' 次工具调用。'
    )
  if (e.type === 'plan_created')
    return '首次计划随轻量检查点持久化。复查事件列表，整个任务只有一次 plan_created。'
  if (e.type === 'tool_started')
    return '先登记调用，再执行「' + toolNames[e.tool] + '」。此刻还不能判断调用是否成功。'
  if (e.type === 'tool_completed')
    return '「' + toolNames[e.tool] + '」的结果已和轮次记录一并提交。后续恢复可以利用这次观察。'
  if (e.type === 'synthesis_started') return '进入综合阶段，根据已提交的财务指标与证据形成研究草稿。'
  if (e.type === 'synthesis_completed')
    return '草稿已准备好。需要先通过引用、合规和评测检查，再写入报告库。'
  if (e.type === 'review_completed') return '审核结果已记录。此时还没有报告写入成功的确认事件。'
  return '在同一事务中写入通过审核的报告、冻结快照、结束任务并保存完成事件。'
}
const receipt = window.recoveryReceipt
let current, selected
const strip = byId('lanes')
function show(seq, focus = false) {
  const e = current.events[seq - 1]
  if (!e) return
  selected = seq
  let target
  strip.querySelectorAll('button').forEach((b) => {
    const active = Number(b.dataset.seq) === seq
    b.setAttribute('aria-pressed', String(active))
    b.tabIndex = active ? 0 : -1
    if (active) target = b
  })
  if (focus) target.focus()
  byId('sequence').textContent = '#' + pad(seq)
  byId('selected').textContent = titleOf(e)
  byId('event-text').textContent = describe(current, e)
  byId('previous').disabled = seq <= 1
  byId('next').disabled = seq >= current.events.length
  byId('meta').replaceChildren(
    ...[e.at?.slice(11, 19), e.type, e.tool, e.turn ? '第 ' + e.turn + ' 轮' : '尚未提交轮次', e.status]
      .filter(Boolean)
      .map((s) => node('span', s)),
  )
  byId('announce').textContent =
    drills[current.mode][0] + '，事件 ' + seq + '。' + titleOf(e) + '。' + byId('event-text').textContent
}
function drawScenario(c, seq) {
  current = c
  const [, title, body] = drills[c.mode]
  byId('scenario').textContent = title
  byId('explain').textContent =
    body + (c.deliveries ? ' 两端各收到 ' + c.deliveries[0] + ' 条，顺序与数据库一致。' : '')
  byId('outcome').textContent = {
    COMPLETED: '已完成',
    INSUFFICIENT_EVIDENCE: '证据不足',
    FAILED: '失败',
  }[c.status]
  byId('outcome').className = c.status === 'COMPLETED' ? '' : 'stopped'
  document
    .querySelectorAll('#choices button')
    .forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.key === c.mode)))
  const facts = [
    ['执行次数', c.attempts],
    ['工具调用', c.calls.length + ' / ' + c.budget],
    ['已存证据', c.evidence + ' 条'],
    ['正式报告', c.reports + ' 份'],
  ]
  byId('counts').replaceChildren(
    ...facts.map(([k, v]) => {
      const el = node('div')
      el.append(node('dt', k), node('dd', v))
      return el
    }),
  )
  let start = 0
  strip.replaceChildren()
  for (const [i, end] of [...c.cuts, c.events.length].entries()) {
    const row = node('div', undefined, 'lane')
    const segment = c.events.slice(start, end)
    const group = node('div', undefined, 'ticks')
    const label =
      i === 0 ? '初次执行' : segment[0].type === 'run_stopped' ? '终止记录' : '第 ' + (i + 1) + ' 次执行'
    row.append(node('b', label), group)
    for (const ev of segment) {
      const button = node('button', pad(ev.seq))
      button.dataset.seq = ev.seq
      button.setAttribute('aria-label', '事件 ' + pad(ev.seq) + '，' + titleOf(ev))
      button.title = titleOf(ev)
      button.addEventListener('click', () => show(ev.seq))
      if (c.cuts.includes(ev.seq)) button.classList.add('cut')
      group.append(button)
    }
    if (i < c.cuts.length) row.append(node('span', '中断', 'gap'))
    else row.append(node('span', c.reports ? '完成' : '停止', 'last'))
    strip.append(row)
    start = end
  }
  byId('journal').replaceChildren(
    ...c.calls.map((call, index) => {
      const el = node('li')
      const name = node('div')
      name.append(node('b', toolNames[call.name]), node('code', call.name))
      el.append(
        node('span', pad(index + 1)),
        name,
        node(
          'strong',
          call.status === 'SUCCESS' ? '成功' : '中断，结果未知',
          call.status === 'SUCCESS' ? '' : 'stopped',
        ),
      )
      return el
    }),
  )
  byId('cost').textContent = c.calls.filter((t) => t.status === 'INTERRUPTED').length + ' 次中断'
  byId('calls').open = false
  show(seq)
}
function readLocation() {
  const [mode, n] = location.hash.slice(1).split('/')
  const item = receipt.cases.find((c) => c.mode === mode) || receipt.cases[0]
  const v = Number(n)
  drawScenario(item, Number.isInteger(v) && v > 0 && v <= item.events.length ? v : item.cuts[0])
}
function boot() {
  byId('environment').textContent =
    'MySQL ' + receipt.mysql + ' · ' + receipt.cases.length + ' 组故障测试'
  const stamp = node(
    'time',
    new Date(receipt.finishedAt).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false }) +
      '（北京时间）',
  )
  stamp.dateTime = receipt.finishedAt
  byId('environment').append(stamp)
  byId('choices').replaceChildren(
    ...receipt.cases.map((c, i) => {
      const btn = node('button')
      btn.dataset.key = c.mode
      btn.append(node('span', pad(i + 1)), node('b', drills[c.mode][0]))
      btn.addEventListener('click', () => {
        if (location.hash === '#' + c.mode) readLocation()
        else location.hash = c.mode
      })
      return btn
    }),
  )
  byId('previous').onclick = () => show(selected - 1)
  byId('next').onclick = () => show(selected + 1)
  strip.addEventListener('keydown', (event) => {
    const n = { ArrowRight: selected + 1, ArrowLeft: selected - 1, Home: 1, End: current.events.length }[
      event.key
    ]
    if (typeof n !== 'number') return
    event.preventDefault()
    show(n, true)
  })
  window.addEventListener('hashchange', readLocation)
  readLocation()
  byId('download').href = URL.createObjectURL(
    new Blob([JSON.stringify(receipt, null, 2)], { type: 'application/json' }),
  )
  byId('download').hidden = false
  byId('app').hidden = false
}
try {
  boot()
} catch (err) {
  byId('error').hidden = false
  throw err
}
