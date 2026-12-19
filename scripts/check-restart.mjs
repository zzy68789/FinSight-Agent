// 在脚本新建的隔离库里检查旧库升级和真实进程中断恢复。只向自己启动的子进程发送信号。
import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { randomBytes, randomUUID } from 'node:crypto'
import { readFileSync, rmSync, writeFileSync, existsSync } from 'node:fs'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { consumeSseChunk } from '../frontend/src/modules/sseEventStream.js'
import { replayAgentEvents } from '../frontend/src/modules/agentEventProjection.js'

const root = fileURLToPath(new URL('../backend/', import.meta.url))
const jar = join(root, 'target/finsight-backend-0.1.0-SNAPSHOT.jar')

async function until(condition, description, timeout = 12000) {
  const end = Date.now() + timeout
  while (Date.now() < end) {
    const value = await condition()
    if (value) return value
    await delay(75)
  }
  throw Error('未观察到' + description)
}

function watchProcess(child) {
  return new Promise((resolve) => {
    child.once('error', () => resolve(false))
    child.once('exit', () => resolve(true))
  })
}

async function stop(child, signal) {
  if (!child || child.exitCode !== null || child.signalCode !== null || !child.pid) return
  const ending = watchProcess(child)
  child.kill(signal)
  const timer = setTimeout(() => child.kill('SIGKILL'), 5000)
  try {
    await ending
  } finally {
    clearTimeout(timer)
  }
}

// 只用普通测试账号创建 V1 表与合成数据，模拟历史库未被 Flyway 接管的状态。
function initLegacy(query) {
  assert.equal(
    query('SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()'),
    '0',
  )
  query(readFileSync(join(root, 'src/main/resources/db/migration/V1__init.sql'), 'utf8'))
  query(`
    INSERT INTO research_task(id,owner_id,thread_id,query,search_mode,status,created_at,updated_at)
      VALUES(41,901,'old-thread','历史问题','stock-document','COMPLETED',NOW(),NOW());
    INSERT INTO report(id,owner_id,task_id,thread_id,content,version,review_status,favorite,created_at)
      VALUES (81,901,41,'old-thread','迁移前报告·仅作研究辅助，不构成投资建议。',4,'PASS',1,NOW());
    INSERT INTO checkpoint(thread_id,task_id,state_json,created_at) VALUES ('old-thread',41,'{}',NOW());
    INSERT INTO stock_analysis_snapshot
      (id,owner_id,task_id,thread_id,ticker,exchange_code,company_name,industry,report_period,
        search_mode,snapshot_json,status,created_at,updated_at)
      VALUES(51,901,41,'old-thread','000000','SZ','测试企业','测试行业','20231231',
        'stock-document','{}','FROZEN',NOW(),NOW());
    INSERT INTO stock_evidence_item(snapshot_id,task_id,source_type,source_name,page_number,
      metric_name,raw_value,excerpt,created_at) VALUES(51,41,'UPLOADED_REPORT','示例资料',17,
      'OPERATING_REVENUE',123456.789,'早期凭证',NOW());
    INSERT INTO stock_metric_result(snapshot_id,task_id,metric_name,formula,display_value,status,created_at)
      VALUES(51,41,'TEST','a / b','1.00','PASS',NOW());`)
}

