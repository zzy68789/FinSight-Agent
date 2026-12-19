<template>
  <div class="fs-shell">
    <header class="fs-header">
      <div class="fs-page fs-top">
        <button class="fs-logo" @click="setWorkspace('filings')" aria-label="FinSight 财报核验首页">
          <img src="/finsight.svg" width="33" height="33" alt="" />FinSight
        </button>
        <nav ref="nav" aria-label="工作区">
          <button
            v-for="tab in workspaceTabs"
            :key="tab.id"
            :aria-label="tab.label"
            :aria-current="activeWorkspace === tab.id ? 'page' : undefined"
            @click="setWorkspace(tab.id)"
          >
            <span class="nav-full">{{ tab.label }}</span><span class="nav-compact">{{ tab.short }}</span>
          </button>
        </nav>
        <div class="user-menu">
          <template v-if="authUser">
            <span :title="authUser.username">{{ authUser.username }}</span>
            <button @click="setWorkspace('settings')" title="设置" aria-label="设置">
              <Settings2 :size="18" />
            </button>
            <button @click="logout" title="退出登录" aria-label="退出登录"><LogOut :size="17" /></button>
          </template>
          <button v-else class="account-btn" :disabled="restoring" @click="account.open()">
            <CircleUserRound :size="17" />登录
          </button>
        </div>
      </div>
    </header>
    <AccountDialog ref="account" @authenticated="authenticated" @cancel="pendingFiling = null" />
    <div v-if="warning" class="fs-toast" role="status">
      <AlertCircle :size="18" />{{ warning
      }}<button class="fs-icon" aria-label="关闭提示" @click="warning = ''"><X :size="17" /></button>
    </div>

    <KeepAlive :key="'filings-' + filingSession">
      <FilingWorkspace
        v-if="activeWorkspace === 'filings'"
        @research="startFiling"
        @share="triggerWarning"
        @period="setPeriod"
      />
    </KeepAlive>
    <KeepAlive :key="authUser?.userId || 'public'">
      <ComparisonWorkspace
        v-if="activeWorkspace === 'reconcile'"
        :logged-in="Boolean(authUser)"
        @login="account.open('reconcile')"
      />
    </KeepAlive>
    <KeepAlive v-if="authUser" :key="authUser.userId">
      <ResearchWorkspace
        v-if="activeWorkspace === 'run'"
        :thread-id="activeThreadId"
        :preset="filingPreset"
        @completed="dataRevision++"
        @warning="triggerWarning"
      />
      <DocumentWorkspace v-else-if="activeWorkspace === 'document'" />
      <TaskWorkspace
        v-else-if="activeWorkspace === 'tasks'"
        :refresh-revision="dataRevision"
        @thread-change="setActiveThread"
      />
      <ReportLibraryWorkspace
        v-else-if="activeWorkspace === 'reports'"
        @removed="dataRevision++"
        :thread-id="activeThreadId"
        :refresh-revision="dataRevision"
        @thread-change="setActiveThread"
        @warning="triggerWarning"
      />
      <AdminWorkspace v-else-if="activeWorkspace === 'admin'" @warning="triggerWarning" />
      <SettingsWorkspace v-else-if="activeWorkspace === 'settings'" />
    </KeepAlive>
  </div>
</template>
<script setup>
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { AlertCircle, CircleUserRound, LogOut, Settings2, X } from 'lucide-vue-next'
import AccountDialog from './components/AccountDialog.vue'
import FilingWorkspace from './views/FilingWorkspace.vue'
import { currentThreadId, getCurrentUser, setAuthToken } from './services/api'
import './shell.css'

const AdminWorkspace = defineAsyncComponent(() => import('./views/AdminWorkspace.vue'))
const ReportLibraryWorkspace = defineAsyncComponent(() => import('./views/ReportLibraryWorkspace.vue'))
const ComparisonWorkspace = defineAsyncComponent(() => import('./views/ComparisonWorkspace.vue'))
const DocumentWorkspace = defineAsyncComponent(() => import('./views/DocumentWorkspace.vue'))
const ResearchWorkspace = defineAsyncComponent(() => import('./views/ResearchWorkspace.vue'))
const SettingsWorkspace = defineAsyncComponent(() => import('./views/SettingsWorkspace.vue'))
const TaskWorkspace = defineAsyncComponent(() => import('./views/TaskWorkspace.vue'))

