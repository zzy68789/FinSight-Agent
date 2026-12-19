<template>
  <main id="main" class="filing fs-page" aria-labelledby="filing-title">
    <div v-if="notice" class="filing-head">
      <div>
        <div class="security-line">
          <h1 id="filing-title">
            <label class="name-field"
              >{{ notice.company }}<ChevronDown :size="19" />
              <select
                aria-label="选择公司"
                :value="notice.ticker"
                @change="choose($event.target.value, notice.year)"
              >
                <option v-for="item in issuers" :key="item.ticker" :value="item.ticker">
                  {{ item.company }} · {{ item.ticker }}
                </option>
              </select>
            </label>
          </h1>
          <span class="ticker"
            >{{ notice.ticker }}.{{ notice.ticker.startsWith('6') ? 'SH' : 'SZ' }}</span
          >
          <label class="fs-choice period-choice"
            >{{ notice.year }} 年报<ChevronDown :size="14" />
            <select
              aria-label="选择年报"
              :value="notice.year"
              @change="choose(notice.ticker, Number($event.target.value))"
            >
              <option v-for="item in periods" :key="item.year" :value="item.year">
                {{ item.year }} 年报
              </option>
            </select>
          </label>
          <button
            class="fs-icon period-link"
            :disabled="!cutoff || !result || busy || !!error"
            type="button"
            title="复制年报与截止日链接，不含原稿"
            aria-label="复制年报与截止日链接"
            @click="copyPeriod"
          >
            <Link2 :size="17" />
          </button>
        </div>
        <div class="filing-meta">
          <span>披露于 {{ notice.published }}</span>
          <i></i>
          <a v-if="ready" :href="result.url" target="_blank" rel="noopener noreferrer"
            >巨潮资讯网 <ArrowUpRight :size="13"
          /></a>
          <span v-else>巨潮资讯网</span>
          <template v-if="ready && result.profitBridge">
            <i></i
            ><button type="button" class="fs-link jump-bridge" @click="showBridge">
              利润拆解 <ArrowDown :size="12" />
            </button>
          </template>
        </div>
      </div>
      <div class="filing-tools">
        <label class="date-group">
          <span>研究截止日</span>
          <input
            type="date"
            required
            :value="cutoff"
            aria-label="研究截止日"
            @change="changeDate($event.target.value)"
          />
        </label>
        <button
          type="button"
          class="fs-btn filing-ask-button"
          :disabled="!ready || busy"
          @click="questionDialog.open()"
        >
          <MessageCircleQuestion :size="16" />问年报
        </button>
        <button class="fs-btn fs-primary" type="button" :disabled="!ready || busy" @click="toResearch()">
          <FilePlus2 :size="16" />创建研究
        </button>
      </div>
    </div>

    <div v-if="error" class="filing-failure" role="alert">
      <AlertCircle :size="18" />{{ error }}
      <button v-if="invalidLink" type="button" class="fs-link" @click="init(true)">返回默认年报</button>
      <button v-else type="button" class="fs-link" @click="notice ? run() : init()">重试</button>
    </div>
    <div v-if="ready" class="filing-layout">
      <section class="fs-panel checker">
        <div class="draft">
          <div class="fs-row">
            <h2><label for="draft-input">待核验文本</label></h2>
            <div class="sample">
              <button
                class="fs-icon"
                aria-label="查看支持的句式"
                title="查看支持的句式"
                @click="help.showModal()"
              >
                <CircleHelp :size="16" />
              </button>
              <label class="fs-choice"
                ><BookOpen :size="15" />载入示例<ChevronDown :size="14" />
                <select aria-label="载入示例" value="" @change="chooseSample">
                  <option disabled value="">选择一段练习文本</option>
                  <option value="0">收入口径与方向</option>
                  <option value="1">错期、单位与缺证</option>
                  <option value="2">比率与百分点</option>
                </select>
              </label>
            </div>
          </div>
          <div class="editor">
            <textarea
              id="draft-input"
              ref="editor"
              rows="4"
              maxlength="2000"
              aria-label="待核验文本"
              placeholder="粘贴或输入财报中的数字，如“归母净利润 823.20 亿元，同比下降 4.53%”。"
              :value="text"
              @input="changeText($event.target.value)"
              @keydown.meta.enter.prevent="text.trim() && run()"
              @keydown.ctrl.enter.prevent="text.trim() && run()"
            ></textarea>
            <div class="fs-row">
              <span class="counter"
                ><span v-if="isSample">练习文本 · </span>{{ text.length }} / 2,000</span
              >
              <div class="draft-tools">
                <button class="fs-link secondary" :disabled="!text || busy" @click="clearEditor">
                  清空
                </button>
                <button class="fs-btn fs-primary" :disabled="!text.trim() || busy" @click="run()">
                  <ScanSearch :size="17" />{{ busy ? '核验中…' : '核验数字' }}
                </button>
              </div>
            </div>
          </div>
          <div v-if="message || undo != null" class="fs-row undo-note" role="status">
            <span>{{ message }}</span>
            <button v-if="undo != null" class="fs-link" :disabled="busy" @click="revert">
              <Undo2 :size="14" />撤销
            </button>
          </div>
        </div>
        <section class="check-results" aria-labelledby="checks-title">
          <div class="fs-row results-title">
            <h2 id="checks-title">核验结果</h2>
            <button v-if="checks.length" type="button" class="fs-link secondary" @click="save">
              <Download :size="15" />下载清单
            </button>
          </div>
          <template v-if="checks.length">
            <div class="result-summary">
              <div class="check-totals" aria-live="polite">
                <span v-for="status in Object.keys(counts)" :key="status" :class="status">
                  <component :is="icons[status]" :size="15" />{{ counts[status] }} 项{{
                    statusText[status]
                  }}
                </span>
              </div>
              <button v-if="mismatches.length" class="fs-link" @click="apply()">
                <Wand2 :size="15" />修正 {{ mismatches.length }} 处并复核
              </button>
            </div>
            <div class="check-table">
              <div class="check-head" aria-hidden="true">
                <span>指标</span><span>原文</span><span>年报复算</span><span>核验</span><span></span>
              </div>
              <button
                v-for="(check, index) in checks"
                :key="index"
                type="button"
                class="check-row"
                :class="{ flagged: check.status === 'MISMATCH' }"
                @click="drawer.open(factOf(check), check)"
                aria-description="列顺序为指标、原文、年报复算、核验。按下查看详情"
              >
                <span class="what">{{ labelFor(factOf(check), check) }}</span>
                <span class="before" :title="check.actual">{{ check.actual }}</span>
                <span class="expected">{{ check.expected ?? '—' }}</span>
                <span class="status" :class="check.status"
                  ><component :is="icons[check.status]" :size="15" />{{ statusText[check.status] }}</span
                >
                <ChevronRight class="chevron" :size="16" />
              </button>
            </div>
            <p class="fs-caption">
              <Info :size="14" />点击任意一行查看计算步骤和年报页码。核验仅覆盖所列数字。
            </p>
          </template>
          <div v-else class="check-empty">
            <ListChecks :size="29" />
            <p>
              {{
                busy
                  ? '正在核验…'
                  : text.trim()
                    ? '文本已更改，请重新核验数字。'
                    : '输入一段含指标、金额或增速的文本后核验。'
              }}
            </p>
            <button class="fs-link" @click="loadSample(0)">使用示例文本</button>
          </div>
        </section>
      </section>
      <FilingOverview
        :notice="notice"
        :result="result"
        @list="drawer.showAll()"
        @open="drawer.open($event)"
      />
      <FilingQuestion
        :key="[notice.ticker, notice.year, cutoff].join('-')"
        ref="questionDialog"
        :notice="notice"
        :cutoff="cutoff"
      />
      <FactDrawer
        ref="drawer"
        :notice="notice"
        :result="result"
        @repair="apply([$event])"
        @locate="locate"
      />
    </div>
    <section v-else-if="busy" class="fs-panel blocked" aria-live="polite">正在读取年报…</section>
    <section v-else-if="result && notice" class="fs-panel blocked">
      <CalendarClock :size="35" />
      <h2>{{ result.state === 'NOT_DISCLOSED' ? '截止日尚未披露这份年报' : '暂未收录该公司与年度' }}</h2>
      <p>
        所选截止日为 {{ cutoff }}，年报披露日为 {{ notice.published }}。未使用未来信息或其他期间的数字。
      </p>
      <button
        v-if="result.state === 'NOT_DISCLOSED'"
        class="fs-btn fs-primary"
        @click="changeDate(notice.published)"
      >
        切换到披露日
      </button>
    </section>
    <ProfitBridgePanel
      v-if="ready && result.profitBridge"
      :result="result"
      :year="notice.year"
      :key="notice.ticker + notice.year"
      allow-research
      @research="toResearch(true)"
    />
    <footer class="filing-foot">
      <span>仅作研究辅助，不构成投资建议。</span>
      <span>收录 {{ issuers.length }} 家公司 · {{ notices.length }} 份公开年报</span>
    </footer>
    <dialog ref="help" aria-labelledby="help-title" class="filing-help" @click.self="help.close()">
      <div>
        <header class="fs-row">
          <h2 id="help-title">怎样写更容易核验</h2>
          <button class="fs-icon" aria-label="关闭说明" @click="help.close()"><X :size="20" /></button>
        </header>
        <p>
          每句只写一家公司的同一报告期，换行可分隔句子。支持全年的金额、增速、毛利率和资产负债率。营业收入、归母净利润和经营现金流净额还支持
          Q1 至 Q4 的单季值。
        </p>
        <p>
          用元、千元、万元、百万元或亿元标注金额。同比增速使用
          %，两个比率的差额使用百分点。输入几位小数，就核对到几位。
        </p>
        <p>
          这里按明确的句式和公式核验。预测、因果分析、未说明口径的“净利润”和原表没有的数据，请人工确认。
        </p>
        <p>示例文本用于练习辨错。核验请求只在本服务处理，不调用外部模型，不写入报告库。</p>
        <button class="fs-btn fs-primary" @click="help.close()">知道了</button>
      </div>
    </dialog>
  </main>