function checkLegacy(query) {
  assert.equal(
    query(
      "SELECT GROUP_CONCAT(CONCAT(version,':',type) ORDER BY installed_rank) FROM flyway_schema_history WHERE success=1",
    ),
    '1:BASELINE,2:SQL,3:SQL,4:SQL,5:SQL,6:SQL,7:SQL',
  )
  assert.equal(
    query('SELECT content,version,favorite,owner_id,task_id FROM report WHERE id=81'),
    '迁移前报告·仅作研究辅助，不构成投资建议。\t4\t1\t901\t41',
  )
  assert.equal(
    query('SELECT runtime_type,lease_epoch,event_sequence,status FROM research_task WHERE id=41'),
    'LEGACY_WORKFLOW\t0\t0\tCOMPLETED',
  )
  assert.equal(
    query('SELECT state_version,turn_no,state_json FROM checkpoint WHERE task_id=41'),
    'workflow-v1\t0\t{}',
  )
  assert.equal(
    query(
      'SELECT e.page_number,e.raw_value,e.excerpt,s.owner_id FROM stock_evidence_item e JOIN stock_analysis_snapshot s ON e.snapshot_id=s.id WHERE e.task_id=41',
    ),
    '17\t123456.789000\t早期凭证\t901',
  )
  assert.equal(
    query('SELECT display_value,formula_version FROM stock_metric_result WHERE task_id=41'),
    '1.00\tv1',
  )
}

// 在写入前利用临时库的共享读锁停住指定步骤，达到后才中断 JVM。锁随专用连接关闭而释放。
async function readLock(binary, args, table) {
  assert.ok(['stock_evidence_item', 'report'].includes(table))
  const session = spawn(binary, [...args, '--unbuffered'], { stdio: ['pipe', 'pipe', 'ignore'] })
  let ready = false,
    failed = false
  session.once('error', () => {
    failed = true
  })
  session.stdin.on('error', () => {
    failed = true
  })
  session.stdout.on('data', (buf) => {
    if (buf.toString().includes('LOCKED')) ready = true
  })
  session.stdin.write(`LOCK TABLES ${table} READ; SELECT 'LOCKED';\n`)
  try {
    await until(() => {
      if (failed || session.exitCode !== null) throw Error('隔离库加锁失败')
      return ready
    }, '隔离库读锁')
    return session
  } catch (err) {
    await stop(session, 'SIGTERM')
    throw err
  }
}

async function start(config) {
  const env = { PATH: process.env.PATH, HOME: process.env.HOME, LANG: 'en_US.UTF-8' }
  if (process.env.JAVA_HOME) env.JAVA_HOME = process.env.JAVA_HOME
  const child = spawn(
    'java',
    ['-Xmx360m', '-jar', jar, '--spring.config.additional-location=' + pathToFileURL(config).href],
    { cwd: root, env, stdio: ['ignore', 'pipe', 'pipe'] },
  )
  let output = '',
    failed = false
  child.once('error', () => {
    failed = true
  })
  for (const stream of [child.stdout, child.stderr])
    stream.on('data', (b) => {
      output = (output + b.toString()).slice(-12000)
    })
  try {
    const base = await until(
      () => {
        if (failed || child.exitCode !== null) throw Error('测试进程启动失败，请确认 JDK 和隔离库配置')
        const match = output.match(/Tomcat started on port (\d+)/)
        if (match) return 'http://127.0.0.1:' + match[1]
      },
      '隔离进程的监听端口',
      45000,
    )
    return { child, base }
  } catch (err) {
    await stop(child, 'SIGTERM')
    throw err
  }
}

function call(server, path, token, data, extra = {}) {
  const headers = { ...extra }
  if (token) headers.Authorization = 'Bearer ' + token
  if (data) headers['Content-Type'] = 'application/json'
  return fetch(server.base + '/api' + path, {
    headers,
    method: data ? 'POST' : 'GET',
    body: data && JSON.stringify(data),
    signal: AbortSignal.timeout(30000),
  })
}

async function json(server, path, token, data) {
  const res = await call(server, path, token, data)
  assert.equal(res.status, 200, path)
  const result = await res.json()
  assert.equal(result.code, 0, path)
  return result.data
}

async function firstEvents(server, token, payload, events) {
  const res = await call(server, '/research-runs', token, payload)
  assert.equal(res.status, 200)
  let pending = ''
  for await (const chunk of res.body.pipeThrough(new TextDecoderStream())) {
    const part = consumeSseChunk(pending, chunk, false)
    pending = part.buffer
    for (const msg of part.messages) {
      if (msg.data === '[DONE]') return
      events.push(JSON.parse(msg.data))
    }
  }
}

