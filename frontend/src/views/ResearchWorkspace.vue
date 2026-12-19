<template>
  <main class="fs-page research-shell">
    <ResearchSetup :preset="preset" :loading="busy" @submit="start" />
    <section ref="main" class="fs-panel run-panel" aria-labelledby="run-heading">
      <div class="fs-row output-heading">
        <div>
          <h2 id="run-heading">{{ run.taskId ? '研究任务 #' + run.taskId : '研究结果' }}</h2>
          <p v-if="run.taskId" class="run-sub">
            {{ request.ticker }} · {{ searchModeLabel(request.search_mode) }}
            <template v-if="run.plan"> · {{ run.degraded ? '规则规划' : '模型规划' }}</template>
            <template v-if="run.generationMode === 'filing-comparison'"> · 年报对照模板</template>
            <template v-else-if="run.generationMode === 'template-fallback'"> · 模板撰写</template>
            <template v-else-if="run.generationMode === 'llm'"> · 模型撰写</template>
            <template v-if="run.reused"> · 经复审复用</template>
          </p>
        </div>
        <div class="run-tools" v-if="run.taskId">
          <button class="fs-link" type="button" :disabled="busy || loadingTrace" @click="loadReplay">
            <History :size="15" />回放快照
          </button>
          <RouterLink v-if="run.reportId" class="fs-link" :to="'/reports/' + run.reportId">
            独立研究页<ArrowUpRight :size="15" />
          </RouterLink>
        </div>
      </div>
      <p v-if="error" class="run-issue" role="alert">{{ error }}</p>
      <div v-if="!run.taskId && !busy" class="run-welcome">
        <div class="paper-preview" aria-hidden="true">
          <svg width="173" height="122" viewBox="0 0 173 122" fill="none">
            <path d="M25 103h123" stroke="#BDCDC7" stroke-linecap="round" stroke-width="1.5" />
            <path
              d="M52 103V20a4 4 0 0 1 4-4h46l21 21v66"
              fill="#F2F8F5"
              stroke="#6C9C8A"
              stroke-width="1.5"
            />
            <path
              d="M102 16v17a4 4 0 0 0 4 4h17M65 34h22M65 45h43"
              stroke="#6C9C8A"
              stroke-width="1.5"
              stroke-linecap="round"
            />
            <path d="M70 87V73M85 87V63M100 87V55" stroke="#388571" stroke-width="8" />
            <circle cx="125" cy="82" r="18" fill="#FFF" stroke="#26795F" stroke-width="2" />
            <path
              d="m117 82 6 6 10-12"
              stroke="#26795F"
              stroke-width="2.5"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
        </div>
        <h3>选择证据来源，启动研究</h3>
        <p>执行轨迹会逐步显示取数、计算和审查过程。只有通过引用、合规与自动评测的报告才会进入报告库。</p>
      </div>
      <div v-else-if="!run.taskId" class="run-welcome" role="status">
        <LoaderCircle class="animate-spin" />{{ progress }}
      </div>
      <template v-else>
        <div class="run-tabs" role="group" aria-label="任务详情">
          <button
            v-for="item in tabs"
            :key="item.id"
            :aria-pressed="tab === item.id"
            @click="selectTab(item.id)"
          >
            {{ item.label }} <span v-if="item.count != null">{{ item.count }}</span>
          </button>
        </div>
        <div class="output">
          <div v-if="busy" class="run-live" role="status">
            <LoaderCircle :size="17" class="animate-spin" />{{ agentEventTypeLabel(run.currentStep) }}
          </div>
          <p v-if="run.stopReason" class="run-issue" role="status">
            未生成正式报告。{{ run.stopReason }}
          </p>
          <p v-if="trace" class="run-confirm" role="status">
            已回放 {{ trace.events.length }} 个持久化事件 · {{ trace.turns.length }} 轮 ·
            {{ trace.toolCalls.length }} 次工具调用
          </p>
          <template v-if="tab === 'report'">
            <div
              v-if="run.finalReport && run.reportId"
              class="report-content report-body"
              @click="navigateCitation"
            >
              <article v-html="body"></article>
              <details v-if="appendix">
                <summary>引用、公式与风险明细</summary>
                <div v-html="appendix"></div>
              </details>
            </div>
            <p v-else-if="!run.stopReason" class="run-note">
              正式报告尚未就绪。可在执行轨迹中查看当前进展。
            </p>
          </template>
          <StatusFlow v-else-if="tab === 'trace'" :run="run" :trace="trace" />
          <RunEvidence
            v-else-if="tab === 'evidence'"
            :run="run"
            :selected="source"
            :replay="replayData"
          />
          <ReviewResults v-else-if="tab === 'review'" :run="run" :busy="busy" />
          <AnnualDraft
            v-if="run.reportId && isAnnual && (tab === 'draft' || openedDraft)"
            v-show="tab === 'draft'"
            :key="run.taskId"
            :task-id="run.taskId"
            :report="run.finalReport"
          />
        </div>
      </template>
    </section>
  </main>
