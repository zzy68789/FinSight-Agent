import { StrictMode, Suspense, lazy, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { CheckCircle2, CircleUserRound, LogOut, Menu, Settings2, X } from 'lucide-react'
import { credential, get, post, setSession } from './api'
import { labels } from './domain'
import type { Account, Notice, Options, Route, Session, Study, View } from './domain'
import { Dialog, ErrorLine, Loading, Wait, Workspace, useAction, useLoad } from './ui'
import { FilingPage } from './filings/FilingPage'
import './style.css'
import './filings/filings.css'

const ComparisonPage = lazy(() => import('./filings/ComparisonPage'))
const Research = lazy(() => import('./research/Research'))
const Tasks = lazy(() => import('./research/Tasks'))
const Archive = lazy(() => import('./reports/Archive'))
const Documents = lazy(() => import('./reports/Documents'))
const Admin = lazy(() => import('./reports/Admin'))

const views = Object.keys(labels) as View[]
const publicViews: View[] = ['verify', 'compare']
function readRoute(): Route {
  const query = new URLSearchParams(location.search)
  const report = /^\/reports\/([1-9][0-9]*)\/?$/.exec(location.pathname)
  if (report) return { view: 'reports', report: Number(report[1]) }
  const view = query.get('view') as View
  if (view === 'research' && /^[1-9][0-9]*$/.test(query.get('task') || ''))
    return { view, task: Number(query.get('task')) }
  if (views.includes(view) && view !== 'verify') return { view }
  return { view: 'verify', query: location.search }
}
function urlFor(to: Route) {
  if (to.report) return '/reports/' + to.report
  if (to.view === 'verify') return '/' + (to.query || '')
  return '/?view=' + to.view + (to.task ? '&task=' + to.task : '')
}

function AccountDialog({
  registration,
  finish,
  close,
}: {
  registration: boolean
  finish: (s: Session) => void
  close: () => void
}) {
  const [create, setCreate] = useState(false)
  const { busy, run, error, clear } = useAction()
  return (
    <Dialog title={create ? '创建个人账号' : '登录 FinSight'} close={close}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const data = Object.fromEntries(new FormData(e.currentTarget))
          run(async () => {
            const account = await post<Session>(create ? '/auth/register' : '/auth/login', data)
            finish(account)
          })
        }}
      >
        <p className="hint">
          {create
            ? '仅在本服务中创建账号。公开年报可以免登录核验。'
            : '登录后可以核对自己的 PDF，创建研究任务并保存报告。'}
        </p>
        <label>
          用户名
          <input
            required
            name="username"
            autoComplete="username"
            autoFocus
            maxLength={48}
            placeholder={create ? '3 至 48 个字，支持汉字和英文' : '请输入用户名'}
          />
        </label>
        {create && (
          <label>
            邮箱（选填）
            <input type="email" name="email" autoComplete="email" maxLength={254} />
          </label>
        )}
        <label>
          密码
          <input
            required
            name="password"
            type="password"
            autoComplete={create ? 'new-password' : 'current-password'}
            minLength={create ? 8 : 1}
            placeholder={create ? '至少 8 个字符，最多 72 字节' : '请输入密码'}
          />
        </label>
        <ErrorLine text={error} />
        <button className="button primary" disabled={busy} type="submit">
          {busy ? <Loading /> : null}
          {create ? '注册并登录' : '登录'}
        </button>
        {registration ? (
          <button
            type="button"
            className="link"
            disabled={busy}
            onClick={() => {
              clear()
              setCreate(!create)
            }}
          >
            {create ? '已有账号，返回登录' : '没有账号？创建账号'}
          </button>
        ) : (
          <p className="hint">公开注册已关闭，请联系服务管理员开通账号。</p>
        )}
      </form>
    </Dialog>
  )
}