async function verify(server, query, task, token, initial, action, table) {
  await until(
    () => {
      const status = query('SELECT status FROM research_task WHERE id=' + task)
      if (status === 'FAILED' || status === 'INSUFFICIENT_EVIDENCE') {
        console.error(
          '恢复停止',
          query('SELECT stage,stop_reason,attempt_count FROM research_task WHERE id=' + task),
        )
        throw Error('任务未恢复')
      }
      return status === 'COMPLETED'
    },
    '后台调度器自动恢复',
    30000,
  )
  assert.equal(query('SELECT attempt_count,lease_epoch FROM research_task WHERE id=' + task), '2\t2')
  assert.equal(query("SELECT COUNT(*) FROM report WHERE review_status='PASS' AND task_id=" + task), '1')
  assert.equal(
    query("SELECT COUNT(*) FROM stock_analysis_snapshot WHERE status='FROZEN' AND task_id=" + task),
    '1',
  )
  assert.equal(
    query(
      'SELECT COUNT(*),COUNT(DISTINCT evidence_key) FROM stock_evidence_item WHERE task_id=' + task,
    ),
    '12\t12',
  )
  assert.equal(
    query(
      "SELECT COUNT(*) FROM agent_event_outbox WHERE event_type='run_completed' AND task_id=" + task,
    ),
    '1',
  )
  assert.equal(query("SELECT COUNT(*) FROM agent_turn WHERE status='PLANNED' AND task_id=" + task), '0')
  assert.equal(
    query('SELECT id,turn_no,action_json FROM agent_turn WHERE id=' + action.split('\t')[0]),
    action,
  )
  const path = '/research-runs/' + task
  const response = await call(server, path + '/events', token, null, {
    'Last-Event-ID': String(initial.at(-1).data.sequence),
  })
  assert.equal(response.status, 200)
  const part = consumeSseChunk('', await response.text(), true)
  assert.equal(part.messages.at(-1).data, '[DONE]')
  const events = initial.concat(part.messages.slice(0, -1).map((m) => JSON.parse(m.data)))
  const trace = await json(server, path + '/trace', token)
  assert.deepEqual(
    events.map((e) => e.data.sequence),
    Array.from({ length: events.length }, (_, idx) => idx + 1),
  )
  assert.deepEqual(
    trace.events.map((e) => e.sequence),
    events.map((e) => e.data.sequence),
  )
  assert.deepEqual(
    trace.events.map((e) => e.eventId),
    events.map((e) => e.data.eventId),
  )
  assert.equal(events.filter((e) => e.step === 'run_completed').length, 1)
  assert.equal(events.at(-1).step, 'run_completed')
  const interrupted = trace.toolCalls.filter((c) => c.status === 'INTERRUPTED')
  assert.equal(interrupted.length, table === 'report' ? 0 : 1)
  assert.equal(trace.toolCalls.length, table === 'report' ? 5 : 6)
  if (interrupted.length) {
    assert.equal(interrupted[0].errorCode, 'LEASE_REPLACED')
    assert.equal(interrupted[0].turnId, Number(action.split('\t')[0]))
    assert.equal(interrupted[0].resultJson, null)
  }
  assert.ok(trace.toolCalls.every((c) => c.status === 'SUCCESS' || c.status === 'INTERRUPTED'))
  assert.equal(events.filter((e) => e.step === 'plan_created').length, 1)
  const starts = events.filter((e) => e.step === 'run_created')
  assert.deepEqual(
    starts.map((e) => e.data.resumed),
    [false, true],
  )
  assert.equal(starts[1].data.toolCallCount, table === 'report' ? 5 : 2)
  assert.equal(events.at(-1).data.toolCallCount, trace.toolCalls.length)
  assert.equal(
    Number(query('SELECT tool_call_count FROM research_task WHERE id=' + task)),
    trace.toolCalls.length,
  )
  assert.equal(
    Number(query('SELECT turn_count FROM research_task WHERE id=' + task)),
    trace.turns.length,
  )
  assert.equal(trace.turns.length, 6)
  console.log(
    '工具共 ' +
      trace.toolCalls.length +
      ' 次，含中断 ' +
      interrupted.length +
      ' 次。轮次和预算与任务表一致。',
  )
  const result = replayAgentEvents(events)
  assert.equal(result.events.filter((e) => e.type === 'run_resumed').length, 1)
  assert.deepEqual(replayAgentEvents(trace.events).events, result.events)
  assert.equal(result.reviewStatus, 'PASS')
  assert.equal(result.compliance.status, 'PASS')
  assert.equal(result.evaluation.status, 'PASS')
  assert.equal(result.evidence.length, 12)
  assert.equal((await json(server, '/reports/' + result.reportId, token)).content, result.finalReport)
  assert.equal((await call(server, '/reports/81', token)).status, 404)
  console.log(
    `任务 ${task} 已自动恢复。轮次 ${trace.turns.length}，事件 ${initial.length} + ${events.length - initial.length}，证据 ${result.evidence.length}，通过报告 1 份。`,
  )
}

