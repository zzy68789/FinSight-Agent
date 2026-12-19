<template>
  <main class="fs-page register-grid">
    <section class="fs-panel register-list" aria-labelledby="records-title">
      <div class="register-filters">
        <div class="fs-row">
          <h1 id="records-title">
            任务记录 <span>{{ pagination.total }}</span>
          </h1>
          <button
            class="fs-icon"
            aria-label="刷新任务"
            :disabled="loading"
            @click="load(pagination.page)"
          >
            <RefreshCw :size="17" />
          </button>
        </div>
        <form class="register-search" role="search" @submit.prevent="load(1)">
          <input
            v-model="keyword"
            type="search"
            aria-label="搜索研究问题"
            placeholder="搜索研究问题"
            @input="!$event.target.value && load(1)"
          />
          <button class="fs-icon" aria-label="执行任务搜索"><Search :size="17" /></button>
        </form>
        <select v-model="status" aria-label="任务状态" @change="load(1)">
          <option value="">全部状态</option>
          <option value="RUNNING">运行中</option>
          <option value="COMPLETED">已完成</option>
          <option value="INSUFFICIENT_EVIDENCE">证据不足</option>
          <option value="FAILED">失败</option>
        </select>
      </div>
      <p v-if="error" class="register-empty error" role="alert">{{ error }}</p>
      <p v-else-if="loading" class="register-empty" role="status">正在读取任务…</p>
      <div v-else-if="!items.length" class="register-empty">
        <template v-if="status || keyword"
          >没有匹配的任务。<button class="fs-link" @click="clearFilters">清除筛选</button></template
        >
        <template v-else>在研究工作台启动研究后，会在这里保留执行记录。</template>
      </div>
      <div v-else class="register-items">
        <button
          v-for="task in items"
          :key="task.id"
          :aria-pressed="task.id === current?.id"
          class="register-choice"
          @click="select(task, true)"
        >
          <span class="fs-row register-meta">
            <span>#{{ task.id }} · {{ searchModeLabel(task.searchMode) }}</span>
            <span :class="{ 'record-pass': task.status === 'COMPLETED' }">{{
              statusLabel(task.status)
            }}</span>
          </span>
          <strong class="register-question">{{ task.query }}</strong>
          <span class="register-meta">{{ formatDate(task.updatedAt || task.createdAt) }}</span>
        </button>
      </div>
      <div v-if="pages > 1" class="register-pages fs-row">
        <button
          class="fs-link"
          :disabled="loading || pagination.page <= 1"
          @click="load(pagination.page - 1)"
        >
          上一页
        </button>
        <span>{{ pagination.page }} / {{ pages }}</span>
        <button
          class="fs-link"
          :disabled="loading || pagination.page >= pages"
          @click="load(pagination.page + 1)"
        >
          下一页
        </button>
      </div>
    </section>

    <section
      ref="detail"
      class="fs-panel register-detail run-panel"
      aria-labelledby="record-title"
      tabindex="-1"
    >
      <header class="register-top">
        <div class="fs-row">
          <h2 id="record-title">{{ current ? '研究任务 #' + current.id : '任务详情' }}</h2>
          <RouterLink v-if="reportId" class="fs-btn fs-primary" :to="`/reports/${reportId}`">
            查看报告 <ArrowUpRight :size="16" />
          </RouterLink>
        </div>
        <template v-if="current">
          <p class="register-caption">
            {{ searchModeLabel(current.searchMode) }} · {{ formatDate(current.createdAt) }} 创建 ·
            {{ statusLabel(current.status) }}
          </p>
          <p class="task-query">{{ current.query }}</p>
        </template>
      </header>
      <div v-if="loading || reading" role="status" class="register-empty">正在读取执行记录…</div>
      <div v-else-if="detailError" class="register-empty error" role="alert">{{ detailError }}</div>
      <div v-else-if="!current" class="register-empty">请选择一个任务查看执行过程。</div>
      <div v-else class="register-paper">
        <p v-if="trace?.events?.length" class="register-trace">
          已回放 {{ trace.events.length }} 个持久化事件 · {{ trace.turns.length }} 轮 ·
          {{ trace.toolCalls.length }} 次工具调用
        </p>
        <p v-if="!run.events.length" class="register-caption">还没有执行记录，可稍后刷新。</p>
        <StatusFlow v-else :run="run" :trace="trace" />
        <details class="record-logs" @toggle="readLogs">
          <summary>原始步骤日志</summary>
          <p v-if="logError" class="error" role="alert">{{ logError }}</p>
          <p v-else-if="!entries">正在读取…</p>
          <p v-else-if="!entries.length">没有步骤日志。</p>
          <details v-for="log in entries" :key="log.id">
            <summary>
              {{ agentEventTypeLabel(log.stepName) }} · {{ formatDate(log.createdAt) }} ·
              {{ statusLabel(log.status) }}
            </summary>
            <pre>{{ log.errorMessage || log.outputSnapshot }}</pre>
          </details>
        </details>
      </div>
    </section>
  </main>
