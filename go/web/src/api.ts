const storage = 'finsight.go.session'
export const credential = () => sessionStorage.getItem(storage)
export function setSession(token?: string) {
  if (token) sessionStorage.setItem(storage, token)
  else sessionStorage.removeItem(storage)
}

export class ApiError extends Error {
  readonly status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}
export const message = (e: unknown) => (e instanceof Error ? e.message : '操作未完成，请重试')

// 请求只使用同源相对地址。会话不出现在链接、错误信息和持久本地存储中。
export async function request(path: string, opts: RequestInit = {}) {
  if (!path.startsWith('/') || path.startsWith('//')) throw Error('接口路径不正确')
  const token = credential()
  const headers = new Headers(opts.headers)
  if (token) headers.set('Authorization', 'Bearer ' + token)
  if (typeof opts.body === 'string') headers.set('Content-Type', 'application/json')
  let result: Response
  try {
    result = await fetch('/api' + path, {
      ...opts,
      headers,
      redirect: 'error',
      signal: opts.signal || AbortSignal.timeout(150000),
    })
  } catch (e) {
    if (opts.signal?.aborted) throw e
    throw new ApiError(0, '连接中断，请确认服务可访问后重试')
  }
  if (!result.ok) {
    if (result.status === 401 && token && credential() === token && !path.startsWith('/auth/login')) {
      setSession()
      window.dispatchEvent(new Event('finsight:expired'))
    }
    const payload = await result.json().catch(() => null)
    throw new ApiError(result.status, payload?.message || '请求失败，请重试')
  }
  return result
}
export async function get<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await request(path, options)
  const value = await res.json()
  if (value.code !== 0) throw new ApiError(res.status, value.message || '服务返回异常')
  return value.data as T
}
export const post = <T>(path: string, data: unknown = {}, options: RequestInit = {}) =>
  get<T>(path, { ...options, method: 'POST', body: data instanceof FormData ? data : JSON.stringify(data) })
export function save(name: string, body: string | Blob) {
  const url = URL.createObjectURL(
    typeof body === 'string' ? new Blob(['\uFEFF', body], { type: 'text/plain;charset=utf-8' }) : body,
  )
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}
export async function downloadReport(id: number, ticker: string, format: 'md' | 'pdf' | 'docx') {
  const res = await request(`/reports/${id}/export?format=${format}`)
  save(`FinSight-${ticker}-${id}.${format}`, await res.blob())
}