// 在第三次中断后检查终止事件、未完成轮次、预算和续传结束。
async function verifyLimit(server, query, task, token) {
  await until(
    () => query('SELECT status FROM research_task WHERE id=' + task) === 'FAILED',
    '达到三次后自动停止',
    15000,
  )
  assert.equal(
    query('SELECT attempt_count,turn_count,tool_call_count FROM research_task WHERE id=' + task),
    '3\t2\t4',
  )
  const trace = await json(server, '/research-runs/' + task + '/trace', token)
  assert.deepEqual(
    trace.turns.map((turn) => turn.status),
    ['SUCCESS', 'INTERRUPTED'],
  )
  assert.deepEqual(
    trace.toolCalls.map((c) => c.status),
    ['SUCCESS', 'INTERRUPTED', 'INTERRUPTED', 'INTERRUPTED'],
  )
  assert.equal(trace.events.filter((e) => e.type === 'run_stopped').length, 1)
  assert.equal(trace.events.filter((e) => e.type === 'run_created').length, 3)
  assert.equal(trace.events.at(-1).type, 'run_stopped')
  assert.equal(trace.events.at(-1).payload.toolCallCount, 4)
  assert.equal(trace.events.at(-1).payload.turnCount, 2)
  assert.match(trace.events.at(-1).payload.reason, /^ATTEMPTS_EXHAUSTED/)
  assert.equal(query('SELECT COUNT(*) FROM report WHERE task_id=' + task), '0')
  const response = await call(server, '/research-runs/' + task + '/events', token, null, {
    'Last-Event-ID': String(trace.events.at(-1).sequence - 1),
  })
  const final = consumeSseChunk('', await response.text(), true).messages
  assert.equal(final.length, 2)
  assert.equal(JSON.parse(final[0].data).step, 'run_stopped')
  assert.equal(final[1].data, '[DONE]')
  console.log('连续三次中断后任务失败，保持两轮四次调用，一条停止事件，报告 0 份。')
}

