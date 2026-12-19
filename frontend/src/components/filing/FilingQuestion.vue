<template>
  <dialog
    ref="dialog"
    class="filing-question"
    aria-labelledby="question-title"
    @click.self="close"
    @close="cancel"
  >
    <div class="qa-body">
      <header class="fs-row">
        <span>{{ notice.company }} · {{ notice.ticker }} · {{ notice.year }} 年报</span>
        <button class="fs-icon" type="button" aria-label="关闭年报问答" @click="close">
          <X :size="20" />
        </button>
      </header>
      <h2 id="question-title">问这份年报</h2>
      <p class="qa-note">
        {{
          file
            ? '只读上传件的主要会计数据表，每次提问都会重新解析原件。'
            : '以 ' + cutoff + ' 为截止日，只查当前年报和同表上年数。'
        }}
        “今年”指 {{ notice.year }} 年，利润按归母口径。
      </p>
      <form @submit.prevent="ask()">
        <textarea
          ref="input"
          v-model="question"
          rows="2"
          maxlength="180"
          required
          aria-label="年报问题"
          placeholder="例如，归母净利润和经营现金流变化方向一致吗？"
          @input="resetAnswer"
          @keydown.ctrl.enter.prevent="ask()"
          @keydown.meta.enter.prevent="ask()"
        ></textarea>
        <div class="fs-row qa-controls">
          <span>{{ question.length }} / 180</span>
          <button v-if="busy" type="button" class="fs-btn" @click="cancel">取消</button>
          <button v-else type="submit" class="fs-btn fs-primary" :disabled="!question.trim()">
            <ArrowUp :size="16" />提问
          </button>
        </div>
      </form>
      <p v-if="error" role="alert" class="qa-error">{{ error }}</p>
      <div class="sr-only" role="status">{{ busy ? '正在解析问题' : answer?.title }}</div>
      <div v-if="busy" class="qa-busy"><LoaderCircle :size="19" />正在核对指标和原表…</div>
      <template v-else-if="answer">
        <section class="qa-answer" aria-labelledby="answer-title">
          <div class="fs-row">
            <h3 id="answer-title">{{ answer.title }}</h3>
            <button v-if="answer.values.length" class="fs-link" type="button" @click="copy">
              <Copy :size="14" />{{ copyLabel }}
            </button>
          </div>
          <p>{{ answer.explanation }}</p>
          <dl v-if="answer.values.length">
            <div v-for="v in answer.values" :key="v.label">
              <dt>
                {{ v.label }}<small>{{ v.basis }}</small>
              </dt>
              <dd>{{ v.display }}</dd>
            </div>
          </dl>
        </section>
        <section v-if="answer.sources.length" aria-labelledby="qa-source-title">
          <h3 id="qa-source-title">原表依据</h3>
          <article v-for="row in answer.sources" :key="row.name + row.page">
            <div class="fs-row">
              <b>{{ row.name }}</b>
              <a
                :href="file ? objectUrl + '#page=' + row.page : row.url"
                target="_blank"
                rel="noopener noreferrer"
                class="fs-link"
              >
                第 {{ row.page }} 页 <ArrowUpRight :size="15" />
              </a>
            </div>
            <p>
              本期 {{ groupNumber(row.raw) }} {{ row.unit }}<br />{{
                row.originalPrior != null ? '上期调整后' : '上期'
              }}
              {{ groupNumber(row.priorRaw) }} {{ row.unit }}
              <template v-if="row.originalPrior != null"
                ><br />上期调整前 {{ groupNumber(row.originalPrior) }} {{ row.unit }}</template
              >
            </p>
          </article>
        </section>
        <details class="qa-route">
          <summary>
            {{ methods[answer.routing.mode]
            }}<span v-if="answer.routing.elapsedMs"> · {{ answer.routing.elapsedMs }} ms</span>
          </summary>
          <div v-if="answer.routing.proposed">
            模型选择 {{ intents[answer.routing.proposed] }} · {{ answer.routing.inputTokens }} 入 /
            {{ answer.routing.outputTokens }} 出 Token
          </div>
          <div>最终选择 {{ intents[answer.routing.selected] }}。{{ answer.routing.reason }}。</div>
        </details>
      </template>
      <section v-if="!busy" class="qa-suggestions" aria-labelledby="qa-examples">
        <h3 id="qa-examples">{{ answer ? '再问一个问题' : '试试这些问题' }}</h3>
        <button v-for="example in examples" :key="example" type="button" @click="ask(example)">
          {{ example }} <ArrowUpLeft :size="16" />
        </button>
      </section>
      <footer>
        <ShieldCheck :size="16" />
        <p>
          启用本地模型时，只用提问文本选择指标。数值由程序按原表计算。单次问答不记入报告库。仅作研究辅助，不构成投资建议。
        </p>
      </footer>
    </div>
  </dialog>
