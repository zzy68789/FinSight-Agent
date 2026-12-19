import { useEffect, useState } from 'react'
import {
  ArrowLeft,
  ArrowUpRight,
  BookPlus,
  CheckCircle2,
  ChevronRight,
  Download,
  Flag,
  FolderSearch,
  GitCompare,
  History,
  Plus,
  ScanText,
  Search,
  Star,
  Trash2,
} from 'lucide-react'
import { downloadReport, get, post, save } from '../api'
import { time } from '../domain'
import type { Report, ReportSummary, Review, Trace } from '../domain'
import { Confirm, Dialog, ErrorLine, Loading, Wait, useAction, useLoad, useShell } from '../ui'
import { Timeline } from '../research/Timeline'
import { difference } from './compare'
import { Calculations, EvidenceDetail, EvidenceList, ReportBody } from './ReportBody'
import '../work.css'

function Feedback({ task, close }: { task: number; close: () => void }) {
  const { toast } = useShell()
  const { busy, error, run } = useAction()
  return (
    <Dialog title="反馈报告问题" close={close}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const body = Object.fromEntries(new FormData(e.currentTarget))
          run(async () => {
            await post('/research-runs/' + task + '/feedback', body)
            close()
            toast('已记录反馈并关联本次快照')
          })
        }}
      >
        <label>
          类型
          <select name="feedback_type">
            {['数字错', '引用错', '逻辑错', '信息过期', '证据不足', '其他'].map((v) => (
              <option key={v}>{v}</option>
            ))}
          </select>
        </label>
        <label>
          说明
          <textarea name="detail" rows={4} maxLength={1000} placeholder="例如，证据 E3 的报告期与正文不同" />
        </label>
        <button className="button primary" disabled={busy}>
          保存反馈
        </button>
        <ErrorLine text={error} />
      </form>
    </Dialog>
  )
}

function Draft({ value: v, close }: { value: Report; close: () => void }) {
  const [text, edit] = useState(v.content)
  const [review, set] = useState<Review>()
  const { busy, run, error, clear } = useAction()
  const names: Record<string, string> = {
    FILING_VALUE: '原文不一致',
    FILING_CITATION: '证据编号不一致',
    COMPLIANCE: '合规问题',
    ADDED: '新增行',
    REMOVED: '缺少原行',
  }
  return (
    <Dialog title="复核报告副本" close={close} wide>
      <div className="stack">
        <p className="hint">
          与归档时的原文逐行比较。引用和文本的修改都会列出，检查仅针对副本，不修改归档报告。
        </p>
        <textarea
          value={text}
          readOnly={busy}
          className="draft-copy"
          aria-label="报告副本"
          spellCheck={false}
          rows={11}
          onChange={(e) => {
            edit(e.target.value)
            set(undefined)
            clear()
          }}
          maxLength={32000}
        />
        <div className="actions">
          <button
            className="button primary"
            disabled={!text.trim() || busy}
            onClick={() =>
              run(async () =>
                set(await post<Review>('/research-runs/' + v.taskId + '/check-draft', { markdown: text })),
              )
            }
          >
            <ScanText />
            复核副本
          </button>
          <button
            className="button"
            disabled={busy}
            onClick={() => {
              edit(v.content)
              set(undefined)
              clear()
            }}
          >
            恢复原文
          </button>
          <button className="link" onClick={() => save(v.ticker + '-副本.md', text)}>
            下载当前副本
          </button>
        </div>
        <ErrorLine text={error} />
        {review && (
          <div aria-live="polite">
            <h3>
              已核对 {review.checked} 行 ·{' '}
              {review.issues.length ? review.issues.length + ' 处差异' : '与归档原文一致'}
            </h3>
            {review.issues.map((item, i) => (
              <div className="issue" key={i}>
                <strong>
                  第 {item.line} 行 · {names[item.code] || item.code}
                </strong>
                <p className="MISMATCH">副本　{item.actual || '空行'}</p>
                <p className="MATCH">原文　{item.expected || '空行'}</p>
              </div>
            ))}
          </div>
        )}
      </div>
    </Dialog>
  )
}
function Versions({ value, close }: { value: Report; close: () => void }) {
  const { go } = useShell()
  const { value: versions, error } = useLoad<ReportSummary[]>(
    '/threads/' + encodeURIComponent(value.threadId) + '/reports',
  )
  const options = versions?.filter((v) => v.reportId !== value.reportId)
  const [selected, set] = useState<number>()
  const compare = selected || options?.[0]?.reportId
  const other = useLoad<Report>(compare ? '/reports/' + compare : null)
  return (
    <Dialog wide title={'版本对比 · 当前 v' + value.version} close={close}>
      <div className="stack">
        <ErrorLine text={error || other.error} />
        {versions && !options?.length ? (
          <>
            <p>该会话目前只有一个版本。再研究一次并选择「生成同会话新版本」即可逐行对比。</p>
            <button className="button" onClick={() => go({ view: 'research' }, value.snapshot.request)}>
              继续研究 <ArrowUpRight />
            </button>
          </>
        ) : options?.length ? (
          <>
            <label>
              对照版本
              <select value={compare} onChange={(e) => set(+e.target.value)}>
                {options.map((v) => (
                  <option value={v.reportId} key={v.reportId}>
                    v{v.version} · {v.title} · {time(v.createdAt)}
                  </option>
                ))}
              </select>
            </label>
            {other.value && (
              <>
                <div className="row">
                  <span className="hint">原版本删去的行标为 −，当前版本新增的行标为 +。</span>
                  <button className="link" onClick={() => go({ view: 'reports', report: compare })}>
                    打开对照版本
                  </button>
                </div>
                <div className="diff">
                  {difference(other.value.content, value.content).map((line, i) => (
                    <p key={i} className={line.kind}>
                      <span>{line.kind === 'add' ? '+' : line.kind === 'remove' ? '−' : ' '}</span>
                      {line.text}
                    </p>
                  ))}
                </div>
              </>
            )}
          </>
        ) : !error ? (
          <Wait />
        ) : null}
      </div>
    </Dialog>
  )
}

