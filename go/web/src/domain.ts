// 与服务端 JSON 的逐字段边界。金额、比率和展示值只从十进制字符串读取。
export interface Options {
  registration: boolean
  model: boolean
  market: boolean
  news: boolean
  today: string
  version: string
}
export interface Account {
  userId: number
  username: string
  email: string
  role: 'ADMIN' | 'USER'
  status: 'DISABLED' | 'ACTIVE'
  createdAt: string
}
export type Session = Account & { token: string }
export interface Notice {
  ticker: string
  company: string
  year: number
  published: string
}
export interface Source {
  name: string
  year: number
  page: number
  url: string
  raw: string
  priorRaw: string | null
  unit: string
  originalPrior: string | null
}
export interface Fact {
  id: string
  name: string
  quarter: number
  unit: string
  value: string | null
  previous: string | null
  change: string | null
  changeUnit: string
  formula: string
  sources: Source[]
}
export interface Check {
  status: 'MATCH' | 'MISMATCH' | 'UNVERIFIED'
  metric: string | null
  quarter: number
  dimension: 'LEVEL' | 'CHANGE' | null
  start: number
  end: number
  actual: string
  expected: string | null
  reason: string
}
export interface Path {
  intermediate: string
  incomeEffect: string
  marginEffect: string
  rounding: string
}
export interface Bridge {
  previous: string
  current: string
  priorRate: string
  currentRate: string
  difference: string
  incomeFirst: Path
  marginFirst: Path
}
export interface Verification {
  state: 'READY' | 'NOT_DISCLOSED' | 'DATA_MISSING'
  ticker?: string
  company?: string
  year?: number
  url: string | null
  sha256: string | null
  unit: string | null
  facts: Fact[]
  checks: Check[]
  profitBridge: Bridge | null
}
export interface Decision {
  mode: string
  selected: string
  proposed: string
  reason: string
  model?: string
  inputTokens: number
  outputTokens: number
  elapsedMs: number
}
export interface Answer {
  state: string
  title: string
  explanation: string
  routing: Decision
  values: { label: string; display: string; basis: string }[]
  sources: Source[]
}
export interface AnnualFile {
  company: string
  ticker: string
  year: number
  page: number
  unit: string
  sha256: string
  url: string
}
export interface Comparison {
  current: AnnualFile
  previous: AnnualFile
  rows: {
    id: string
    name: string
    state: 'ADJUSTED' | 'SAME' | 'REVIEW'
    original: string
    beforeAdjustment: string | null
    comparative: string
    current: string
    deltaYuan: string
    reportedRate: string | null
    unadjustedRate: string | null
    impact: string | null
  }[]
}

export type Mode = 'filing' | 'hybrid' | 'web' | 'document'
export interface Study {
  ticker: string
  research_question: string
  search_mode: Mode
  filing_year: number
  as_of_date: string
  research_depth: 'quick' | 'standard' | 'deep'
  time_horizon: string
  thread_id?: string
  budget?: { max_turns: number; max_tool_calls: number; timeout_seconds: number }
}
export interface Task {
  taskId: number
  threadId: string
  status: string
  stopReason: string
  sequence: number
  request: Study
  createdAt: string
  updatedAt: string
  reportId: number | null
  retryCount: number
}
export interface Evidence {
  sourceType: string
  sourceName: string
  url: string
  pageNumber: number
  reportPeriod: string
  metricName: string
  rawValue: string
  normalizedValue: string
  excerpt: string
  asOf: string
  score?: number
}
export interface Metric {
  metricName: string
  value: string | null
  displayValue: string
  formula: string
  formulaVersion: string
  status: string
  reason: string
  evidenceRefs: string[]
}
export interface Risk {
  finalScore: string
  riskLevel: string
  dimensions: { name: string; score: number; weight: number; reason: string; evidenceRef: string }[]
  warnings: string[]
}
export interface Quote {
  date: string
  open: string
  high: string
  low: string
  close: string
  volume: string
  amount: string
  nav?: string
  navPublished?: string
  accumNav?: string
  netAsset?: string
  totalNetAsset?: string
}
export interface Result {
  schema: string
  done: string[]
  decision: Decision
  fullCode: string
  etf: boolean
  companyName: string
  evidence: Evidence[]
  metrics: Metric[]
  riskAssessment: Risk
  marketSeries?: Quote[]
  notes: string[]
}
export interface ReportSummary {
  reportId: number
  taskId: number
  threadId: string
  version: number
  ticker: string
  title: string
  favorite: boolean
  createdAt: string
}
export type Report = ReportSummary & {
  content: string
  snapshotHash: string
  snapshot: { request: Study; state: Result }
}
export interface Review {
  checked: number
  issues: { line: number; code: string; actual: string; expected: string }[]
}
export interface LibraryFile {
  id: number
  name: string
  pages: number
  bytes: number
  reportId: number | null
  createdAt: string
}
export interface EventData {
  toolName?: string
  summary?: string
  durationMs?: number
  reason?: string
  warning?: string
  plan?: { goal: string; intent?: string; reason?: string; nextTool?: string }
  decision?: Decision
  reviewStatus?: string
  reportId?: number
  status?: string
  attempt?: number
  result?: { evidence?: Evidence[]; metrics?: Metric[]; riskAssessment?: Risk; marketSeries?: Quote[] }
}
export interface RunEvent {
  taskId: number
  sequence: number
  type: string
  turnNo: number
  payload: EventData
  createdAt: string
}
export interface Trace {
  task: Task
  events: RunEvent[]
  status: string
  stopReason: string
}

export type View = 'verify' | 'upload' | 'compare' | 'research' | 'tasks' | 'reports' | 'documents' | 'admin'
export interface Route {
  view: View
  report?: number
  task?: number
  query?: string
}
export const compareQuestion = '对照年报复核营业收入、归母净利润与经营现金流，利润和经营现金流是否同向变化？'
export const bridgeQuestion = '拆解归母净利润的变动，分别计算收入与净利率的贡献。改变替换顺序，结果有何差异？'
export const labels: Record<View, string> = {
  verify: '财报核验',
  upload: '上传年报',
  compare: '两期对照',
  research: '研究工作台',
  tasks: '任务记录',
  reports: '报告库',
  documents: '资料库',
  admin: '管理',
}
export const states: Record<string, string> = {
  QUEUED: '排队中',
  RUNNING: '执行中',
  COMPLETED: '已完成',
  FAILED: '执行失败',
  INSUFFICIENT_EVIDENCE: '证据不足',
  CANCELLED: '已取消',
}
export const statusNames = { MATCH: '一致', MISMATCH: '有差异', UNVERIFIED: '待核实' }
export const modes: Record<Mode, string> = {
  filing: '公开年报',
  hybrid: '混合检索',
  web: '公开数据',
  document: '个人资料',
}
export const isDone = (state: string) =>
  ['COMPLETED', 'FAILED', 'INSUFFICIENT_EVIDENCE', 'CANCELLED'].includes(state)
export function group(raw: string | null | undefined, unit = '') {
  if (raw == null || raw === '') return '—'
  const [whole, part] = raw.split('.')
  return whole.replace(/\B(?=(\d{3})+(?!\d))/g, ',') + (part == null ? '' : '.' + part) + unit
}
export function time(value: string) {
  return new Date(value).toLocaleString('zh-CN', {
    timeZone: 'Asia/Shanghai',
    hour12: false,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}