</template>
<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { ArrowUp, ArrowUpLeft, ArrowUpRight, Copy, LoaderCircle, ShieldCheck, X } from 'lucide-vue-next'
import { askFiling } from '../../services/api'
import { groupNumber } from '../../modules/filing'

const props = defineProps({
  notice: { type: Object, required: true },
  cutoff: String,
  file: File,
  objectUrl: String,
})
const dialog = ref(null)
const input = ref(null)
const question = ref('')
const answer = ref(null)
const busy = ref(false)
const error = ref('')
const copyLabel = ref('复制结果')
let pending
const methods = {
  GUARD: '范围检查',
  LOCAL_QWEN: '本机 Qwen3 · 1.7B',
  CHECKED: '本机 Qwen3 · 口径校正',
  RULE: '明确指标识别',
  FALLBACK: '本机模型不可用，已改用规则',
}
const intents = {
  INCOME: '营业收入',
  PROFIT: '归母净利润',
  CASH: '经营现金流净额',
  NET_MARGIN: '归母净利率',
  GROSS_MARGIN: '毛利率',
  LEVERAGE: '资产负债率',
  CASH_QUALITY: '利润与现金流对照',
  PROFIT_DRIVERS: '利润变动拆解',
  DUAL_REVENUE: '两种收入口径',
  NO_ANSWER: '不作答',
}
const examples = computed(() => [
  '每卖出一百元，真正赚到几块？',
  '利润和经营现金流的变化方向一致吗？',
  '如果维持上年净利率，今年能赚多少？',
  props.file ? '营业收入比去年多了多少亿元？' : '营业总收入和营业收入差多少？',
])

function open() {
  dialog.value.showModal()
  dialog.value.scrollTop = 0
  input.value.focus({ preventScroll: true })
}
function close() {
  dialog.value.close()
}
function cancel() {
  pending?.abort()
  pending = undefined
  busy.value = false
}
function resetAnswer() {
  cancel()
  error.value = ''
  answer.value = null
  copyLabel.value = '复制结果'
}

// 关闭、切换年报、编辑输入或发出新问题时，旧响应都不允许更新答复。
async function ask(example) {
  if (example) question.value = example
  const text = question.value.trim()
  if (!text || busy.value) return
  resetAnswer()
  const request = new AbortController()
  pending = request
  busy.value = true
  dialog.value.scrollTop = 0
  try {
    const { ticker, year } = props.notice
    const result = await askFiling(
      { ticker, year, asOfDate: props.cutoff, question: text },
      props.file,
      request.signal,
    )
    if (pending === request) answer.value = result
  } catch (e) {
    if (pending === request) error.value = e.message || '本次核验失败，请稍后再试'
  } finally {
    if (pending === request) {
      pending = undefined
      busy.value = false
    }
  }
}

async function copy() {
  const current = answer.value
  const lines = [
    props.notice.company + ' ' + props.notice.year + ' 年报 · ' + current.title,
    current.explanation,
    ...(current.sources.some((row) => row.originalPrior != null)
      ? ['上期以本年报调整后金额计算。']
      : []),
    ...current.values.map((v) => v.label + ' ' + v.display + '（' + v.basis + '）'),
    ...current.sources.map((s) => s.name + ' · 第 ' + s.page + ' 页' + (props.file ? '' : ' ' + s.url)),
    '仅作研究辅助，不构成投资建议。',
  ]
  try {
    await navigator.clipboard.writeText(lines.join('\n'))
    if (answer.value === current) copyLabel.value = '已复制'
  } catch {
    if (answer.value === current) error.value = '浏览器不允许复制，请选中内容手动复制'
  }
}