function EvidencePanel({ v, open }: { v: Report; open: (id: number) => void }) {
  const [tab, set] = useState(0)
  const trace = useLoad<Trace>(tab === 2 ? '/research-runs/' + v.taskId + '/trace' : null)
  const data = v.snapshot.state
  return (
    <aside className="sheet proof-panel">
      <div className="segments">
        {['证据 ' + data.evidence.length, '指标与风险', '任务轨迹'].map((label, i) => (
          <button key={i} aria-pressed={tab === i} onClick={() => set(i)}>
            {label}
          </button>
        ))}
      </div>
      {tab === 0 ? (
        <EvidenceList items={data.evidence} open={open} />
      ) : tab === 1 ? (
        <Calculations state={data} open={open} />
      ) : trace.error ? (
        <ErrorLine text={trace.error} />
      ) : trace.value ? (
        <Timeline events={trace.value.events} />
      ) : (
        <Wait />
      )}
      <details className="snapshot">
        <summary>快照与版本</summary>
        <p className="hint">{data.schema} · 冻结摘要</p>
        <code className="break">{v.snapshotHash}</code>
      </details>
    </aside>
  )
}

function Detail({ value: v }: { value: Report }) {
  const { go, toast } = useShell()
  const [favorite, setFav] = useState(v.favorite)
  const [modal, show] = useState<'draft' | 'feedback' | 'versions' | 'export' | 'remove' | number>()
  const { error, busy, run } = useAction()
  const close = () => show(undefined)
  const evidence = typeof modal === 'number' ? v.snapshot.state.evidence[modal - 1] : undefined
  const toggle = async () => {
    const saved = await post<{ favorite: boolean }>(`/reports/${v.reportId}/favorite?favorite=${!favorite}`)
    setFav(saved.favorite)
  }
  return (
    <div className="page">
      <div className="row">
        <button className="link" onClick={() => go({ view: 'reports' })}>
          <ArrowLeft />
          报告库
        </button>
        <div className="actions">
          <button className="link" onClick={() => run(toggle)} disabled={busy} aria-pressed={favorite}>
            <Star fill={favorite ? 'currentColor' : 'none'} />
            {favorite ? '已收藏' : '收藏'}
          </button>
          <button className="button compact" onClick={() => show('versions')}>
            <GitCompare />
            版本对比
          </button>
          <button className="button compact" onClick={() => show('draft')}>
            <ScanText />
            复核副本
          </button>
          <button className="button compact primary" onClick={() => show('export')}>
            <Download />
            导出报告
          </button>
        </div>
      </div>
      <ErrorLine text={error} />
      <div className="report-layout">
        <div className="sheet report">
          <h1>{v.title}</h1>
          <div className="report-meta">
            <span className="MATCH">
              <CheckCircle2 size={15} /> 核验通过
            </span>
            <span>v{v.version}</span>
            <span>{time(v.createdAt)}</span>
          </div>
          <ReportBody body={v.content} open={show} />
          <div className="actions report-actions">
            <button className="link" onClick={() => go({ view: 'research' }, v.snapshot.request)}>
              <History />
              继续研究
            </button>
            <button
              className="link"
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await post('/reports/' + v.reportId + '/knowledge-base')
                  toast('已加入个人资料库')
                })
              }
            >
              <BookPlus />
              加入资料库
            </button>
            <button className="link" onClick={() => show('feedback')}>
              <Flag />
              反馈问题
            </button>
            <button className="link subdued" onClick={() => show('remove')}>
              <Trash2 />
              删除
            </button>
          </div>
        </div>
        <EvidencePanel v={v} open={show} />
      </div>
      {evidence && (
        <Dialog title={'证据 E' + modal} close={close}>
          <EvidenceDetail value={evidence} />
        </Dialog>
      )}
      {modal === 'draft' && <Draft value={v} close={close} />}
      {modal === 'feedback' && <Feedback task={v.taskId} close={close} />}
      {modal === 'versions' && <Versions value={v} close={close} />}
      {modal === 'remove' && (
        <Confirm
          title="删除报告"
          detail="从报告库移除该版本及对应的资料索引。研究任务和回放事件仍会保留。"
          close={close}
          confirm={async () => {
            await get('/reports/' + v.reportId, { method: 'DELETE' })
            go({ view: 'reports' })
            toast('报告已移除')
          }}
        />
      )}
      {modal === 'export' && (
        <Dialog title="导出报告" close={close}>
          <div className="stack">
            {(['md', 'pdf', 'docx'] as const).map((format, i) => (
              <button
                className="button"
                key={format}
                disabled={busy}
                onClick={() =>
                  run(async () => {
                    await downloadReport(v.reportId, v.ticker, format)
                    close()
                  })
                }
              >
                {busy ? <Loading /> : <Download />}
                {['Markdown 原文', 'PDF 阅读版', 'Word 可编辑文档'][i]}
              </button>
            ))}
            <ErrorLine text={error} />
          </div>
        </Dialog>
      )}
    </div>
  )
}