</template>

<script setup>
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { History, LoaderCircle, ArrowUpRight } from 'lucide-vue-next'
import { reportSections } from '../modules/reportMarkdown'
import StatusFlow from '../components/StatusFlow.vue'
import ResearchSetup from '../components/research/ResearchSetup.vue'
import AnnualDraft from '../components/research/AnnualDraft.vue'
import RunEvidence from '../components/research/RunEvidence.vue'
import ReviewResults from '../components/research/ReviewResults.vue'
import { useAgentRunProjection } from '../composables/useAgentRunProjection'
import { agentEventTypeLabel } from '../modules/agentEventProjection'
import { searchModeLabel } from '../modules/presentation'
import { getResearchRunTrace, getStockReplay, streamResearchRun, uploadFiles } from '../services/api'
import './research.css'

const props = defineProps({ threadId: { type: String, required: true }, preset: Object })
const emit = defineEmits(['warning', 'completed'])
const { run, reset, accept, replay } = useAgentRunProjection()
const busy = ref(false)
const loadingTrace = ref(false)
const progress = ref('')
const error = ref('')
const main = ref(null)
const tab = ref('report')
const source = ref(0)
const trace = ref(null)
const replayData = ref(null)
const request = ref({})
const lifetime = new AbortController()
const isAnnual = computed(() => request.value.search_mode === 'filing' && !!run.value.finalReport)
const openedDraft = ref(false)
const tabs = computed(() => [
  { id: 'report', label: '研究报告' },
  { id: 'trace', label: '执行轨迹', count: run.value.events.length },
  { id: 'evidence', label: '证据', count: run.value.evidence.length },
  { id: 'review', label: '审查' },
  ...(isAnnual.value && run.value.reportId ? [{ id: 'draft', label: '复核副本' }] : []),
])

const sections = computed(() => reportSections(run.value.finalReport, 'research'))
const body = computed(() => sections.value[0])
const appendix = computed(() => sections.value[1])
function selectTab(id) {
  if (id === 'draft') openedDraft.value = true
  tab.value = id
  source.value = 0
}
async function navigateCitation(event) {
  const link = event.target.closest('a[href^="#source-"]')
  if (!link) return
  event.preventDefault()
  const id = Number(link.hash.slice('#source-'.length))
  if (!Number.isInteger(id) || id < 1 || id > run.value.evidence.length) return
  tab.value = 'evidence'
  source.value = id
  await nextTick()
  document.getElementById('source-' + id)?.focus()
}
async function start(payload, files, uploaded) {
  if (busy.value || loadingTrace.value) return
  const thread = props.threadId
  busy.value = true
  reset()
  openedDraft.value = false
  tab.value = 'trace'
  trace.value = null
  replayData.value = null
  error.value = ''
  request.value = payload
  try {
    await nextTick()
    if (window.innerWidth < 920) main.value?.scrollIntoView({ behavior: 'instant', block: 'start' })
    if (files.length) {
      progress.value = '正在上传研究材料'
      await uploadFiles(files)
      uploaded()
    }
    if (lifetime.signal.aborted) return
    progress.value = '正在创建任务'
    await streamResearchRun(
      payload,
      accept,
      () => {
        if (!run.value.reportId && !run.value.stopReason)
          error.value = '任务未返回正式报告，请在任务记录中确认状态。'
        tab.value = run.value.reportId ? 'report' : 'trace'
        emit('completed')
      },
      (e) => {
        error.value = e.message
      },
      thread,
      lifetime.signal,
    )
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
async function loadReplay() {
  if (!run.value.taskId || busy.value || loadingTrace.value) return
  loadingTrace.value = true
  try {
    const id = run.value.taskId
    const history = await getResearchRunTrace(id)
    if (history.events.length) replay(history.events)
    trace.value = history
    tab.value = 'trace'
    if (run.value.reportId) replayData.value = await getStockReplay(id)
  } catch (e) {
    emit('warning', e.message)
  } finally {
    loadingTrace.value = false
  }
}
onUnmounted(() => lifetime.abort())
</script>