const route = useRoute()
const router = useRouter()
const warning = ref('')
const account = ref(null)
const nav = ref(null)
const activeWorkspace = ref('filings')
const activeThreadId = ref(currentThreadId)
const dataRevision = ref(0)
const authUser = ref(null)
const restoring = ref(Boolean(localStorage.getItem('finsight_token')))
const pendingFiling = ref(null)
const filingPreset = ref(null)
const filingSession = ref(0)
let publicPeriod = {}
function setPeriod(query) {
  publicPeriod = query
  if (
    activeWorkspace.value === 'filings' &&
    !route.query.tab &&
    route.fullPath !== router.resolve({ path: '/', query }).fullPath
  )
    router.replace({ path: '/', query })
}
let timer
const workspaceTabs = computed(() => {
  const tabs = [
    { id: 'filings', label: '财报核验', short: '核验' },
    { id: 'document', label: '上传年报', short: '上传' },
    { id: 'reconcile', label: '两期对照', short: '对照' },
    { id: 'run', label: '研究工作台', short: '研究' },
    { id: 'tasks', label: '任务记录', short: '任务' },
    { id: 'reports', label: '报告库', short: '报告库' },
  ]
  if (authUser.value?.role === 'ADMIN') tabs.push({ id: 'admin', label: '管理', short: '管理' })
  return tabs
})
function triggerWarning(message) {
  warning.value = message
  clearTimeout(timer)
  timer = setTimeout(() => {
    warning.value = ''
  }, 5000)
}
function setWorkspace(workspace) {
  if (workspace === 'admin' && authUser.value?.role !== 'ADMIN') return
  if (!['filings', 'reconcile'].includes(workspace) && !authUser.value) {
    if (!restoring.value) account.value.open(workspace)
    return
  }
  if (workspace === 'run' && pendingFiling.value) {
    filingPreset.value = pendingFiling.value
    pendingFiling.value = null
    activeThreadId.value = crypto.randomUUID()
  }
  activeWorkspace.value = workspace
  const index = workspaceTabs.value.findIndex((item) => item.id === workspace)
  nav.value?.children[index]?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
  const tab = workspace === 'filings' ? undefined : workspace
  if (route.query.tab !== tab) router.replace({ path: '/', query: tab ? { tab } : publicPeriod })
  window.scrollTo({ top: 0, behavior: 'instant' })
}
function startFiling(preset) {
  pendingFiling.value = preset
  setWorkspace('run')
}
function authenticated(user, target) {
  authUser.value = user
  if (target) setWorkspace(target)
}
function setActiveThread(id) {
  activeThreadId.value = id || currentThreadId
}
function logout() {
  setAuthToken('')
  authUser.value = null
  activeThreadId.value = crypto.randomUUID()
  dataRevision.value = 0
  // 公开工作区也会暂存用户手稿和撤销历史，登出时一并销毁。
  filingSession.value++
  filingPreset.value = null
  pendingFiling.value = null
  setWorkspace('filings')
}
onMounted(async () => {
  if (restoring.value) {
    try {
      authUser.value = await getCurrentUser()
    } catch {
      setAuthToken('')
    } finally {
      restoring.value = false
    }
  }
  if (
    ['reconcile', 'document', 'run', 'reports', 'tasks', 'settings', 'admin'].includes(route.query.tab)
  )
    setWorkspace(route.query.tab)
})
onUnmounted(() => clearTimeout(timer))
</script>
<style>
.report-content {
  color: #334155;
  font-size: 1rem;
  line-height: 1.75;
  font-variant-numeric: tabular-nums;
}

.report-content h1 {
  @apply mb-6 border-b border-slate-200 pb-4 font-display text-3xl font-semibold tracking-tight text-blue-950;
  border-bottom-color: rgba(178, 139, 73, 0.38);
}

.report-content h2 {
  @apply mt-10 mb-4 border-l-4 pl-3 font-display text-xl font-semibold text-blue-900;
  border-left-color: #b28b49;
}

.report-content h3 {
  @apply mt-8 mb-3 text-lg font-semibold text-slate-900;
}

.report-content p {
  @apply mb-5 text-slate-700;
}

.report-content strong {
  @apply font-semibold text-slate-950;
}

.report-content a {
  @apply font-medium text-blue-700 underline decoration-blue-200 underline-offset-4 hover:text-blue-900;
}

.report-content blockquote {
  font-style: normal;
  @apply my-6 rounded-lg border-l-4 bg-blue-50 px-5 py-4 text-slate-700;
  border-left-color: #b28b49;
}

.report-content ul {
  @apply mb-6 ml-6 list-disc space-y-2 text-slate-700;
}

.report-content ol {
  @apply mb-6 ml-6 list-decimal space-y-2 text-slate-700;
}

.report-content table {
  @apply my-8 w-full border-collapse overflow-hidden rounded-lg border border-slate-200 text-left text-sm shadow-sm;
}

.library-paper {
  overflow-wrap: anywhere;
}
.library-paper table {
  display: block;
  max-width: 100%;
  overflow: auto;
}
.library-paper :is(th, td) {
  white-space: nowrap;
}
.report-content thead {
  @apply bg-slate-50;
}

.report-content th {
  @apply border-b border-slate-200 px-4 py-3 font-semibold text-slate-950;
}

.report-content td {
  @apply border-b border-slate-100 px-4 py-3 text-slate-700;
}

.report-content pre {
  @apply my-6 overflow-x-auto rounded-lg bg-slate-950 p-5 text-slate-100 shadow-sm;
  font-family: Menlo, Monaco, 'Courier New', monospace;
  font-size: 0.9em;
}

.report-content code {
  @apply rounded bg-blue-50 px-1.5 py-0.5 text-sm font-medium text-blue-800;
  font-family: theme('fontFamily.mono');
}

.report-content pre code {
  @apply bg-transparent p-0 text-xs text-slate-100;
}

.katex * {
  box-sizing: content-box !important;
}

.katex-display {
  overflow-x: auto;
  overflow-y: hidden;
  padding: 0.5em 0;
  margin: 1em 0 !important;
}

.katex {
  font-size: 1.08em;
  font-family: 'Times New Roman', serif;
}

@media (prefers-reduced-motion: reduce) {
  *,
  *::before,
  *::after {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    scroll-behavior: auto !important;
    transition-duration: 0.01ms !important;
  }
}
</style>