</template>
<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  AlertCircle,
  ArrowDown,
  ArrowUpRight,
  BookOpen,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  CheckCircle2,
  CircleHelp,
  CircleAlert,
  Download,
  FilePlus2,
  Info,
  ListChecks,
  Link2,
  MessageCircleQuestion,
  ScanSearch,
  Undo2,
  Wand2,
  X,
} from 'lucide-vue-next'
import { useFilingAudit } from '../composables/useFilingAudit'
import { filingCoordinates, findFact, labelFor, statusText } from '../modules/filing'
import ProfitBridgePanel from '../components/filing/ProfitBridgePanel.vue'
import FilingOverview from '../components/filing/FilingOverview.vue'
import FilingQuestion from '../components/filing/FilingQuestion.vue'
import FactDrawer from '../components/filing/FactDrawer.vue'
import './filing.css'

const emit = defineEmits(['research', 'share', 'period'])
const {
  notices,
  invalidLink,
  notice,
  cutoff,
  text,
  result,
  undo,
  busy,
  error,
  message,
  ready,
  checks,
  mismatches,
  counts,
  isSample,
  init,
  choose,
  changeDate,
  changeText,
  run,
  loadSample,
  apply,
  revert,
  save,
} = useFilingAudit(useRoute().query)
watch(result, (value) => {
  if (!value || !notice.value || !cutoff.value) return
  const isDefault = notice.value === notices.value[0] && cutoff.value === notice.value.published
  emit('period', isDefault ? {} : filingCoordinates(notice.value, cutoff.value))
})
async function copyPeriod() {
  const query = new URLSearchParams(filingCoordinates(notice.value, cutoff.value))
  try {
    await navigator.clipboard.writeText(location.origin + '/?' + query.toString())
    emit('share', '已复制年报与截止日链接，不包含原稿和问答。')
  } catch {
    emit('share', '浏览器未允许复制，请复制地址栏中的链接。')
  }
}
const issuers = computed(() =>
  notices.value.filter((n, i, list) => i === list.findIndex((x) => x.ticker === n.ticker)),
)
const periods = computed(() => notices.value.filter((n) => n.ticker === notice.value?.ticker))
const questionDialog = ref(null)
const drawer = ref(null)
const help = ref(null)
const editor = ref(null)
const icons = { MATCH: CheckCircle2, MISMATCH: CircleAlert, UNVERIFIED: CircleHelp }
const factOf = (c) => findFact(result.value.facts, c.metric, c.quarter)
function chooseSample(event) {
  loadSample(Number(event.target.value))
  event.target.value = ''
}
function clearEditor() {
  changeText('')
  editor.value.focus()
}
function toResearch(bridge = false) {
  emit('research', { ...notice.value, asOfDate: cutoff.value, bridge: bridge === true })
}
function showBridge() {
  const panel = document.getElementById('profit-bridge')
  panel?.focus({ preventScroll: true })
  panel?.scrollIntoView({ block: 'start' })
}
function locate(check) {
  editor.value.focus()
  editor.value.setSelectionRange(check.start, check.end)
  editor.value.scrollIntoView({ block: 'center', behavior: 'instant' })
}
onMounted(init)
</script>
