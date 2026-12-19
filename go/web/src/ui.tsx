import { createContext, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { AlertCircle, ArrowUpRight, X, FileText, LoaderCircle, UploadCloud } from 'lucide-react'
import type { Account, Notice, Options, Route, Study } from './domain'
import { get, message } from './api'

interface Shell {
  user: Account | null
  options: Options
  notices: Notice[]
  go: (to: Route, study?: Study) => void
  toast: (text: string) => void
  login: (action?: () => void) => void
}
export const Workspace = createContext<Shell | null>(null)
export function useShell() {
  const ctx = useContext(Workspace)
  if (!ctx) throw Error('缺少工作台上下文')
  return ctx
}

export function useLoad<T>(path: string | null, revision = 0) {
  const key = path + '#' + revision
  const [result, set] = useState<{ key: string; value?: T; error?: string }>()
  useEffect(() => {
    if (!path) return
    const c = new AbortController()
    get<T>(path, { signal: c.signal })
      .then((value) => {
        if (!c.signal.aborted) set({ key, value })
      })
      .catch((e) => {
        if (!c.signal.aborted) set({ key, error: message(e) })
      })
    return () => c.abort()
  }, [key, path])
  return result?.key === key ? result : { key, value: undefined, error: undefined }
}

export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const locked = useRef(false)
  async function run(action: () => Promise<void>) {
    if (locked.current) return
    locked.current = true
    setBusy(true)
    setError('')
    try {
      await action()
    } catch (e) {
      setError(message(e))
    } finally {
      locked.current = false
      setBusy(false)
    }
  }
  return { busy, error, run, clear: () => setError('') }
}

export function ErrorLine({ text }: { text?: string }) {
  if (!text) return null
  return (
    <div role="alert" className="error-line">
      <AlertCircle size={16} />
      {text}
    </div>
  )
}
export function Wait({ label = '加载中' }: { label?: string }) {
  return (
    <div className="skeleton" role="status" aria-label={label}>
      <span />
      {label}
    </div>
  )
}
export function Loading() {
  return <LoaderCircle size={16} className="spin" aria-label="处理中" />
}
export function Dialog({
  title,
  children,
  close,
  wide = false,
}: {
  title: string
  children: ReactNode
  close: () => void
  wide?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const node = ref.current!
    const active = document.activeElement
    node.showModal()
    return () => {
      node.close()
      if (active instanceof HTMLElement && active.isConnected) active.focus({ preventScroll: true })
    }
  }, [])
  return (
    <dialog
      ref={ref}
      aria-label={title}
      className={wide ? 'wide' : ''}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          const box = e.currentTarget.getBoundingClientRect()
          if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom)
            close()
        }
      }}
    >
      <div className="dialog-head">
        <h2>{title}</h2>
        <button type="button" className="icon" aria-label="关闭" onClick={close}>
          <X />
        </button>
      </div>
      <div className="dialog-body">{children}</div>
    </dialog>
  )
}

export function SourceLink({ url, children }: { url?: string | null; children: ReactNode }) {
  if (!url?.startsWith('https://')) return <span>{children}</span>
  return (
    <a className="source-link" href={url} target="_blank" rel="noopener noreferrer">
      {children}
      <ArrowUpRight size={14} />
    </a>
  )
}

export function Picker({
  onChoose,
  multiple = false,
  label,
  disabled = false,
}: {
  onChoose: (files: File[]) => void
  multiple?: boolean
  label: string
  disabled?: boolean
}) {
  const [over, setOver] = useState(false)
  const ref = useRef<HTMLInputElement>(null)
  const send = (files: FileList | null) => {
    setOver(false)
    if (!disabled && files?.length) onChoose(Array.from(files))
  }
  return (
    <div
      className={'picker' + (over ? ' over' : '')}
      onDragOver={(e) => {
        e.preventDefault()
        setOver(true)
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        e.preventDefault()
        send(e.dataTransfer.files)
      }}
    >
      <input
        type="file"
        hidden
        disabled={disabled}
        aria-label={label}
        multiple={multiple}
        accept="application/pdf,.pdf"
        ref={ref}
        onChange={(e) => {
          send(e.target.files)
          e.target.value = ''
        }}
      />
      <button disabled={disabled} className="pick-btn" onClick={() => ref.current?.click()}>
        <UploadCloud size={28} />
        <strong>{label}</strong>
        <span>点击选择或拖入 PDF，单份不超过 20 MiB</span>
      </button>
    </div>
  )
}
export function DocumentTag({ name, remove }: { name: string; remove?: () => void }) {
  return (
    <div className="doc-tag">
      <FileText size={19} />
      <span>{name}</span>
      {remove && (
        <button className="icon" aria-label={'移除 ' + name} onClick={remove}>
          <X size={16} />
        </button>
      )}
    </div>
  )
}
export function validateFiles(files: File[], max: number) {
  if (!files.length || files.length > max) throw Error(`请最多选择 ${max} 份 PDF`)
  if (files.some((f) => f.size > 20 * 1024 * 1024 || !f.size || !f.name.toLowerCase().endsWith('.pdf')))
    throw Error('请选择不超过 20 MiB 的非空 PDF 文件')
  if (files.reduce((acc, f) => acc + f.size, 0) >= 50 * 1024 * 1024) throw Error('总请求需小于 50 MiB')
}

export function Confirm({
  title,
  detail,
  confirm,
  close,
}: {
  title: string
  detail: string
  confirm: () => Promise<void>
  close: () => void
}) {
  const { run, error, busy } = useAction()
  return (
    <Dialog title={title} close={close}>
      <p>{detail}</p>
      <ErrorLine text={error} />
      <div className="actions end">
        <button className="button" onClick={close}>
          取消
        </button>
        <button
          className="button danger"
          disabled={busy}
          onClick={() =>
            run(async () => {
              await confirm()
              close()
            })
          }
        >
          {busy ? <Loading /> : null}确认{title}
        </button>
      </div>
    </Dialog>
  )
}