// 两个实例同时订阅同一断点，只有一个实例可以领取和继续研究。
async function verifyHandoff(server, peer, query, task, token, first) {
  assert.notEqual(server.base, peer.base)
  // 先让两端各回放一条已提交事件，确认连接已经建立，再把任务置为过期。
  const cursor = first.at(-1).data.sequence - 1
  const channel = async (host) => {
    const res = await call(host, '/research-runs/' + task + '/events', token, null, {
      'Last-Event-ID': String(cursor),
    })
    assert.equal(res.status, 200)
    return res
  }
  const channels = await Promise.all([channel(server), channel(peer)])
  assert.equal(query('SELECT status,attempt_count FROM research_task WHERE id=' + task), 'RETRYING\t1')
  query('UPDATE research_task SET updated_at=DATE_SUB(NOW(), INTERVAL 10 MINUTE) WHERE id=' + task)
  const both = await Promise.all(
    channels.map(async (res) => {
      const messages = consumeSseChunk('', await res.text(), true).messages
      assert.equal(messages.at(-1).data, '[DONE]')
      return messages.slice(0, -1).map((m) => JSON.parse(m.data).data.eventId)
    }),
  )
  const trace = await json(peer, '/research-runs/' + task + '/trace', token)
  const expected = trace.events.filter((e) => e.sequence > cursor).map((e) => e.eventId)
  assert.deepEqual(both[0], expected)
  assert.deepEqual(both[1], expected)
  assert.equal(trace.events.at(-1).type, 'run_completed')
  console.log(
    '两个 JVM 均在领取前接入，各收到 ' + expected.length + ' 条事件，与 outbox 同序且无缺漏。',
  )
  return both.map((ids) => ids.length)
}

// 最后一次调用虽然未写入结果，仍需占用调用预算。
async function verifyBudget(server, query, task, token) {
  await until(
    () =>
      ['INSUFFICIENT_EVIDENCE', 'COMPLETED', 'FAILED'].includes(
        query('SELECT status FROM research_task WHERE id=' + task),
      ),
    '预算耗尽停止',
    30000,
  )
  assert.equal(
    query('SELECT status,turn_count,tool_call_count FROM research_task WHERE id=' + task),
    'INSUFFICIENT_EVIDENCE\t2\t2',
  )
  const trace = await json(server, '/research-runs/' + task + '/trace', token)
  assert.deepEqual(
    trace.turns.map((turn) => turn.status),
    ['SUCCESS', 'INTERRUPTED'],
  )
  assert.deepEqual(
    trace.toolCalls.map((c) => c.status),
    ['SUCCESS', 'INTERRUPTED'],
  )
  assert.equal(trace.events.at(-1).type, 'run_stopped')
  assert.equal(trace.events.at(-1).payload.toolCallCount, 2)
  assert.equal(trace.events.at(-1).payload.turnCount, 2)
  assert.match(trace.events.at(-1).payload.reason, /^BUDGET_EXHAUSTED/)
  assert.equal(query('SELECT COUNT(*) FROM report WHERE task_id=' + task), '0')
  console.log('预算 2 次已耗尽。保留中断记录，未追加调用，报告 0 份。')
}

// 固定字段清单，不记录用户标识、凭据、任务正文、工具参数以及原始事件负载。
async function receipt(server, query, task, token, scenario) {
  const trace = await json(server, '/research-runs/' + task + '/trace', token)
  const { status, turns, toolCalls, events } = trace
  const reports = Number(query('SELECT COUNT(*) FROM report WHERE task_id=' + task))
  const evidence = Number(query('SELECT COUNT(*) FROM stock_evidence_item WHERE task_id=' + task))
  const attempts = Number(query('SELECT attempt_count FROM research_task WHERE id=' + task))
  assert.deepEqual(
    events.map((e) => e.sequence),
    events.map((_, i) => i + 1),
  )
  assert.equal(events.filter((e) => e.type === 'plan_created').length, 1)
  assert.equal(events.filter((e) => ['run_stopped', 'run_completed'].includes(e.type)).length, 1)
  assert.equal(reports, status === 'COMPLETED' ? 1 : 0)
  assert.equal(evidence, reports * 12)
  assert.equal(attempts, scenario.mode === 'exhausted' ? 3 : 2)
  assert.equal(events.at(-1).payload.turnCount, turns.length)
  assert.equal(events.at(-1).payload.toolCallCount, toolCalls.length)
  return {
    ...scenario,
    status,
    attempts,
    reports,
    evidence,
    turns: turns.length,
    budget: events[0].payload.budget.maxToolCalls,
    calls: toolCalls.map((t) => ({ name: t.toolName, status: t.status })),
    events: events.map((e) => ({
      seq: e.sequence,
      turn: e.turnNo,
      type: e.type,
      status: e.status,
      tool: e.payload.toolName,
      resumed: e.payload.resumed,
      cost: e.payload.toolCallCount,
      at: e.createdAt,
    })),
  }
}

