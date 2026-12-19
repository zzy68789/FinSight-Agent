// 本机 MySQL 的可选入口。在指定的本机套接字上创建随机空库和受限账号，测试结束只清理本次创建的资源。
import { spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdtempSync, rmSync, writeFileSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { resolve, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const [binary, defaults, socket, maven = 'mvn', ...goals] = process.argv.slice(2)
if (!binary || !defaults || !socket) {
  throw Error(
    '用法为 node scripts/check-mysql.mjs <mysql> <client.cnf> <mysql.sock> [--restart [--receipt 新文件.js] | mvn 及其参数]',
  )
}
if (!statSync(socket).isSocket()) throw Error('请选择本机 MySQL 套接字')
if ((statSync(defaults).mode & 0o077) !== 0) throw Error('请为本机管理连接提供仅所有者可读的文件')

function query(input) {
  const client = spawnSync(
    binary,
    [
      '--defaults-file=' + resolve(defaults),
      '--protocol=SOCKET',
      '--socket=' + resolve(socket),
      '--skip-column-names',
      '--batch',
    ],
    { input, encoding: 'utf8' },
  )
  if (client.error) throw client.error
  if (client.status !== 0)
    throw Error(
      '本机 MySQL 操作失败，请核对权限和连接。' + (client.stderr.match(/ERROR \d+/)?.[0] || ''),
    )
  return client.stdout.trim()
}

if (
  maven === '--restart' &&
  goals.length &&
  (goals.length !== 2 || goals[0] !== '--receipt' || !goals[1].endsWith('.js'))
)
  throw Error('记录格式为 --restart --receipt 新文件.js')
const port = Number(query('SELECT @@port'))
if (!Number.isInteger(port) || port < 1 || port > 65535) throw Error('未找到本机 MySQL 端口')
const name = 'finsight_it_' + randomBytes(6).toString('hex')
const pass = randomBytes(24).toString('hex')
const dir = mkdtempSync(join(tmpdir(), 'finsight-it-'))
const file = join(dir, 'mysql.properties')
const account = "'" + name + "'@'127.0.0.1'"
let database = false,
  user = false
try {
  query('CREATE DATABASE ' + name + ' DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci')
  database = true
  query('CREATE USER ' + account + " IDENTIFIED BY '" + pass + "'")
  user = true
  query('GRANT ALL ON `' + name.replaceAll('_', '\\_') + '`.* TO ' + account)
  writeFileSync(file, 'database=' + name + '\npassword=' + pass + '\nport=' + port + '\n', {
    mode: 0o600,
  })
  if (maven === '--restart') {
    const { checkRestart } = await import('./check-restart.mjs')
    const data = await checkRestart({ binary, name, pass, port, dir })
    if (goals.length) {
      const line = '// 隔离库进程中断实测，仅保存核验所需的状态与事件摘要。\n'
      writeFileSync(
        resolve(goals[1]),
        line + 'window.recoveryReceipt = ' + JSON.stringify(data, null, 2) + '\n',
        { flag: 'wx' },
      )
      console.log('已写出五组故障验收记录。')
    }
  } else {
    const run = spawnSync(
      maven,
      [
        '-B',
        '-ntp',
        '-Dfinsight.mysql.fixture=' + file,
        ...(goals.length ? goals : ['-Dtest=MySqlPersistenceIntegrationTest', 'test']),
      ],
      {
        cwd: fileURLToPath(new URL('../backend/', import.meta.url)),
        stdio: 'inherit',
      },
    )
    if (run.error) throw run.error
    process.exitCode = run.status ?? 1
  }
} finally {
  rmSync(file, { force: true })
  try {
    if (user) query('DROP USER ' + account)
  } finally {
    if (database) query('DROP DATABASE ' + name)
    rmSync(dir, { recursive: true, force: true })
  }
}
