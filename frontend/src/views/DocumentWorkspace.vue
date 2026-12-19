<template>
  <main class="fs-page document-workspace">
    <header class="doc-head">
      <div>
        <h1>{{ result ? result.company + ' · ' + result.year + ' 年报' : '上传年报，核对原稿' }}</h1>
        <p v-if="result" class="file-line">
          <FileText :size="16" /> {{ result.ticker }} <span>·</span>
          <span class="file-name" :title="file.name">{{ file.name }}</span>
          <button class="fs-link secondary" @click="clear" :disabled="busy">移除原件</button>
        </p>
        <p v-else>直接从 PDF 读取营业收入、归母净利润和经营现金流净额，对照本年与上年。</p>
      </div>
      <div v-if="result" class="doc-actions">
        <button type="button" class="fs-btn fs-primary" :disabled="busy" @click="questionDialog.open()">
          <MessageCircleQuestion :size="16" />问年报
        </button>
        <a :href="objectUrl + '#page=' + page" target="_blank" rel="noopener noreferrer" class="fs-btn">
          打开原件第 {{ page }} 页 <ExternalLink :size="16" />
        </a>
      </div>
    </header>
    <FilingQuestion
      ref="questionDialog"
      v-if="result"
      :key="result.sha256"
      :file="file"
      :notice="result"
      :object-url="objectUrl"
    />

    <p v-if="error" class="doc-error" role="alert"><AlertCircle :size="18" />{{ error }}</p>
    <div v-if="!result" class="doc-sheet upload-grid">
      <input ref="picker" hidden type="file" accept=".pdf,application/pdf" @change="pick" />
      <div v-if="busy" class="drop-target loading" role="status">
        <FileSearch :size="43" stroke-width="1.4" /><strong>正在查找主要会计数据表…</strong>
        <span class="file-name">{{ file.name }}</span>
        <button class="fs-btn" @click="clear">取消</button>
      </div>
      <button
        v-else
        class="drop-target"
        :class="{ over }"
        @click="picker.click()"
        @dragover.prevent="over = true"
        @dragleave="over = false"
        @drop.prevent="drop"
      >
        <svg class="paper" viewBox="0 0 145 119" fill="none" aria-hidden="true">
          <path d="M11 24L84 10L100 98L26 110Z" fill="#cee5d9" stroke="#aacbbd" />
          <path
            d="M42 4H101L120 23V110H42Z"
            fill="white"
            stroke="#36806b"
            stroke-width="1.6"
            stroke-linejoin="round"
          />
          <path
            d="M101 4V23H120M54 39H105M54 64H106M54 76H106M78 51V88M54 52H106V88H54Z"
            stroke="#88b7a6"
            stroke-width="1.5"
          />
          <path d="M54 25H86" stroke="#16735a" stroke-width="4" />
          <path d="M55 53H105V63H55Z" fill="#d1ebdf" />
          <path d="M88 70H98M88 82H98M60 70H69M60 82H69" stroke="#589681" stroke-width="2" />
          <circle cx="117" cy="90" r="21" fill="#096954" stroke="#f5faf7" stroke-width="4" />
          <path
            d="M117 99V82M110 89L117 82L124 89"
            stroke="#fff"
            stroke-width="2.6"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
        <strong>将年报 PDF 拖到这里</strong>
        <span>单份文件，最大 20 MB</span>
        <span class="fs-btn fs-primary"><Upload :size="16" />选择年报 PDF</span>
      </button>
      <aside>
        <h2>哪些年报能核验？</h2>
        <ul>
          <li>中文年度报告全文，文字可以选中和复制。</li>
          <li>前 24 页内有主要会计数据表，三项金额、上年数据和同比列在同一页。</li>
          <li>金额以元、千元或百万元列示。调整列需要明确标明顺序并能复算同比。</li>
        </ul>
        <div class="sample">
          <p>手边没有年报？可以下载这份原件试试。</p>
          <a
            class="fs-link"
            target="_blank"
            rel="noopener noreferrer"
            href="https://static.cninfo.com.cn/finalpage/2026-03-27/1225036286.PDF"
          >
            青岛啤酒 2025 年年度报告 <ArrowUpRight :size="16" />
          </a>
        </div>
      </aside>
    </div>
    <div v-else class="doc-result">
      <section class="doc-sheet facts">
        <div class="fs-row">
          <h2>主要会计数据</h2>
          <span>单位为亿元</span>
        </div>
        <div class="doc-data-table">
          <table aria-label="年度金额与同比">
            <thead>
              <tr>
                <th scope="col">指标</th>
                <th scope="col">{{ result.year }} 年</th>
                <th scope="col">{{ result.year - 1 }} 年</th>
                <th scope="col">同比</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="fact in result.facts" :key="fact.id">
                <th scope="row">{{ fact.name }}</th>
                <td>
                  <strong>{{ groupNumber(fact.value) }}</strong>
                </td>
                <td>{{ groupNumber(fact.previous) }}</td>
                <td>{{ fact.change === null ? '—' : fact.change + '%' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="adjusted" class="adjustment-note">
          原表列有调整前后两组上年金额。本页同比、问答和拆解均采用调整后金额，展开原表可对照两列。
        </p>
        <p v-if="result.facts.some((f) => f.change === null)" class="base-note">
          上年金额为零或负值的项目不计算同比。
        </p>
        <details :open="initialWide">
          <summary>原表金额 · 第 {{ page }} 页（{{ result.unit }}）</summary>
          <dl>
            <div v-for="source in sources" :key="source.name">
              <dt>{{ source.name }}</dt>
              <dd><span>本年</span> {{ groupNumber(source.raw) }}</dd>
              <dd>
                <span>{{ adjusted ? '上年调整后' : '上年' }}</span> {{ groupNumber(source.priorRaw) }}
              </dd>
              <dd v-if="source.originalPrior != null">
                <span>上年调整前</span> {{ groupNumber(source.originalPrior) }}
              </dd>
            </div>
          </dl>
        </details>
        <details class="digest">
          <summary>查看文件摘要</summary>
          <p>SHA-256</p>
          <code>{{ result.sha256 }}</code>
        </details>
      </section>
      <section class="doc-sheet draft">
        <div class="fs-row">
          <h2><label for="doc-draft">核验原稿</label></h2>
          <button v-if="!draft" class="fs-link" :disabled="busy" @click="sample">
            填入上年金额试错
          </button>
          <button v-else-if="undoText !== null" class="fs-link" :disabled="busy" @click="undo">
            <Undo2 :size="15" />撤销修正
          </button>
        </div>
        <textarea
          ref="editor"
          id="doc-draft"
          v-model="draft"
          :disabled="busy"
          rows="5"
          maxlength="2000"
          placeholder="粘贴原稿，例如「营业收入为 300 亿元，同比增长 5%。」"
          @input="edited"
          @keydown.meta.enter.prevent="verify()"
          @keydown.ctrl.enter.prevent="verify()"
        />
        <div class="fs-row actions">
          <span>{{ draft.length }} / 2000</span>
          <button v-if="diffCount" class="fs-btn fs-primary" :disabled="busy" @click="correct">
            {{ busy ? '正在复核…' : '修正 ' + diffCount + ' 处并复核' }}
          </button>
          <button v-else class="fs-btn fs-primary" :disabled="busy || !draft.trim()" @click="verify()">
            <ScanLine :size="16" />{{ busy ? '正在核验…' : '核验数字' }}
          </button>
        </div>
        <div v-if="checks.length" class="doc-checks">
          <div class="fs-row">
            <h3 aria-live="polite">{{ summary }}</h3>
            <button class="fs-link" :disabled="busy" @click="download">
              <Download :size="15" />下载清单
            </button>
          </div>
          <button
            v-for="(check, i) in checks"
            :key="i"
            :class="['doc-check', check.status]"
            :disabled="busy"
            @click="locate(check)"
          >
            <span class="fs-row">
              <strong>{{ labelFor(findFact(result.facts, check.metric, check.quarter), check) }}</strong>
              <span>{{ statusText[check.status] }}</span>
            </span>
            <span class="compared"
              >{{ check.actual }}
              <template v-if="check.status === 'MISMATCH'">
                <ArrowRight :size="14" /> <b>{{ check.expected }}</b></template
              >
            </span>
            <span class="reason">{{ check.reason }}</span>
          </button>
        </div>
        <p v-else class="doc-tip">
          只核对表中的全年金额、同比和变化方向。按原文小数位四舍五入，缺少单位的数字保留待核实。
        </p>
      </section>
    </div>
    <ProfitBridgePanel
      v-if="result?.profitBridge"
      :result="result"
      :year="result.year"
      :key="result.sha256"
    />
    <footer>
      <ShieldCheck :size="17" />
      <p>
        每次核验会将文件提交到当前服务解析，不调用外部模型，不写入报告库或知识库。{{
          result ? '移除原件、刷新或退出登录后需重新上传。' : ''
        }}
        <br />核验仅说明数字与上传件是否一致，不验证文件真伪或披露日期。仅作研究辅助，不构成投资建议。
      </p>
    </footer>
  </main>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowRef } from 'vue'
import {
  AlertCircle,
  ArrowRight,
  ArrowUpRight,
  Download,
  ExternalLink,
  FileSearch,
  FileText,
  MessageCircleQuestion,
  ScanLine,
  ShieldCheck,
  Undo2,
  Upload,
} from 'lucide-vue-next'
import FilingQuestion from '../components/filing/FilingQuestion.vue'
import ProfitBridgePanel from '../components/filing/ProfitBridgePanel.vue'
import { verifyDocument } from '../services/api'
import {
  checklist,
  downloadChecklist,
  findFact,
  groupNumber,
  labelFor,
  repair,
  statusText,
} from '../modules/filing'

const initialWide = window.matchMedia('(min-width: 981px)').matches
const file = shallowRef(null)
const questionDialog = ref(null)
const picker = ref(null)
const over = ref(false)
const result = shallowRef(null)
const objectUrl = ref('')
const error = ref('')
const draft = ref('')
const verified = ref(null)
const undoText = ref(null)
const busy = ref(false)
const editor = ref(null)
const sources = computed(() => result.value?.facts.map((f) => f.sources[0]) || [])
const adjusted = computed(() => sources.value.some((s) => s.originalPrior != null))
const page = computed(() => sources.value[0]?.page)
const checks = computed(() => (verified.value === draft.value ? result.value?.checks || [] : []))
const diffCount = computed(() => checks.value.filter((c) => c.status === 'MISMATCH').length)
const summary = computed(() =>
  Object.entries(statusText)
    .map(([s, name]) => {
      const count = checks.value.filter((c) => c.status === s).length
      return count ? count + ' 项' + name : ''
    })
    .filter(Boolean)
    .join(' · '),
)
let request

function clear() {
  request?.abort()
  request = null
  if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
  objectUrl.value = ''
  file.value = null
  result.value = null
  draft.value = ''
  verified.value = null
  undoText.value = null
  busy.value = false
  error.value = ''
  over.value = false
}
onBeforeUnmount(clear)
function pick(event) {
  const files = Array.from(event.target.files)
  event.target.value = ''
  if (files.length) select(files)
}
function drop(event) {
  over.value = false
  select(Array.from(event.dataTransfer.files))
}
function select(files) {
  if (files.length !== 1) {
    error.value = '每次请选择一份年报 PDF'
    return
  }
  const current = files[0]
  if (!current.size || !/\.pdf$/i.test(current.name)) {
    error.value = '请选择非空的 PDF 文件'
    return
  }
  if (current.size > 20 * 1024 * 1024) {
    error.value = '单份文件不能超过 20 MB'
    return
  }
  file.value = current
  verify('')
}
function edited() {
  verified.value = null
  undoText.value = null
  error.value = ''
}
function sample() {
  draft.value = result.value.facts.map((f) => f.name + '为 ' + f.previous + ' 亿元。').join('\n')
  edited()
  editor.value?.focus()
}
// 文件与草稿同一次提交；修正成功前保留旧正文。取消、退出或切换文件后忽略旧响应。
async function verify(text = draft.value, action = '') {
  if (busy.value || !file.value || (result.value && !text.trim())) return
  error.value = ''
  busy.value = true
  const active = new AbortController()
  request = active
  try {
    const data = await verifyDocument(file.value, text, active.signal)
    if (request !== active) return
    if (result.value && data.sha256 !== result.value.sha256)
      throw new Error('原件已变化，请移除后重新上传。')
    if (!objectUrl.value)
      objectUrl.value = URL.createObjectURL(file.value.slice(0, file.value.size, 'application/pdf'))
    if (action === 'repair') undoText.value = draft.value
    else if (action === 'undo') undoText.value = null
    result.value = data
    draft.value = text
    verified.value = text
  } catch (e) {
    if (request !== active) return
    error.value = e.message || '上传失败，请重新选择。'
    if (!result.value) file.value = null
  } finally {
    if (request === active) {
      busy.value = false
      request = null
    }
  }
}
function correct() {
  try {
    verify(repair(draft.value, checks.value), 'repair')
  } catch (e) {
    error.value = e.message
  }
}
function undo() {
  if (undoText.value !== null) verify(undoText.value, 'undo')
}
function download() {
  const data = result.value
  downloadChecklist(
    data.company + '-' + data.year + '-上传件核验',
    checklist(data, null, draft.value, data, file.value.name),
  )
}
async function locate(check) {
  await nextTick()
  editor.value.focus()
  editor.value.setSelectionRange(check.start, check.end)
}
</script>

<style scoped src="./document.css"></style>