onBeforeUnmount(cancel)
defineExpose({ open })
</script>

<style scoped>
.filing-question {
  inset: 0 0 0 auto;
  margin: 0;
  padding: 0;
  width: min(532px, 100%);
  max-width: none;
  height: 100dvh;
  max-height: none;
  background: #fff;
  color: var(--fs-ink);
  border: 0;
  overflow: auto;
  overscroll-behavior: contain;
  box-shadow: -14px 0 70px #041e1a24;
}
.qa-body {
  padding: 22px clamp(18px, 4vw, 32px) 40px;
  min-height: 100%;
  line-height: 1.65;
  font-size: 14px;
  overflow-wrap: anywhere;
}
header,
footer,
.qa-note,
.qa-controls,
.qa-busy,
article p,
.qa-route,
dt small {
  color: var(--fs-muted);
}
.qa-body h2 {
  font-size: 24px;
  line-height: 1.4;
  margin: 18px 0 7px;
  font-weight: 650;
  letter-spacing: -0.5px;
}
.qa-body h3 {
  font-size: 16px;
  font-weight: 650;
  line-height: 1.55;
}
.qa-body form {
  margin: 18px 0;
  border: 1px solid #b6c8bf;
  border-radius: 10px;
  overflow: hidden;
}
.qa-body form:focus-within {
  border-color: var(--fs-green);
  box-shadow: 0 0 0 3px #0c675314;
}
.qa-body textarea {
  width: 100%;
  display: block;
  resize: vertical;
  padding: 12px 14px 4px;
  font-size: 16px;
  min-height: 75px;
  border: 0;
  outline: none;
}
.qa-controls {
  padding: 4px 9px 9px 14px;
  font-family: var(--fs-numeric);
  font-size: 13px;
}
.qa-controls button {
  min-height: 34px;
}
.qa-error {
  color: var(--fs-wrong);
}
.qa-busy,
.qa-body footer {
  display: flex;
  align-items: start;
  gap: 9px;
}
.qa-busy svg,
.qa-body footer svg {
  flex: none;
  margin-top: 2px;
}
.qa-body section {
  margin: 22px 0 0;
}
.qa-body .qa-answer {
  background: #eff7f3;
  padding: 15px 17px;
  border-radius: 10px;
}
.qa-answer .fs-link,
.qa-body a {
  flex: none;
  gap: 4px;
  font-size: 13px;
}
.qa-answer p {
  font-size: 13px;
  margin: 5px 0 0;
  color: #47615a;
}
dl {
  margin: 14px 0 0;
}
dl > div {
  border-top: 1px solid #d5e5de;
  display: flex;
  gap: 10px;
  align-items: center;
  justify-content: space-between;
  padding: 9px 0;
  flex-wrap: wrap;
}
dl > div:last-child {
  padding-bottom: 0;
}
dt small {
  display: block;
  font-size: 12px;
  color: #536962;
}
dd {
  font: 600 16px/1.5 var(--fs-numeric);
  font-variant-numeric: tabular-nums;
  color: #075842;
}
article {
  margin-top: 10px;
  border-bottom: 1px solid var(--fs-edge);
  padding-bottom: 12px;
}
article p {
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
.qa-route {
  margin-top: 18px;
  font-size: 13px;
}
.qa-route summary {
  cursor: pointer;
  min-height: 32px;
  color: var(--fs-green);
  font-weight: 550;
}
.qa-suggestions button {
  width: 100%;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  text-align: left;
  background: none;
  padding: 12px 0;
  color: var(--fs-green);
  border-bottom: 1px solid var(--fs-edge);
}
.qa-suggestions button:hover {
  text-decoration: underline;
  text-underline-offset: 4px;
}
.qa-suggestions svg {
  flex: none;
}
.qa-body footer {
  font-size: 13px;
  margin-top: 28px;
}
@media (prefers-reduced-motion: no-preference) {
  .qa-busy svg {
    animation: spin 1s linear infinite;
  }
  .filing-question[open] {
    animation: enter 0.18s ease-out;
  }
  @keyframes enter {
    from {
      transform: translateX(12px);
      opacity: 0;
    }
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
}
</style>
