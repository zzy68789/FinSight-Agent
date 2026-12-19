<template>
  <main class="fs-page register-grid">
    <section class="fs-panel register-list" aria-labelledby="library-title">
      <div class="register-filters">
        <div class="fs-row">
          <h1 id="library-title">
            报告库 <span>{{ reports.length }}</span>
          </h1>
          <button class="fs-icon" aria-label="刷新报告" :disabled="loading" @click="loadReports()">
            <RefreshCw :size="17" />
          </button>
        </div>
        <div class="register-switch">
          <button :aria-pressed="scope === 'library'" @click="switchScope('library')">全部报告</button>
          <button :aria-pressed="scope === 'thread'" @click="switchScope('thread')">当前会话</button>
        </div>
        <template v-if="scope === 'library'">
          <form class="register-search" role="search" @submit.prevent="loadReports()">
            <input
              v-model="keyword"
              aria-label="搜索报告"
              type="search"
              placeholder="搜索公司、问题或正文"
              @input="resetIfEmpty"
            />
            <button class="fs-icon" aria-label="执行报告搜索"><Search :size="17" /></button>
          </form>
          <label class="register-check">
            <input v-model="favoriteOnly" type="checkbox" @change="loadReports()" /> 仅看收藏
          </label>
        </template>
        <p v-else class="register-caption">当前选中报告或研究任务的全部版本</p>
      </div>
      <p v-if="error" class="register-empty error" role="alert">{{ error }}</p>
      <p v-else-if="loading" class="register-empty" role="status">正在读取报告…</p>
      <div v-else-if="!reports.length" class="register-empty">
        <template v-if="scope === 'thread'">当前会话还没有报告。</template>
        <template v-else-if="searched || favoriteOnly">
          没有匹配的报告。
          <button class="fs-link" @click="clearFilters">清除筛选</button>
        </template>
        <template v-else>研究通过审查后，报告会自动保存到这里。</template>
      </div>
      <div v-else class="register-items">
        <button
          v-for="item in reports"
          :key="item.id"
          :aria-pressed="item.id === selected?.id"
          class="register-choice"
          @click="select(item)"
        >
          <span class="fs-row">
            <strong>{{ reportTitle(item) }}</strong>
            <Star
              v-if="item.favorite"
              :size="16"
              class="gold"
              fill="currentColor"
              aria-label="已收藏"
            />
          </span>
          <span v-if="question(item)" class="register-question">{{ question(item) }}</span>
          <span class="fs-row register-meta">
            <span>{{ formatDate(item.createdAt) }} · V{{ item.version }}</span>
            <span :class="{ 'record-pass': item.reviewStatus === 'PASS' }">{{
              statusLabel(item.reviewStatus)
            }}</span>
          </span>
        </button>
      </div>
    </section>

    <section
      ref="preview"
      class="fs-panel register-detail run-panel"
      aria-labelledby="preview-title"
      tabindex="-1"
    >
      <header class="register-top">
        <div class="fs-row">
          <h2 id="preview-title">报告预览</h2>
          <RouterLink v-if="selected" class="fs-btn fs-primary" :to="`/reports/${selected.id}`">
            独立研究页 <ArrowUpRight :size="16" />
          </RouterLink>
        </div>
        <div v-if="selected" class="register-actions">
          <button class="fs-link" :disabled="working" @click="favorite">
            <Star
              :size="15"
              :class="{ gold: selected.favorite }"
              :fill="selected.favorite ? 'currentColor' : 'none'"
            />
            {{ selected.favorite ? '已收藏' : '收藏' }}
          </button>
          <button class="fs-link" :disabled="working" @click="copy"><Copy :size="15" />复制</button>
          <button class="fs-link" :disabled="working" @click="index">
            <BookOpen :size="15" />{{ selected.indexedAt ? '更新知识库' : '加入知识库' }}
          </button>
          <span class="register-downloads">
            <Download :size="15" aria-hidden="true" />
            <button
              v-for="(label, format) in formats"
              :key="format"
              class="fs-link"
              :disabled="working"
              @click="download(format)"
            >
              {{ label }}
            </button>
          </span>
          <button class="fs-link delete" :disabled="working" @click="remove">
            <Trash2 :size="15" />删除
          </button>
        </div>
        <p v-if="notice" class="register-confirm" role="status">{{ notice }}</p>
      </header>
      <article
        v-if="selected"
        :key="selected.id"
        class="register-paper report-content report-body"
        @click="openEvidence"
      >
        <div v-html="sections[0]"></div>
        <details v-if="sections[1]">
          <summary>引用、公式与风险明细</summary>
          <div v-html="sections[1]"></div>
        </details>
      </article>
      <div v-else class="register-empty">
        {{ loading ? '正在加载正文…' : '在列表中选择报告，即可查看正文和原始证据。' }}
      </div>
    </section>
  </main>
</template>
<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRouter, useRoute } from 'vue-router'
import {
  ArrowUpRight,
  BookOpen,
  Copy,
  Download,
  RefreshCw,
  Search,
  Star,
  Trash2,
} from 'lucide-vue-next'
import {
  deleteReport,
  exportReport,
  getReport,
  getThreadReports,
  indexReportToKnowledgeBase,
  listReports,
  updateReportFavorite,
} from '../services/api'
import { reportSections, reportTitle } from '../modules/reportMarkdown'
import { formatDate, statusLabel } from '../modules/presentation'
import './research.css'
import './register.css'

