import { useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowDown,
  ArrowRight,
  BookOpen,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  CircleAlert,
  CircleHelp,
  CircleMinus,
  Clipboard,
  Download,
  FilePlus2,
  Info,
  Link2,
  MessageCircleQuestion,
  ScanText,
  Undo2,
  WandSparkles,
} from 'lucide-react'
import { message, post, save } from '../api'
import { bridgeQuestion, compareQuestion, statusNames } from '../domain'
import type { Check, Fact, Notice, Verification } from '../domain'
import {
  Dialog,
  DocumentTag,
  ErrorLine,
  Loading,
  Picker,
  SourceLink,
  Wait,
  useShell,
  validateFiles,
} from '../ui'
import { byKey, checklist, parseLink, repair, sample, titleOf } from './logic'
import { Ask, FactList, Proof } from './Proof'
import { BridgeView, Overview } from './Overview'

type Selection = { entry: Notice; date: string }
type Modal = 'samples' | 'help' | 'ask' | 'all' | { fact?: Fact; check?: Check }

export function FilingPage({
  query,
  upload = false,
  active,
}: {
  query?: string
  upload?: boolean
  active: boolean
}) {
  const { notices, options, toast, go } = useShell()
  const [selection, select] = useState<Selection | null>(() => parseLink(notices, query || '', options.today))
  const [file, setFile] = useState<File>()
  const [data, set] = useState<Verification>()
  const [draft, edit] = useState('')
  const [source, setSource] = useState('')
  const [exercise, practice] = useState(!upload)
  const [undo, setUndo] = useState<string>()
  const [busy, pending] = useState(false)
  const [error, fail] = useState('')
  const [modal, show] = useState<Modal>()
  const [filter, pick] = useState<Check['status']>()
  const request = useRef<AbortController | undefined>(undefined)
  const input = useRef<HTMLTextAreaElement>(null)
  const previous = useRef(query)
  // 手稿仅保留在当前标签页的组件内，按公司和年度隔离，登出后组件销毁。
  const drafts = useRef(new Map<string, string>())
  const n = selection?.entry || notices[0]
  const date = selection?.date || ''
  const ready = data?.state === 'READY'
  const checks = source === draft && data ? data.checks : []
  const problems = checks.filter((c) => c.status === 'MISMATCH')
  const companies = useMemo(
    () => [...new Set(notices.map((v) => v.ticker))].map((t) => notices.find((v) => v.ticker === t)!),
    [notices],
  )

  function change(entry: Notice, day: string) {
    if (selection && entry.ticker === n.ticker && entry.year === n.year && date === day) return
    if (selection && !exercise) drafts.current.set(n.ticker + n.year, draft)
    select({ entry, date: day })
    set(undefined)
    setUndo(undefined)
    show(undefined)
    pick(undefined)
    fail('')
    const saved = drafts.current.get(entry.ticker + entry.year)
    practice(saved === undefined)
    edit(saved ?? '')
  }
  useEffect(() => {
    if (!active) {
      show(undefined)
      return
    }
    if (query !== previous.current) {
      previous.current = query
      const choice = parseLink(notices, query || '', options.today)
      if (choice) change(choice.entry, choice.date)
      else {
        select(null)
        set(undefined)
        show(undefined)
        fail('')
      }
    }
  }, [query, active])
  async function verify(text: string, initial = false, selected = file) {
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    const signal = controller.signal
    pending(true)
    fail('')
    pick(undefined)
    try {
      let result: Verification
      if (upload) {
        if (!selected) return
        const form = new FormData()
        form.set('file', selected)
        form.set('text', text)
        result = await post('/filings/document/verify', form, { signal })
        if (!signal.aborted && result.ticker && result.company && result.year)
          select({
            entry: { ticker: result.ticker, company: result.company, year: result.year, published: '' },
            date: '',
          })
      } else {
        const check = (value: string) =>
          post<Verification>(
            '/filings/verify',
            { ticker: n.ticker, year: n.year, asOfDate: date, text: value },
            { signal },
          )
        result = await check(text)
        if (initial && exercise && result.state === 'READY' && !signal.aborted) {
          text = sample(n, result.facts)
          edit(text)
          result = await check(text)
        }
      }
      if (!signal.aborted) {
        setSource(text)
        set(result)
      }
    } catch (e) {
      if (!signal.aborted) fail(message(e))
    } finally {
      if (!signal.aborted) pending(false)
    }
  }
  useEffect(() => {
    if (!upload && selection && date && active) void verify(exercise ? '' : draft, true)
    return () => request.current?.abort()
  }, [n.ticker, n.year, date, upload, Boolean(selection)])
  useEffect(() => {
    if (
      active &&
      !upload &&
      selection &&
      !data &&
      date &&
      (!request.current || request.current.signal.aborted)
    )
      void verify(exercise ? '' : draft, true)
  }, [active])
  function remove() {
    request.current?.abort()
    request.current = undefined
    setFile(undefined)
    set(undefined)
    edit('')
    setUndo(undefined)
    fail('')
    pending(false)
  }
  function chooseFile(files: File[]) {
    try {
      validateFiles(files, 1)
      setFile(files[0])
      void verify('', false, files[0])
    } catch (e) {
      fail(message(e))
    }
  }
  function changeText(text: string) {
    edit(text)
    setUndo(undefined)
    practice(false)
    fail('')
    pick(undefined)
  }
  function replace(rows: Check[]) {
    try {
      const next = repair(draft, rows)
      setUndo(draft)
      edit(next)
      practice(false)
      void verify(next)
    } catch (e) {
      fail(message(e))
    }
  }
  function launch(question: string) {
    go(
      { view: 'research' },
      {
        ticker: n.ticker,
        filing_year: n.year,
        as_of_date: date,
        search_mode: 'filing',
        research_depth: 'standard',
        time_horizon: '1Y',
        research_question: question,
      },
    )
  }
  async function share() {
    const q = new URLSearchParams({ ticker: n.ticker, year: String(n.year), asOfDate: date })
    try {
      await navigator.clipboard.writeText(location.origin + '/?' + q)
      toast('已复制年报链接，不包含核验原文')
    } catch {
      fail('无法使用剪贴板，请允许浏览器复制链接')
    }
  }
  const close = () => show(undefined)
  if (!selection)
    return (
      <section className="sheet empty">
        <h1>年报链接无效</h1>
        <p>请确认公司、年度和截止日，或重新选择公开年报。</p>
        <button className="button" onClick={() => go({ view: 'verify', query: '' })}>
          重新选择
        </button>
      </section>
    )
  if (upload && !ready)
    return (
      <section className="upload-area">
        <h1>上传年报</h1>
        <p>从年报摘要中提取营业收入、归母净利润和经营现金流，再按原表单位核对文本。</p>
        <div className="sheet padded stack">
          {file ? (
            <>
              <DocumentTag name={file.name} remove={remove} />
              {busy && <Wait label="正在解析摘要与比较列" />}
            </>
          ) : (
            <Picker label="选择一份年报" onChoose={chooseFile} />
          )}
          <ErrorLine text={error} />
          {file && !busy && (
            <button className="button" onClick={remove}>
              重新选择 PDF
            </button>
          )}
          <h3>选择带文字层的 A 股年度报告</h3>
          <p className="hint">
            读取前 24
            页的合并报表摘要。不支持扫描件、加密文件或缺少比较列的表格。临时核验不会把文件写入个人资料库，提问也在本机处理。
          </p>
          <button className="link" onClick={() => go({ view: 'compare' })}>
            有两期原件？对照上年比较列 <ArrowRight />
          </button>
        </div>
      </section>
    )
  return (
    <>
      <div className="filing-head">
        <div className="subject">
          <div className="company">
            {upload ? (
              <h1>
                {n.company} {n.year} 年报
              </h1>
            ) : (
              <h1 className="select-name">
                {n.company}
                <ChevronDown />
                <select
                  aria-label="公司"
                  value={n.ticker}
                  onChange={(e) => {
                    const target =
                      notices.find((v) => v.ticker === e.target.value && v.year === n.year) ||
                      companies.find((v) => v.ticker === e.target.value)!
                    change(target, target.published)
                  }}
                >
                  {companies.map((v) => (
                    <option key={v.ticker} value={v.ticker}>
                      {v.company} · {v.ticker}
                    </option>
                  ))}
                </select>
              </h1>
            )}
            <code>
              {n.ticker}.{n.ticker.startsWith('6') ? 'SH' : 'SZ'}
            </code>
            {!upload && (
              <>
                <span className="select-year">
                  {n.year} 年报 <ChevronDown size={14} />
                  <select
                    aria-label="报告年度"
                    value={n.year}
                    onChange={(e) => {
                      const v = notices.find(
                        (t) => t.ticker === n.ticker && t.year === Number(e.target.value),
                      )!
                      change(v, v.published)
                    }}
                  >
                    {notices
                      .filter((t) => t.ticker === n.ticker)
                      .map((t) => (
                        <option key={t.year} value={t.year}>
                          {t.year} 年报
                        </option>
                      ))}
                  </select>
                </span>
                <button
                  className="icon"
                  title="复制公开年报链接，不含草稿"
                  aria-label="复制年报链接"
                  onClick={share}
                  disabled={!date}
                >
                  <Link2 />
                </button>
              </>
            )}
          </div>
          {upload ? (
            <DocumentTag name={file!.name} remove={remove} />
          ) : (
            <div className="subject-meta">
              <span>披露于 {n.published}</span>
              {ready && <SourceLink url={data.url}>巨潮资讯网</SourceLink>}
              {data?.profitBridge && (
                <a href="#bridge">
                  利润拆解 <ArrowDown size={13} />
                </a>
              )}
            </div>
          )}
        </div>
        <div className="actions selector-actions">
          {!upload && (
            <label>
              研究截止日
              <input
                type="date"
                value={date}
                min="1990-01-01"
                max={options.today}
                onChange={(e) => change(n, e.target.value)}
              />
            </label>
          )}
          <button className="button" disabled={!ready || busy} onClick={() => show('ask')}>
            <MessageCircleQuestion />
            问年报
          </button>
          {!upload && (
            <button
              className="button primary"
              disabled={!ready || busy}
              onClick={() => launch(compareQuestion)}
            >
              <FilePlus2 />
              创建研究
            </button>
          )}
        </div>
      </div>
      <ErrorLine text={error} />
      {!date && !upload ? (
        <div className="sheet empty">请选择有效的研究截止日。</div>
      ) : !data ? (
        <div className="sheet empty">
          {busy ? (
            <Wait label="正在读取原始报表" />
          ) : (
            <button className="button" onClick={() => verify('', true)}>
              重新读取
            </button>
          )}
        </div>
      ) : !ready ? (
        <section className="sheet empty cutoff">
          <CircleMinus size={30} />
          <h2>{data.state === 'NOT_DISCLOSED' ? '截至该日，年报尚未披露' : '该年度缺少可核验的年报'}</h2>
          <p>
            {n.company}的 {n.year} 年报于 {n.published} 披露。当前截止日为 {date}，不展示未公开的数字。
          </p>
          <button className="button" onClick={() => change(n, n.published)}>
            将截止日改为披露日
          </button>
        </section>
      ) : (
        <>
          <div className="filing-grid">
            <section className="sheet inspector">
              <div className="draft-area">
                <div className="row">
                  <h2>
                    <label htmlFor={upload ? 'uploaded-text' : 'draft'}>待核验文本</label>
                  </h2>
                  <div className="actions">
                    <button
                      className="icon"
                      title="支持哪些写法"
                      aria-label="核验说明"
                      onClick={() => show('help')}
                    >
                      <CircleHelp />
                    </button>
                    {!upload && (
                      <button className="link" disabled={busy} onClick={() => show('samples')}>
                        <BookOpen />
                        载入示例
                        <ChevronDown />
                      </button>
                    )}
                  </div>
                </div>
                <div className="editor">
                  <textarea
                    id={upload ? 'uploaded-text' : 'draft'}
                    ref={input}
                    spellCheck={false}
                    value={draft}
                    maxLength={2000}
                    readOnly={busy}
                    placeholder="粘贴包含营业收入、归母净利润等数字和单位的年报解读"
                    onChange={(e) => changeText(e.target.value)}
                    onKeyDown={(e) => {
                      if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && draft.trim() && !busy) {
                        e.preventDefault()
                        void verify(draft)
                      }
                    }}
                  />
                  <div className="row editor-actions">
                    <small>
                      {exercise && '练习文本 · '}
                      {draft.length.toLocaleString('en-US')} / 2,000
                    </small>
                    <div className="actions">
                      {undo !== undefined ? (
                        <button
                          className="link"
                          disabled={busy}
                          onClick={() => {
                            const previous = undo
                            changeText(previous)
                            void verify(previous)
                          }}
                        >
                          <Undo2 />
                          撤销
                        </button>
                      ) : (
                        <button
                          className="link subdued"
                          disabled={busy || !draft}
                          onClick={() => {
                            changeText('')
                            input.current?.focus()
                          }}
                        >
                          清空
                        </button>
                      )}
                      <button
                        className="button compact primary"
                        disabled={busy || !draft.trim()}
                        onClick={() => verify(draft)}
                      >
                        {busy ? <Loading /> : <ScanText />}
                        {busy ? '正在核验' : '核验数字'}
                      </button>
                    </div>
                  </div>
                </div>
              </div>
              <div className="checks">
                <div className="row">
                  <h2>核验结果</h2>
                  {checks.length > 0 && (
                    <button
                      className="link subdued"
                      disabled={busy}
                      onClick={() =>
                        save(n.ticker + '-' + n.year + '-核验清单.txt', checklist(n, date, data, draft))
                      }
                    >
                      <Download />
                      下载清单
                    </button>
                  )}
                </div>
                {busy ? (
                  <Wait label="正在核对数字与原表" />
                ) : !checks.length ? (
                  <div className="await-draft">
                    <Clipboard size={22} />
                    <p>
                      {draft
                        ? '文本已更改，请重新核验。'
                        : '输入带有指标、数字和单位的句子，逐项查看原表依据。'}
                    </p>
                  </div>
                ) : (
                  <>
                    <div className="row checks-tools">
                      <div className="check-counts" aria-live="polite">
                        {(['MISMATCH', 'MATCH', 'UNVERIFIED'] as const).map((state) => {
                          const count = checks.filter((x) => x.status === state).length
                          return (
                            !!count && (
                              <button
                                key={state}
                                aria-pressed={filter === state}
                                className={state}
                                onClick={() => pick(filter === state ? undefined : state)}
                              >
                                <Badge status={state} />
                                {count} 项{statusNames[state]}
                              </button>
                            )
                          )
                        })}
                      </div>
                      {!!problems.length && (
                        <button className="link" onClick={() => replace(problems)}>
                          <WandSparkles />
                          修正 {problems.length} 处并复核
                        </button>
                      )}
                    </div>
                    <div className="check-grid">
                      <div className="check-line check-head">
                        <span>指标</span>
                        <span>原文</span>
                        <span>年报复算</span>
                        <span>核验</span>
                      </div>
                      {checks
                        .filter((c) => !filter || filter === c.status)
                        .map((c) => {
                          const fact = byKey(data.facts, c.metric, c.quarter)
                          return (
                            <button
                              key={c.start + '-' + c.end}
                              className="check-line"
                              onClick={() => show({ check: c, fact })}
                            >
                              <strong>{titleOf(fact, c)}</strong>
                              <span className={c.status === 'MISMATCH' ? 'struck' : ''}>{c.actual}</span>
                              <strong>{c.expected || '—'}</strong>
                              <span className={'state ' + c.status}>
                                <Badge status={c.status} />
                                {statusNames[c.status]}
                              </span>
                              <ChevronRight className="next" size={15} />
                            </button>
                          )
                        })}
                    </div>
                    <div className="hint with-icon">
                      <Info />
                      点击任意一行查看计算步骤和年报页码。仅核验所列数字。
                    </div>
                  </>
                )}
              </div>
            </section>
            <Overview n={n} data={data} open={(fact) => show({ fact })} all={() => show('all')} />
          </div>
          {data.profitBridge && (
            <BridgeView
              n={n}
              b={data.profitBridge}
              revenue={byKey(data.facts, 'revenue')!}
              launch={upload ? undefined : () => launch(bridgeQuestion)}
            />
          )}
          {modal === 'all' && <FactList v={data} choose={(fact) => show({ fact })} close={close} />}
          {modal === 'ask' && <Ask n={n} date={date} file={file} close={close} />}
          {modal === 'help' && (
            <Dialog title="核验说明" close={close}>
              <div className="stack">
                <p>
                  每句明确写出指标、数字和单位，例如「营业收入 100 亿元，同比增长
                  5%」。同比变动用百分比，比率变动用百分点。
                </p>
                <p>
                  工具按原文小数位舍入。没有可靠比较基数、缺少单位或口径不明时标为待核实。修正只替换有差异且已定位的数字，不会代写原因。
                </p>
                <p>输入完成后可以按 Ctrl 或 ⌘ 加回车核验。</p>
              </div>
            </Dialog>
          )}
          {modal === 'samples' && (
            <Dialog title="载入练习文本" close={close}>
              <div className="stack">
                <p>以下示例会替换当前文本，可通过撤销恢复。</p>
                {['收入与同比方向', '季度、单位与比较列', '毛利率与资产负债率'].map((name, i) => (
                  <button
                    className="sample-choice"
                    key={name}
                    onClick={() => {
                      const value = sample(n, data.facts, i)
                      setUndo(draft)
                      edit(value)
                      drafts.current.delete(n.ticker + n.year)
                      practice(true)
                      close()
                      void verify(value)
                    }}
                  >
                    <strong>{name}</strong>
                    <span>{sample(n, data.facts, i).split('\n')[0]}</span>
                  </button>
                ))}
              </div>
            </Dialog>
          )}
          {typeof modal === 'object' && (
            <Proof {...modal} data={data} apply={(c) => replace([c])} close={close} />
          )}
        </>
      )}
    </>
  )
}
function Badge({ status }: { status: Check['status'] }) {
  const Icon = status === 'MATCH' ? CheckCircle2 : status === 'MISMATCH' ? CircleAlert : CircleMinus
  return <Icon size={15} aria-hidden />
}
