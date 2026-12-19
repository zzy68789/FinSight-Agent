import { useState } from 'react'
import { ArrowRight, BookOpen, ChevronRight, Download, FileText, FolderOpen } from 'lucide-react'
import type { AnnualFile, Comparison } from '../domain'
import { group } from '../domain'
import { post, save } from '../api'
import {
  DocumentTag,
  ErrorLine,
  Loading,
  Picker,
  SourceLink,
  Wait,
  useAction,
  useLoad,
  useShell,
  validateFiles,
} from '../ui'

const labels = { ADJUSTED: '已追溯调整', SAME: '基数一致', REVIEW: '待核实' }
function citation(file: AnnualFile) {
  return `${file.company} ${file.year} 年报 · 第 ${file.page} 页 · ${file.unit}\n${file.url || '上传原件'}\nSHA-256 ${file.sha256}`
}
function download(c: Comparison) {
  const body = [
    c.current.company,
    citation(c.previous),
    citation(c.current),
    ...c.rows.map((item) =>
      [
        item.name + ' · ' + labels[item.state],
        `上年原报 ${item.original} ${c.previous.unit}，本期比较列 ${item.comparative} ${c.current.unit}，本期金额 ${item.current} ${c.current.unit}`,
        `本期披露同比 ${group(item.reportedRate, '%')}，按上年原报重算 ${group(item.unadjustedRate, '%')}，相差 ${group(item.impact, ' 个百分点')}`,
      ].join('\n'),
    ),
    '仅作研究辅助，不构成投资建议。',
  ]
  save(c.current.ticker + '-两期对照.txt', body.join('\n\n'))
}
export default function ComparisonPage() {
  const { user, login } = useShell()
  const example = useLoad<Comparison>('/filings/reconciliation/example')
  const [local, useLocal] = useState(false)
  const [files, choose] = useState<File[]>([])
  const [pair, set] = useState<Comparison>()
  const [index, select] = useState(0)
  const { busy, error, run, clear } = useAction()
  const data = local ? pair : example.value
  const item = data?.rows[index]
  function switchMode(useFiles: boolean) {
    select(0)
    clear()
    useLocal(useFiles)
  }
  function submit() {
    run(async () => {
      const payload = new FormData()
      for (const file of files) payload.append('files', file)
      set(await post<Comparison>('/filings/document/compare', payload))
      select(0)
    })
  }
  return (
    <div className="page compare-page">
      <div className="page-title">
        <div>
          <h1>两期对照</h1>
          <p>核对上年原报和本年报里的上年比较列，查看基数差异对同比的影响。</p>
        </div>
        <div className="segments">
          <button aria-pressed={!local} disabled={busy} onClick={() => switchMode(false)}>
            <BookOpen />
            公开示例
          </button>
          <button
            disabled={busy}
            aria-pressed={local}
            onClick={() => (user ? switchMode(true) : login(() => switchMode(true)))}
          >
            <FolderOpen />
            上传两份年报
          </button>
        </div>
      </div>
      {local && (
        <section className="sheet padded stack">
          {files.length < 2 && (
            <Picker
              label={files.length ? '再选一份相邻年度的年报' : '选择同一公司相邻两年的年报'}
              multiple
              disabled={busy}
              onChoose={(v) =>
                run(async () => {
                  validateFiles([...files, ...v], 2)
                  choose([...files, ...v])
                })
              }
            />
          )}
          {files.map((f, i) => (
            <DocumentTag
              key={i}
              name={f.name}
              remove={
                busy
                  ? undefined
                  : () => {
                      choose(files.filter((_, j) => j !== i))
                      set(undefined)
                      clear()
                    }
              }
            />
          ))}
          <div className="row">
            <p className="hint">根据报告正文识别主体和年份，上传顺序不限。两份文件均不会写入资料库。</p>
            <button className="button primary" disabled={busy || files.length !== 2} onClick={submit}>
              {busy ? <Loading /> : null}
              {busy ? '正在解析' : '开始对照'}
            </button>
          </div>
        </section>
      )}
      <ErrorLine text={local ? error : example.error} />
      {!local && !data && !example.error && <Wait />}
      {data && item && (
        <>
          <section className="sheet padded comparison">
            <div className="row">
              <h2>
                {data.current.company} · {data.previous.year} 与 {data.current.year} 年报
              </h2>
              <button className="link" onClick={() => download(data)}>
                <Download />
                下载对照
              </button>
            </div>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>指标</th>
                    <th>基数变化</th>
                    <th>披露同比</th>
                    <th>原报基数同比</th>
                    <th>影响（百分点）</th>
                    <th>复算</th>
                  </tr>
                </thead>
                <tbody>
                  {data.rows.map((m, i) => (
                    <tr key={m.id} className={index === i ? 'selected-row' : ''}>
                      <td>
                        <button className="link" aria-pressed={index === i} onClick={() => select(i)}>
                          {m.name}
                        </button>
                      </td>
                      <td>{labels[m.state]}</td>
                      <td>{group(m.reportedRate, '%')}</td>
                      <td>{group(m.unadjustedRate, '%')}</td>
                      <td>
                        <strong>{group(m.impact)}</strong>
                      </td>
                      <td>
                        <button
                          className="icon"
                          aria-label={'查看' + m.name + '复算'}
                          onClick={() => select(i)}
                        >
                          <ChevronRight />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="comparison-detail">
              <h3>{item.name}的上年基数</h3>
              <div className="compare-amounts">
                <div>
                  <small>{data.previous.year} 年报 · 当期值</small>
                  <strong>{group(item.original)}</strong>
                  <span>{data.previous.unit}</span>
                </div>
                <ArrowRight />
                <div>
                  <small>{data.current.year} 年报 · 上年比较列</small>
                  <strong>{group(item.comparative)}</strong>
                  <span>{data.current.unit}</span>
                </div>
                <div>
                  <small>比较列与原报相差</small>
                  <strong>{group(item.deltaYuan)}</strong>
                  <span>元</span>
                </div>
              </div>
              <p>
                {item.state === 'REVIEW' ? (
                  '比较列与上年原件未对齐，不能确认差额原因，暂不重算。'
                ) : (
                  <>
                    同一本期金额{' '}
                    <strong>
                      {group(item.current)} {data.current.unit}
                    </strong>
                    ，分别以上年比较列和上年原报为基数。
                    {item.state === 'ADJUSTED' && '年报列示了调整前金额，已与上年原报对齐。'}两种同比相差{' '}
                    <strong>{group(item.impact, ' 个百分点')}</strong>。
                  </>
                )}
              </p>
              <p className="hint">影响 = 披露同比 − 原报基数同比，按未舍入原值计算。基数非正时不展示同比。</p>
            </div>
          </section>
          <section className="sheet padded stack">
            <h2>两份原件</h2>
            {[data.previous, data.current].map((v) => (
              <div className="doc-meta" key={v.year}>
                <FileText />
                <div>
                  <SourceLink url={v.url}>
                    {v.company} {v.year} 年报 · 第 {v.page} 页
                  </SourceLink>
                  <code className="break">SHA-256 {v.sha256}</code>
                </div>
              </div>
            ))}
          </section>
        </>
      )}
    </div>
  )
}
