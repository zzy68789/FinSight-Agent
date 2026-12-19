<template>
  <main class="comparison fs-page" aria-labelledby="pair-heading">
    <header>
      <div>
        <h1 id="pair-heading">两期年报对照</h1>
        <p>同一年的数字，在下一份年报里有没有变？</p>
      </div>
      <div class="pair-actions">
        <button v-if="uploaded" class="fs-btn" :disabled="busy" @click="load()">
          <RotateCcw :size="16" />返回样例
        </button>
        <button v-if="pair" class="fs-btn" :disabled="busy" @click="save">
          <Download :size="16" />下载对照
        </button>
        <button class="fs-btn fs-primary" :disabled="busy" @click="select">
          <Files :size="16" />{{ uploaded ? '更换文件' : '对照我的年报' }}
        </button>
      </div>
      <input ref="picker" type="file" multiple hidden accept="application/pdf,.pdf" @change="picked" />
    </header>

    <p v-if="error" role="alert" class="pair-error">
      <AlertCircle :size="17" />{{ error }}
      <button v-if="!pair" class="fs-link" @click="load()">重试</button>
    </p>
    <p v-if="busy" class="pair-busy" role="status">
      正在读取两份年报的上年比较数和原披露值…
      <button v-if="pair" class="fs-link" @click="cancel">取消</button>
    </p>

    <template v-if="pair && !busy">
      <div class="pair-panel">
        <div class="pair-title">
          <div>
            <div class="identity">
              <span>{{ uploaded ? '上传原件' : '公开样例' }}</span
              >{{ pair.current.company }} · {{ pair.current.ticker }}
            </div>
            <h2>{{ pair.previous.year }} 年的两次列示</h2>
          </div>
          <p v-if="reviewCount" class="needs-review">
            {{ reviewCount }} 项差异缺少依据，请回到原表复核。
          </p>
          <p v-else-if="adjustedCount">{{ adjustedCount }} 项金额有调整，调整前均与原披露值一致。</p>
          <p v-else>按元换算后，三项上年数据与原披露值一致。</p>
        </div>
        <div class="pair-grid">
          <section aria-label="两份年报的对照结果">
            <div class="compare-head" aria-hidden="true">
              <span>指标</span>
              <span
                >{{ pair.previous.year }} 年报 · 本期<small>{{ pair.previous.unit }}</small></span
              >
              <span
                >{{ pair.current.year }} 年报 · 上期<small>{{ pair.current.unit }}</small></span
              >
              <span>差额<small>元</small></span>
            </div>
            <button
              v-for="row in pair.rows"
              :key="row.id"
              class="compare-row"
              type="button"
              :aria-pressed="id === row.id"
              @click="id = row.id"
              aria-controls="reconciliation-detail"
            >
              <span class="row-label"
                >{{ row.name }}<small :class="row.state">{{ verdicts[row.state] }}</small></span
              >
              <span
                ><small>{{ pair.previous.year }} 年报 · 本期（{{ pair.previous.unit }}）</small
                >{{ groupNumber(row.original) }}</span
              >
              <span
                ><small>{{ pair.current.year }} 年报 · 上期（{{ pair.current.unit }}）</small
                >{{ groupNumber(row.comparative) }}</span
              >
              <span><small>差额（元）</small>{{ signed(row.deltaYuan) }}</span>
              <ChevronRight :size="16" aria-hidden="true" />
            </button>
            <p class="pair-instruction">
              选择一项查看基数变化。差额按后一期年报的上期列减去原披露额，先统一换算成元。
            </p>
          </section>

          <aside v-if="active" id="reconciliation-detail" aria-live="polite">
            <div class="detail-heading"><Calculator :size="19" />{{ active.name }} · 同比复算</div>
            <template v-if="active.impact != null">
              <div class="rate-contrast">
                <div>
                  <span>用原披露数</span><strong>{{ rate(active.unadjustedRate) }}</strong>
                </div>
                <ArrowRight :size="19" />
                <div>
                  <span>用本表上期数</span><strong>{{ rate(active.reportedRate) }}</strong>
                </div>
              </div>
              <div class="rate-impact">相差 {{ signed(active.impact) }} 个百分点</div>
            </template>
            <p v-else class="no-impact">
              {{
                active.state === 'REVIEW'
                  ? '两份文件的数字不能相互印证，不推断差异来源。'
                  : '比较基数非正，未计算两种口径的增速差。'
              }}
            </p>
            <dl>
              <div>
                <dt>{{ pair.current.year }} 年本期</dt>
                <dd>{{ groupNumber(active.current) }} {{ pair.current.unit }}</dd>
              </div>
              <div v-if="active.beforeAdjustment != null">
                <dt>{{ pair.previous.year }} 年调整前</dt>
                <dd>{{ groupNumber(active.beforeAdjustment) }} {{ pair.current.unit }}</dd>
              </div>
              <div>
                <dt>
                  {{ pair.previous.year }} 年{{ active.beforeAdjustment != null ? '调整后' : '比较数' }}
                </dt>
                <dd>{{ groupNumber(active.comparative) }} {{ pair.current.unit }}</dd>
              </div>
            </dl>
            <p>同比 =（本期 − 上期）÷ 上期。两次只换上期基数，均用原始金额计算，差额最后四舍五入。</p>
          </aside>
        </div>
      </div>

      <section class="pair-proofs" aria-labelledby="pair-source">
        <h2 id="pair-source">核对原表</h2>
        <div class="originals">
          <article v-for="(doc, i) in [pair.previous, pair.current]" :key="doc.sha256">
            <div class="paper" aria-hidden="true"><FileText :size="26" stroke-width="1.45" /></div>
            <div class="doc-content">
              <h3>{{ doc.company }} {{ doc.year }} 年年度报告</h3>
              <span>{{ i === 0 ? '读取本期列' : '读取上期比较列' }} · 原表单位为{{ doc.unit }}</span>
              <details>
                <summary>文件摘要</summary>
                <code>{{ doc.sha256 }}</code>
              </details>
            </div>
            <a
              class="fs-link"
              :href="doc.url || urls[i] + '#page=' + doc.page"
              rel="noreferrer noopener"
              target="_blank"
            >
              第 {{ doc.page }} 页 <ArrowUpRight :size="15" />
            </a>
          </article>
        </div>
      </section>
    </template>
    <footer>
      <ShieldCheck :size="17" />
      <div>
        <p>
          可以一次选择同一家公司相邻两年的两份年报全文，每份不超过 20
          MB。上传仅用于本次比对，不加入知识库或报告库。
        </p>
        <p>
          对照结果只解释数字的变化，不判断调整原因、原件真伪或实际披露日。仅作研究辅助，不构成投资建议。
        </p>
      </div>
    </footer>
  </main>