const props = defineProps({ threadId: { type: String, required: true }, refreshRevision: Number })
const emit = defineEmits(['thread-change', 'warning', 'removed'])
const router = useRouter()
const route = useRoute()
const formats = { pdf: 'PDF', docx: 'Word', md: 'MD' }
const scope = ref('library')
const thread = ref(props.threadId)
const reports = ref([])
const selected = ref(null)
const loading = ref(false)
const working = ref(false)
const keyword = ref('')
const searched = ref('')
const favoriteOnly = ref(false)
const error = ref('')
const notice = ref('')
const preview = ref(null)
const question = (item) => item.content?.match(/^>\s*本次研究问题[：:]\s*(.+)$/m)?.[1]
const sections = computed(() => reportSections(selected.value?.content, 'library', selected.value?.id))
let latest = 0
let timer

function select(item) {
  selected.value = item
  notice.value = ''
  emit('thread-change', item.threadId)
  if (window.matchMedia('(max-width: 840px)').matches) {
    preview.value?.focus({ preventScroll: true })
    preview.value?.scrollIntoView({ block: 'start' })
  }
}
function switchScope(next) {
  if (next === scope.value) return
  if (next === 'thread') thread.value = selected.value?.threadId || props.threadId
  scope.value = next
  loadReports()
}
function clearFilters() {
  keyword.value = ''
  favoriteOnly.value = false
  loadReports()
}
function resetIfEmpty(event) {
  if (!event.target.value && (searched.value || loading.value)) loadReports()
}

// 浏览器返回报告库时优先恢复刚才查看的版本，仅从当前用户的查询结果里选取。
async function loadReports(preferredId = selected.value?.id) {
  const ticket = ++latest
  loading.value = true
  error.value = ''
  const term = keyword.value.trim()
  try {
    const result =
      scope.value === 'library'
        ? await listReports({ keyword: term, favoriteOnly: favoriteOnly.value })
        : await getThreadReports(thread.value)
    if (ticket !== latest) return
    reports.value = result
    searched.value = term
    const next = result.find((item) => String(item.id) === String(preferredId)) || result[0] || null
    if (next?.id !== selected.value?.id) notice.value = ''
    selected.value = next
  } catch (reason) {
    if (ticket === latest) {
      reports.value = []
      selected.value = null
      error.value = reason.message
    }
  } finally {
    if (ticket === latest) loading.value = false
  }
}

function openEvidence(event) {
  const link = event.target.closest('a.fs-evidence-ref')
  if (!link || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  router.push(link.getAttribute('href'))
}

// 慢请求完成后只更新发起操作的报告，避免覆盖用户刚切换的预览。
async function act(operation) {
  const target = selected.value
  if (working.value || !target) return
  working.value = true
  notice.value = ''
  try {
    const message = await operation(target)
    if (selected.value?.id === target.id && message) {
      notice.value = message
      clearTimeout(timer)
      timer = setTimeout(() => {
        notice.value = ''
      }, 3200)
    }
  } catch (reason) {
    emit('warning', reason.message)
  } finally {
    working.value = false
  }
}
function replaceItem(item) {
  reports.value = reports.value.map((row) => (row.id === item.id ? item : row))
  if (selected.value?.id === item.id) selected.value = item
}
const copy = () =>
  act(async (item) => {
    await navigator.clipboard.writeText(item.content)
    return '已复制 Markdown 原文'
  })
const download = (format) =>
  act(async (item) => {
    const result = await exportReport(item.id, format)
    const link = document.createElement('a')
    link.href = URL.createObjectURL(result.blob)
    link.download = result.filename
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 1000)
    return formats[format] + ' 文件已生成'
  })
const favorite = () =>
  act(async (item) => {
    const updated = await updateReportFavorite(item.id, !item.favorite)
    replaceItem(updated)
    if (loading.value || (!updated.favorite && favoriteOnly.value && scope.value === 'library'))
      await loadReports()
    return updated.favorite ? '已加入收藏' : '已取消收藏'
  })
const index = () =>
  act(async (item) => {
    await indexReportToKnowledgeBase(item.id)
    replaceItem(await getReport(item.id))
    return '已加入个人知识库'
  })
const remove = () =>
  act(async (item) => {
    if (!window.confirm('确定要删除《' + reportTitle(item) + '》第 ' + item.version + ' 版吗？')) return
    await deleteReport(item.id)
    if (selected.value?.id === item.id) selected.value = null
    emit('removed')
  })

watch(
  () => props.threadId,
  () => {
    thread.value = props.threadId
    if (scope.value === 'thread') loadReports()
  },
)
watch(
  () => props.refreshRevision,
  () => loadReports(),
)
onMounted(() => {
  if (typeof route.query.reportId === 'string') {
    loadReports(route.query.reportId).then(() => {
      if (selected.value && String(selected.value.id) === route.query.reportId)
        emit('thread-change', selected.value.threadId)
    })
  } else loadReports()
})
onUnmounted(() => {
  latest++
  clearTimeout(timer)
})
</script>