</template>
<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { ArrowUpRight, RefreshCw, Search } from 'lucide-vue-next'
import { RouterLink } from 'vue-router'
import { getTaskLogs, getResearchRunTrace, getThreadReports, listTasks } from '../services/api'
import { formatDate, searchModeLabel, statusLabel } from '../modules/presentation'
import { agentEventTypeLabel, replayAgentEvents } from '../modules/agentEventProjection'
import StatusFlow from '../components/StatusFlow.vue'
import './research.css'
import './register.css'

const props = defineProps({ refreshRevision: Number })
const emit = defineEmits(['thread-change'])
const items = ref([])
const current = ref(null)
const detail = ref(null)
const pagination = ref({ page: 1, size: 10, total: 0 })
const pages = computed(() => Math.ceil(pagination.value.total / pagination.value.size))
const status = ref('')
const keyword = ref('')
const loading = ref(false)
const reading = ref(false)
const error = ref('')
const detailError = ref('')
const logError = ref('')
const entries = ref(null)
const trace = ref(null)
const reportId = ref(null)
const run = computed(() =>
  replayAgentEvents(trace.value?.events?.length ? trace.value.events : entries.value || []),
)
let latestList = 0
let latestDetail = 0

function clearFilters() {
  status.value = ''
  keyword.value = ''
  load(1)
}
function resetDetail() {
  latestDetail++
  current.value = null
  entries.value = trace.value = reportId.value = null
  logError.value = detailError.value = ''
  reading.value = false
}

// 每次重查都丢弃旧详情。仅当结果仍含相同任务，才恢复原先的选择。
async function load(page) {
  const ticket = ++latestList
  const selected = current.value?.id
  resetDetail()
  error.value = ''
  loading.value = true
  try {
    const result = await listTasks({
      page,
      size: 10,
      status: status.value,
      keyword: keyword.value.trim(),
    })
    if (ticket !== latestList) return
    const { items: rows, ...info } = result
    items.value = rows || []
    pagination.value = info
    if (items.value.length) select(items.value.find((row) => row.id === selected) || items.value[0])
  } catch (reason) {
    if (ticket === latestList) {
      error.value = reason.message
      items.value = []
      pagination.value = { page: 1, size: 10, total: 0 }
    }
  } finally {
    if (ticket === latestList) loading.value = false
  }
}

// 历史页与实时页面使用同一事件投影。只为当前用户仍保有的报告展示链接。
async function select(task, jump = false) {
  resetDetail()
  const ticket = latestDetail
  current.value = task
  reading.value = true
  if (jump) {
    emit('thread-change', task.threadId)
    if (window.matchMedia('(max-width: 840px)').matches) {
      detail.value?.focus({ preventScroll: true })
      detail.value?.scrollIntoView({ block: 'start' })
    }
  }
  try {
    const [history, reports] = await Promise.all([
      getResearchRunTrace(task.id).catch(() => null),
      task.status === 'COMPLETED' ? getThreadReports(task.threadId).catch(() => []) : [],
    ])
    if (ticket !== latestDetail) return
    reportId.value = reports.find((item) => item.taskId === task.id)?.id
    trace.value = history
    if (!history?.events?.length) {
      const logs = await getTaskLogs(task.id)
      if (ticket === latestDetail) entries.value = logs
    }
  } catch (reason) {
    if (ticket === latestDetail) detailError.value = reason.message
  } finally {
    if (ticket === latestDetail) reading.value = false
  }
}

async function readLogs(event) {
  if (!event.target.open || entries.value || !current.value) return
  const ticket = latestDetail
  logError.value = ''
  try {
    const logs = await getTaskLogs(current.value.id)
    if (ticket === latestDetail) entries.value = logs
  } catch (reason) {
    if (ticket === latestDetail) logError.value = reason.message
  }
}

watch(
  () => props.refreshRevision,
  () => load(1),
)
onMounted(() => load(1))
</script>
