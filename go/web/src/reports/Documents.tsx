import { useState } from 'react'
import { ArrowUpRight, FileText, Trash2 } from 'lucide-react'
import type { LibraryFile } from '../domain'
import { time } from '../domain'
import { get, post } from '../api'
import { Confirm, ErrorLine, Picker, Wait, useAction, useLoad, useShell, validateFiles } from '../ui'
import '../work.css'

export default function Documents() {
  const { go, toast, options, notices } = useShell()
  const [revision, refresh] = useState(0)
  const { value, error } = useLoad<LibraryFile[]>('/documents', revision)
  const [target, set] = useState<LibraryFile | 'all'>()
  const upload = useAction()
  const add = (files: File[]) =>
    upload.run(async () => {
      validateFiles(files, 5)
      const body = new FormData()
      for (const f of files) body.append('files', f)
      await post('/upload?append=true', body)
      refresh((v) => v + 1)
      toast('资料已索引，重复原件会自动合并')
    })
  return (
    <div className="page">
      <div className="page-title">
        <div>
          <h1>个人资料库</h1>
          <p>这里的材料只用于当前账号的研究。上传核验过的原件不会自动保存在这里。</p>
        </div>
        <button
          className="button primary"
          disabled={!value?.length}
          onClick={() =>
            go(
              { view: 'research' },
              {
                ticker: notices[0].ticker,
                search_mode: 'document',
                as_of_date: options.today,
                filing_year: 0,
                time_horizon: '1Y',
                research_depth: 'standard',
                research_question: '从个人资料中检索营业收入和归母净利润的依据。',
              },
            )
          }
        >
          检索资料 <ArrowUpRight />
        </button>
      </div>
      <div className="work-grid docs-grid">
        <section className="sheet list-sheet">
          <div className="list-filter">
            <h2>已收录 {value?.length || 0} / 24 份</h2>
            <button
              className="link subdued"
              disabled={!value?.length || upload.busy}
              onClick={() => set('all')}
            >
              <Trash2 />
              清空资料
            </button>
          </div>
          {error ? (
            <ErrorLine text={error} />
          ) : !value ? (
            <Wait />
          ) : !value.length ? (
            <div className="empty">
              <FileText size={25} />
              <p>选择有文字层的 PDF，或从报告页面加入归档报告。</p>
            </div>
          ) : (
            value.map((f) => (
              <div className="list-item" key={f.id}>
                <div className="item-main">
                  <h3>{f.name}</h3>
                  <p className="hint">
                    {f.reportId ? '研究报告' : 'PDF · ' + f.pages + ' 页'} · 提取文字{' '}
                    {Math.ceil(f.bytes / 1024)} KiB · {time(f.createdAt)}
                  </p>
                </div>
                <div className="actions">
                  {f.reportId && (
                    <button className="link" onClick={() => go({ view: 'reports', report: f.reportId! })}>
                      原报告
                    </button>
                  )}
                  <button
                    disabled={upload.busy}
                    className="icon"
                    aria-label={'移除 ' + f.name}
                    onClick={() => set(f)}
                  >
                    <Trash2 />
                  </button>
                </div>
              </div>
            ))
          )}
        </section>
        <section className="sheet padded stack">
          <h2>添加研究资料</h2>
          <Picker label="向资料库追加 PDF" multiple onChoose={add} disabled={upload.busy} />
          {upload.busy && <Wait label="正在逐页提取文字" />}
          <ErrorLine text={upload.error} />
          <p className="hint">
            每次最多 5 份，总请求不超过 50 MiB。每份提取前 120 页，资料库总文字上限 16
            MiB。整批解析成功后才保存文字和文件名，不保存原始 PDF。
          </p>
          <p className="hint">
            检索时按证券代码或已识别的公司名筛选，再按页匹配问题。资料入库日期晚于研究截止日时不参与检索。
          </p>
        </section>
      </div>
      {target && (
        <Confirm
          title={target === 'all' ? '清空资料' : '移除资料'}
          detail={`确认移除${target === 'all' ? '全部个人资料' : target.name}？已归档的研究快照和原报告仍会保留。`}
          close={() => set(undefined)}
          confirm={async () => {
            if (target === 'all') await post('/clear')
            else await get('/documents/' + target.id, { method: 'DELETE' })
            refresh((v) => v + 1)
            toast('已更新个人资料库')
          }}
        />
      )}
    </div>
  )
}