</template>

<script setup>
import { computed, ref, shallowRef, onMounted, onBeforeUnmount } from 'vue'
import {
  AlertCircle,
  ArrowRight,
  ArrowUpRight,
  Calculator,
  ChevronRight,
  Download,
  Files,
  FileText,
  RotateCcw,
  ShieldCheck,
} from 'lucide-vue-next'
import { comparisonExample, compareDocuments } from '../services/api'
import { comparisonText, matchPdf, rate, signed, verdicts } from '../modules/reconciliation'
import { groupNumber, downloadChecklist } from '../modules/filing'

const props = defineProps({ loggedIn: Boolean })
const emit = defineEmits(['login'])
const picker = ref(null)
const busy = ref(false)
const urls = ref([])
const id = ref('revenue')
const pair = shallowRef(null)
const error = ref('')
const uploaded = computed(() => Boolean(pair.value && !pair.value.current.url))
const active = computed(() => pair.value?.rows.find((r) => r.id === id.value))
const adjustedCount = computed(() => pair.value?.rows.filter((r) => r.state === 'ADJUSTED').length)
const reviewCount = computed(() => pair.value?.rows.filter((r) => r.state === 'REVIEW').length)
let task

function select() {
  if (!props.loggedIn) emit('login')
  else picker.value.click()
}

function picked(event) {
  const files = Array.from(event.target.files)
  event.target.value = ''
  if (!files.length) return
  if (files.length !== 2) {
    error.value = '请同时选择同一家公司的两份相邻年度报告。'
    return
  }
  if (files.some((f) => !f.size || f.size > 20 * 1024 * 1024 || !/\.pdf$/i.test(f.name))) {
    error.value = '只接受非空 PDF，每份不超过 20 MB。'
    return
  }
  load(files)
}
function revoke() {
  for (const url of urls.value) URL.revokeObjectURL(url)
  urls.value = []
}
function cancel() {
  task?.abort()
  task = undefined
  busy.value = false
}

// 只有两份文件均解析成功，且能把服务端证据与浏览器原件准确配对，才替换当前结果。
async function load(files) {
  cancel()
  const ctl = new AbortController()
  task = ctl
  busy.value = true
  error.value = ''
  try {
    const result = files
      ? await compareDocuments(files, ctl.signal)
      : await comparisonExample(ctl.signal)
    if (ctl !== task) return
    const docs = files ? await matchPdf(files, result) : []
    if (ctl !== task) return
    const next = docs.map((f) => URL.createObjectURL(f.slice(0, f.size, 'application/pdf')))
    revoke()
    urls.value = next
    pair.value = result
    id.value = 'revenue'
  } catch (e) {
    if (ctl === task)
      error.value =
        (e.message || '未能读取本次文件') + (pair.value ? '。下方仍显示上次成功的对照。' : '')
  } finally {
    if (ctl === task) {
      task = undefined
      busy.value = false
    }
  }
}
function save() {
  const data = pair.value
  downloadChecklist(data.current.company + '-' + data.previous.year + '-两期对照', comparisonText(data))
}
onMounted(() => load())
onBeforeUnmount(() => {
  cancel()
  revoke()
})
</script>
<style scoped src="./comparison.css"></style>
