import { useState } from 'react'
import {
  ArrowRight,
  BookmarkCheck,
  Calculator,
  ChevronRight,
  FileText,
  MessageCircleQuestion,
  Send,
} from 'lucide-react'
import type { Answer, Check, Fact, Notice, Source, Verification } from '../domain'
import { group, statusNames } from '../domain'
import { Dialog, ErrorLine, Loading, SourceLink, useAction, useShell } from '../ui'
import { post } from '../api'
import { titleOf } from './logic'

export function Sources({ sources, local = false }: { sources: Source[]; local?: boolean }) {
  return (
    <div className="sources">
      {sources.map((s, i) => (
        <div className="source" key={i}>
          <div className="row">
            <h4>{s.name}</h4>
            <SourceLink url={local ? null : s.url}>
              {s.year} 年报 · 第 {s.page} 页
            </SourceLink>
          </div>
          <div className="origin-value">
            {group(s.raw)} <span>{s.unit}</span>
          </div>
          {s.priorRaw != null && (
            <p className="hint">
              上年比较列 {group(s.priorRaw)} {s.unit}
              {s.originalPrior != null ? '（调整前 ' + group(s.originalPrior) + ' ' + s.unit + '）' : ''}
            </p>
          )}
        </div>
      ))}
    </div>
  )
}

export function Proof({
  fact: f,
  check: c,
  data,
  close,
  apply,
}: {
  fact?: Fact
  check?: Check
  data: Verification
  close: () => void
  apply: (c: Check) => void
}) {
  return (
    <Dialog title={titleOf(f, c) + ' · 核验依据'} close={close}>
      <div className="stack">
        {c && (
          <div className="proof-check">
            <div className="row">
              <strong className={c.status}>{statusNames[c.status]}</strong>
              <span>
                {c.actual}{' '}
                {c.expected && (
                  <>
                    <ArrowRight size={14} /> <strong>{c.expected}</strong>
                  </>
                )}
              </span>
            </div>
            <p>{c.reason}</p>
            {c.status === 'MISMATCH' && (
              <button
                className="link"
                onClick={() => {
                  apply(c)
                  close()
                }}
              >
                仅修正这一处 <ChevronRight />
              </button>
            )}
          </div>
        )}
        {f && (
          <>
            <div>
              <h3>
                <Calculator />
                复算口径
              </h3>
              <p>{f.formula}</p>
              <dl className="pairs">
                <dt>本期</dt>
                <dd>{group(f.value, ' ' + f.unit)}</dd>
                <dt>上年同期</dt>
                <dd>{group(f.previous, ' ' + f.unit)}</dd>
                <dt>同比</dt>
                <dd>{group(f.change, ' ' + f.changeUnit)}</dd>
              </dl>
              <p className="hint">
                {f.changeUnit === '%'
                  ? '同比为本期与上期之差除以上期原值，基数非正时不计算。'
                  : '比率变动按本期减上期展示为百分点。'}
                使用原值计算，最后按展示精度舍入。
              </p>
            </div>
            <div>
              <h3>
                <FileText />
                合并报表原始行
              </h3>
              <Sources local={!data.url} sources={f.sources} />
            </div>
          </>
        )}
        {data.sha256 && (
          <details>
            <summary>原件 SHA-256</summary>
            <code className="break">{data.sha256}</code>
          </details>
        )}
      </div>
    </Dialog>
  )
}
export function FactList({
  v,
  choose,
  close,
}: {
  v: Verification
  choose: (f: Fact) => void
  close: () => void
}) {
  const quarters = v.facts.some((f) => f.quarter !== 0)
  const [q, setQ] = useState(0)
  return (
    <Dialog wide title="全部指标" close={close}>
      {quarters && (
        <div className="segments" aria-label="报告期间">
          {['全年', '一季度', '二季度', '三季度', '四季度'].map((x, i) => (
            <button key={x} aria-pressed={i === q} onClick={() => setQ(i)}>
              {x}
            </button>
          ))}
        </div>
      )}
      <div className="table-scroll">
        <table>
          <thead>
            <tr>
              <th>指标</th>
              <th>本期</th>
              <th>上年同期</th>
              <th>同比</th>
              <th>来源</th>
            </tr>
          </thead>
          <tbody>
            {v.facts
              .filter((f) => f.quarter === q)
              .map((f) => (
                <tr key={f.id}>
                  <td>{f.name}</td>
                  <td>{group(f.value, f.unit)}</td>
                  <td>{group(f.previous, f.unit)}</td>
                  <td>{group(f.change, f.changeUnit)}</td>
                  <td>
                    <button className="link" onClick={() => choose(f)}>
                      原表 <ChevronRight />
                    </button>
                  </td>
                </tr>
              ))}
          </tbody>
        </table>
      </div>
      <p className="hint">横线表示缺少可比数据。同比与比率使用未舍入金额复算。</p>
    </Dialog>
  )
}

export function Ask({ n, date, file, close }: { n: Notice; date: string; file?: File; close: () => void }) {
  const { options } = useShell()
  const [question, setQ] = useState('')
  const [answer, set] = useState<Answer>()
  const { busy, error, run, clear } = useAction()
  function send(q: string) {
    setQ(q)
    set(undefined)
    run(async () => {
      if (file) {
        const form = new FormData()
        form.set('file', file)
        form.set('question', q)
        set(await post('/filings/document/ask', form))
      } else set(await post('/filings/ask', { ticker: n.ticker, year: n.year, asOfDate: date, question: q }))
    })
  }
  return (
    <Dialog title={'问年报 · ' + n.company + ' ' + n.year} close={close}>
      <div className="stack">
        <p className="hint">
          {file
            ? '根据这一份上传件的摘要回答，文件和问题不外发。'
            : options.model
              ? '模型可参与问题分类，数字由原表复算。'
              : '本地规则识别问题，数字由原表复算。'}{' '}
          可尝试下列问题。
        </p>
        <div className="examples">
          {[
            '营业收入比上年变化了多少亿元？',
            '归母净利润和经营现金流是否同向变化？',
            file ? '归母净利润同比变化多少？' : '毛利率同比变动了几个百分点？',
          ].map((q) => (
            <button key={q} disabled={busy} onClick={() => send(q)}>
              <MessageCircleQuestion />
              {q}
            </button>
          ))}
        </div>
        <form
          className="inline-form"
          onSubmit={(e) => {
            e.preventDefault()
            send(question.trim())
          }}
        >
          <input
            aria-label="年报问题"
            autoFocus
            value={question}
            onChange={(e) => {
              setQ(e.target.value)
              set(undefined)
              clear()
            }}
            readOnly={busy}
            maxLength={500}
            placeholder="输入关于这份年报的问题"
          />
          <button className="button primary" disabled={busy || !question.trim()}>
            {busy ? <Loading /> : <Send />}提问
          </button>
        </form>
        <ErrorLine text={error} />
        {answer && (
          <div className="answer" aria-live="polite">
            <h3>
              {answer.state === 'ANSWERED' && <BookmarkCheck />}
              {answer.title}
            </h3>
            <p>{answer.explanation}</p>
            {answer.values.length > 0 && (
              <div className="answer-values">
                {answer.values.map((v, i) => (
                  <div key={i}>
                    <div className="row">
                      <span>{v.label}</span>
                      <strong>{v.display}</strong>
                    </div>
                    <small>{v.basis}</small>
                  </div>
                ))}
              </div>
            )}
            <Sources local={!!file} sources={answer.sources} />
            <p className="hint">{answer.routing.reason}</p>
          </div>
        )}
      </div>
    </Dialog>
  )
}