function App() {
  const [route, setRoute] = useState(readRoute)
  const [auth, setAuth] = useState<Account | null>(null)
  const [checking, setChecking] = useState(!!credential())
  const [open, setOpen] = useState(false)
  const [menu, setMenu] = useState(false)
  const [profile, setProfile] = useState(false)
  const [toast, setToast] = useState('')
  const [epoch, refresh] = useState(0)
  const [publicSession, resetDrafts] = useState(0)
  const config = useLoad<Options>('/config', epoch)
  const catalog = useLoad<Notice[]>('/filings', epoch)
  const action = useRef<(() => void) | undefined>(undefined)
  const [preset, setPreset] = useState<{ study: Study; stamp: number }>()
  function login(fn?: () => void) {
    action.current = fn
    setOpen(true)
  }
  function move(target: Route, study?: Study, replace = false) {
    setMenu(false)
    setPreset(study ? { study, stamp: Date.now() } : undefined)
    const url = urlFor(target)
    if (url !== location.pathname + location.search)
      history[replace ? 'replaceState' : 'pushState'](null, '', url)
    setRoute(target)
    window.scrollTo(0, 0)
  }
  function go(target: Route, study?: Study) {
    if (!publicViews.includes(target.view) && !auth) {
      setMenu(false)
      login(() => move(target, study))
      return
    }
    move(target, study)
  }
  function reset() {
    setSession()
    setProfile(false)
    setMenu(false)
    setAuth(null)
    setPreset(undefined)
    resetDrafts((x) => x + 1)
    action.current = undefined
    if (!publicViews.includes(readRoute().view)) move({ view: 'verify' }, undefined, true)
  }
  useEffect(() => {
    let active = true
    if (credential())
      get<Account>('/auth/me')
        .then((data) => {
          if (active) setAuth(data)
        })
        .catch(() => {
          if (active) setSession()
        })
        .finally(() => {
          if (active) setChecking(false)
        })
    const pop = () => {
      setMenu(false)
      setPreset(undefined)
      setRoute(readRoute())
    }
    const expired = () => {
      reset()
      setToast('登录已过期，请重新登录')
    }
    window.addEventListener('popstate', pop)
    window.addEventListener('finsight:expired', expired)
    return () => {
      active = false
      window.removeEventListener('popstate', pop)
      window.removeEventListener('finsight:expired', expired)
    }
  }, [])
  useEffect(() => {
    if (!toast) return
    const id = window.setTimeout(() => setToast(''), 3600)
    return () => clearTimeout(id)
  }, [toast])
  useEffect(() => {
    document.title = labels[route.view] + ' · FinSight'
    if (!checking && !auth && !publicViews.includes(route.view)) login()
  }, [route.view, checking, auth])
  const options = config.value,
    notices = catalog.value
  if (!notices?.length || !options || checking) {
    const error = config.error || catalog.error
    return (
      <div className="container bootstrap">
        {error ? (
          <>
            <ErrorLine text={error} />
            <button className="button" onClick={() => refresh(epoch + 1)}>
              重新连接
            </button>
          </>
        ) : (
          <Wait label="正在读取年报目录" />
        )}
      </div>
    )
  }
  const exit = async () => {
    try {
      await post('/auth/logout')
      reset()
      setToast('已退出登录')
    } catch {
      reset()
      setToast('已清除当前会话，服务器未确认撤销')
    }
  }
  const view = route.view
  const visible = views.filter((v) => v !== 'admin' || auth?.role === 'ADMIN')
  return (
    <Workspace.Provider value={{ notices, options, user: auth, toast: setToast, go, login }}>
      <a className="skip" href="#workspace">
        跳到工作区
      </a>
      <header
        className="mast"
        onKeyDown={(e) => {
          if (e.key === 'Escape') setMenu(false)
        }}
      >
        <div className="container top">
          <button className="brand" onClick={() => go({ view: 'verify' })} aria-label="FinSight 首页">
            <img src="/favicon.svg" alt="" width="34" height="34" />
            FinSight
          </button>
          <nav className={menu ? 'expanded' : ''} aria-label="工作台" id="navigation">
            {visible.map((v) => (
              <a
                key={v}
                href={urlFor({ view: v })}
                aria-current={v === view ? 'page' : undefined}
                onClick={(e) => {
                  if (!e.ctrlKey && !e.metaKey && !e.shiftKey) {
                    e.preventDefault()
                    go({ view: v })
                  }
                }}
              >
                {labels[v]}
              </a>
            ))}
          </nav>
          <div className="account">
            {auth ? (
              <button className="account-button" onClick={() => setProfile(true)}>
                <CircleUserRound />
                <span>{auth.username}</span>
                <Settings2 size={14} />
              </button>
            ) : (
              <button className="account-button" onClick={() => login()}>
                <CircleUserRound />
                登录
              </button>
            )}
            <button
              className="nav-trigger"
              aria-label="工作台菜单"
              aria-controls="navigation"
              aria-expanded={menu}
              onClick={() => setMenu(!menu)}
            >
              {menu ? <X /> : <Menu />}
            </button>
          </div>
        </div>
      </header>
      <main className="container" id="workspace" onClick={() => setMenu(false)}>
        <div hidden={view !== 'verify'}>
          <FilingPage
            key={publicSession}
            query={view === 'verify' ? route.query : undefined}
            active={view === 'verify'}
          />
        </div>
        <Suspense fallback={<Wait />}>
          {view === 'compare' && <ComparisonPage key={publicSession} />}
          {auth ? (
            <div key={auth.userId}>
              {view === 'upload' && <FilingPage upload active />}
              {view === 'research' && (
                <Research key={preset?.stamp || route.task || 0} preset={preset?.study} taskId={route.task} />
              )}
              {view === 'tasks' && <Tasks />}
              {view === 'reports' && <Archive key={route.report || 0} id={route.report} />}
              {view === 'documents' && <Documents />}
              {view === 'admin' && auth.role === 'ADMIN' && <Admin />}
              {view === 'admin' && auth.role !== 'ADMIN' && <ErrorLine text="需要管理员权限" />}
            </div>
          ) : (
            !publicViews.includes(view) && (
              <div className="empty">
                <button className="button" onClick={() => login()}>
                  登录后查看{labels[view]}
                </button>
              </div>
            )
          )}
        </Suspense>
      </main>
      <footer className="container foot">
        <span>仅作研究辅助，不构成投资建议。</span>
        <span>
          {options.model ? '模型辅助选择口径' : '本地规则核验'} · {notices.length} 份公开年报
        </span>
      </footer>
      {open && (
        <AccountDialog
          registration={options.registration}
          close={() => {
            setOpen(false)
            action.current = undefined
            if (!publicViews.includes(view)) move({ view: 'verify' }, undefined, true)
          }}
          finish={(session) => {
            const { token, ...account } = session
            setSession(token)
            setAuth(account)
            setOpen(false)
            setToast('已登录 ' + account.username)
            const pending = action.current
            action.current = undefined
            pending?.()
          }}
        />
      )}
      {profile && auth && (
        <Dialog title="账号与数据来源" close={() => setProfile(false)}>
          <div className="stack">
            <h3>
              {auth.username} · {auth.role === 'ADMIN' ? '管理员' : '个人账号'}
            </h3>
            <dl className="pairs">
              <dt>财务数字</dt>
              <dd>本地十进制复算</dd>
              <dt>问题分类</dt>
              <dd>{options.model ? '兼容模型与本地规则' : '本地规则'}</dd>
              <dt>TuShare 行情</dt>
              <dd>{options.market ? '已配置' : '未启用'}</dd>
              <dt>新闻检索</dt>
              <dd>{options.news ? '已配置' : '未启用'}</dd>
            </dl>
            <p className="hint">
              临时上传的年报不进入资料库。登录状态只保留在当前标签页，有效期最长 24 小时。
            </p>
            <button className="button" onClick={exit}>
              <LogOut />
              退出登录
            </button>
          </div>
        </Dialog>
      )}
      {toast && (
        <div className="toast" role="status">
          <CheckCircle2 />
          {toast}
          <button className="icon" aria-label="关闭提示" onClick={() => setToast('')}>
            <X />
          </button>
        </div>
      )}
    </Workspace.Provider>
  )
}
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