export default function Archive({ id }: { id?: number }) {
  const { go } = useShell()
  const [keyword, search] = useState('')
  const [term, apply] = useState('')
  const [only, filter] = useState(false)
  const [cursors, page] = useState<number[]>([])
  const { value, error } = useLoad<ReportSummary[]>(
    id
      ? null
      : `/reports?keyword=${encodeURIComponent(term)}&favoriteOnly=${only}${cursors.length ? '&before=' + cursors.at(-1) : ''}`,
  )
  const detail = useLoad<Report>(id ? '/reports/' + id : null)
  useEffect(() => {
    const timer = window.setTimeout(() => {
      apply(keyword.trim())
      page([])
    }, 230)
    return () => clearTimeout(timer)
  }, [keyword])
  if (id)
    return detail.value ? (
      <Detail value={detail.value} />
    ) : detail.error ? (
      <div className="page">
        <ErrorLine text={detail.error} />
        <button className="button" onClick={() => go({ view: 'reports' })}>
          返回报告库
        </button>
      </div>
    ) : (
      <Wait />
    )
  return (
    <div className="page">
      <div className="page-title">
        <div>
          <h1>报告库</h1>
          <p>查看已通过核验的研究报告、证据和历史版本。</p>
        </div>
        <button className="button primary" onClick={() => go({ view: 'research' })}>
          <Plus />
          创建研究
        </button>
      </div>
      <section className="sheet list-sheet">
        <div className="list-filter">
          <label className="search">
            <Search />
            <input
              type="search"
              aria-label="搜索报告"
              placeholder="搜索代码、标题或正文"
              value={keyword}
              onChange={(e) => search(e.target.value)}
            />
          </label>
          <div className="segments">
            <button
              aria-pressed={!only}
              onClick={() => {
                filter(false)
                page([])
              }}
            >
              全部报告
            </button>
            <button
              aria-pressed={only}
              onClick={() => {
                filter(true)
                page([])
              }}
            >
              <Star />
              已收藏
            </button>
          </div>
        </div>
        {error ? (
          <ErrorLine text={error} />
        ) : !value ? (
          <Wait />
        ) : !value.length ? (
          <div className="empty">
            <FolderSearch size={29} />
            <h2>{term || only || cursors.length ? '未找到符合条件的报告' : '第一份研究报告将保存在这里'}</h2>
            <p>从公开年报创建研究，或查看任务记录中的停止原因。</p>
            <button className="link" onClick={() => go({ view: 'tasks' })}>
              查看任务记录 <ChevronRight />
            </button>
          </div>
        ) : (
          value.map((v) => (
            <a
              className="list-item"
              key={v.reportId}
              href={'/reports/' + v.reportId}
              onClick={(e) => {
                if (!e.metaKey && !e.ctrlKey) {
                  e.preventDefault()
                  go({ view: 'reports', report: v.reportId })
                }
              }}
            >
              <div className="item-main">
                <h2>
                  {v.title} {v.favorite && <Star fill="currentColor" />}
                </h2>
                <p className="hint">
                  {v.ticker} · 版本 {v.version} · 任务 #{v.taskId}
                </p>
              </div>
              <span className="actions">
                <small>{time(v.createdAt)}</small>
                <ChevronRight />
              </span>
            </a>
          ))
        )}
        {(cursors.length > 0 || value?.length === 100) && (
          <div className="actions list-filter">
            <button
              className="button compact"
              disabled={!cursors.length}
              onClick={() => page(cursors.slice(0, -1))}
            >
              上一页
            </button>
            <button
              className="button compact"
              disabled={value?.length !== 100}
              onClick={() => page([...cursors, value!.at(-1)!.reportId])}
            >
              下一页
            </button>
          </div>
        )}
      </section>
    </div>
  )
}