// 只接受上层测试脚本新建的随机库和专用账号。
export async function checkRestart({ binary, name, pass, port, dir }) {
  if (!existsSync(jar)) throw Error('请先在 backend 执行 mvn package -DskipTests')
  assert.match(name, /^finsight_it_[a-f0-9]{12}$/)
  const client = join(dir, 'client.cnf')
  const config = join(dir, 'drill.properties')
  const device = '127.0.0.1'
  const args = [
    '--defaults-file=' + client,
    '--skip-column-names',
    '--batch',
    '--default-character-set=utf8mb4',
  ]
  const query = (sql) => {
    const r = spawnSync(binary, args, { input: sql, encoding: 'utf8', timeout: 5000 })
    if (r.status !== 0) throw Error('隔离库查询异常 ' + (r.stderr?.match(/ERROR \d+/)?.[0] || ''))
    return r.stdout.trim()
  }
  writeFileSync(
    client,
    `[client]\nhost=${device}\nprotocol=tcp\nport=${port}\nuser=${name}\npassword=${pass}\ndatabase=${name}\n`,
    { mode: 0o600 },
  )
  let server, lock, peer
  try {
    writeFileSync(
      config,
      `server.address=${device}
server.port=0
spring.datasource.url=jdbc:mysql://${device}:${port}/${name}?serverTimezone=Asia/Shanghai&useSSL=false&allowPublicKeyRetrieval=true
spring.datasource.username=${name}
spring.datasource.password=${pass}
spring.datasource.hikari.maximum-pool-size=4
spring.datasource.hikari.minimum-idle=1
spring.data.redis.host=127.0.0.1
spring.data.redis.port=1
finsight.auth.token-secret=${randomBytes(36).toString('hex')}
finsight.market.tushare.enabled=false
finsight.agent.recovery-stale-after=PT4S
finsight.agent.recovery-interval-ms=500
`,
      { mode: 0o600 },
    )
    initLegacy(query)
    server = await start(config)
    checkLegacy(query)
    console.log(
      '已将预置历史数据的 V1 库接管并升级到 V7，用户归属、正文、检查点、快照、指标和证据一致。',
    )
    const id = 'recovery_' + randomUUID().slice(0, 8),
      password = randomUUID()
    await json(server, '/auth/register', null, {
      username: id,
      password,
      email: id + '@example.invalid',
    })
    const token = (await json(server, '/auth/login', null, { username: id, password })).token
    const cases = []
    const mysql = query('SELECT VERSION()')
    // 前两组验证正常恢复，后三组覆盖预算、尝试上限和两实例接管。
    for (const [table, ticker, mode] of [
      ['stock_evidence_item', '000333', 'evidence'],
      ['report', '600519', 'report'],
      ['stock_evidence_item', '600519', 'budget'],
      ['stock_evidence_item', '000333', 'exhausted'],
      ['stock_evidence_item', '600519', 'handoff'],
    ]) {
      const tight = mode === 'budget'
      lock = await readLock(binary, args, table)
      const first = []
      const stream = firstEvents(
        server,
        token,
        {
          ...(tight ? { budget: { max_tool_calls: 2, max_turns: 6, timeout_seconds: 30 } } : {}),
          ticker,
          filing_year: 2025,
          as_of_date: '2026-04-17',
          search_mode: 'filing',
          thread_id: randomUUID(),
          research_question:
            '对照年报复核营业收入、归母净利润与经营现金流，利润和经营现金流是否同向变化？',
        },
        first,
      ).then(
        () => null,
        (e) => e,
      )
      const waiting = () =>
        query(
          `SELECT COUNT(*) FROM information_schema.processlist WHERE DB=DATABASE() AND STATE LIKE '%lock%' AND LOWER(INFO) LIKE 'insert%into ${table}%'`,
        ) === '1'
      const expectedEvent = (e) =>
        table === 'report'
          ? e.step === 'review_completed'
          : e.step === 'tool_started' && e.data.toolName === 'get_annual_filing'
      await until(() => first.some(expectedEvent) && waiting(), '测试写入阻塞', 8000)
      const task = first[0].data.taskId
      assert.ok(Number.isSafeInteger(task) && task > 41)
      console.log('中断测试 JVM，等待写入表 ' + table + '，收到 ' + first.length + ' 条事件。')
      await stop(server.child, 'SIGKILL')
      await stop(lock, 'SIGTERM')
      lock = null
      assert.ok(await stream, '预期连接因进程中断而结束')
      assert.equal(query('SELECT COUNT(*) FROM report WHERE task_id=' + task), '0')
      const action = query(
        "SELECT id,turn_no,action_json FROM agent_turn WHERE status='PLANNED' AND task_id=" + task,
      )
      assert.match(action, /^\d+\t\d+\t/)
      assert.equal(
        query(
          "SELECT COUNT(*) FROM agent_event_outbox WHERE event_type='run_completed' AND task_id=" +
            task,
        ),
        '0',
      )
      const cuts = [Number(query('SELECT event_sequence FROM research_task WHERE id=' + task))]
      assert.equal(cuts[0], first.at(-1).data.sequence)
      if (tight) {
        assert.equal(first[0].data.budget.maxTurns, 6)
        assert.equal(first[0].data.budget.timeout, 'PT30S')
        assert.equal(first[0].data.budget.maxToolCalls, 2)
      }
      if (mode === 'exhausted') {
        for (let round = 2; round <= 3; round++) {
          lock = await readLock(binary, args, table)
          server = await start(config)
          await until(waiting, '恢复进程到达阻塞点', 15000)
          assert.equal(Number(query('SELECT attempt_count FROM research_task WHERE id=' + task)), round)
          await stop(server.child, 'SIGKILL')
          await stop(lock, 'SIGTERM')
          lock = null
          assert.equal(
            query(
              "SELECT id,turn_no,action_json FROM agent_turn WHERE status='PLANNED' AND task_id=" +
                task,
            ),
            action,
          )
          cuts.push(Number(query('SELECT event_sequence FROM research_task WHERE id=' + task)))
          console.log('在同一处中断第 ' + round + ' 次执行，原动作保持不变。')
        }
      } else if (mode === 'handoff') {
        // 只修改本次脚本新建的任务，模拟调度器更新状态后、提交线程池前退出。
        query(
          "UPDATE research_task SET status='RETRYING',stage='RETRYING',lease_owner=NULL,lease_until=NULL,updated_at=DATE_ADD(NOW(), INTERVAL 5 MINUTE) WHERE id=" +
            task,
        )
      }
      server = await start(config)
      let deliveries
      if (mode === 'exhausted') {
        await verifyLimit(server, query, task, token)
      } else if (tight) {
        await verifyBudget(server, query, task, token)
      } else {
        if (mode === 'handoff') {
          peer = await start(config)
          deliveries = await verifyHandoff(server, peer, query, task, token, first)
          await stop(peer.child, 'SIGTERM')
          peer = null
        }
        await verify(server, query, task, token, first, action, table)
      }
      checkLegacy(query)
      cases.push(await receipt(server, query, task, token, { mode, table, ticker, cuts, deliveries }))
    }
    return { schema: 1, finishedAt: new Date().toISOString(), mysql, cases }
  } finally {
    await stop(peer?.child, 'SIGTERM')
    await stop(server?.child, 'SIGTERM')
    await stop(lock, 'SIGTERM')
    rmSync(client, { force: true })
    rmSync(config, { force: true })
  }
}
