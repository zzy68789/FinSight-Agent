<template>
  <section class="draft">
    <div class="fs-row">
      <h3>对照冻结快照</h3>
      <button type="button" class="fs-link" :disabled="busy || !changed" @click="restore">
        <RotateCcw :size="14" />还原副本
      </button>
    </div>
    <p>试改下方副本，按原年报模板逐行核对数字、报告期和引用。副本不会写入报告库。</p>
    <div class="trials" aria-label="从原报告载入错例" role="group">
      <span>试一试</span>
      <button
        type="button"
        class="fs-btn"
        v-for="item in examples"
        :key="item.label"
        :disabled="busy || item.value === original"
        @click="loadExample(item.value)"
      >
        {{ item.label }}
      </button>
    </div>
    <label for="annual-editor"
      >报告副本 <small>{{ changed ? '已改动' : '与原报告相同' }}</small></label
    >
    <textarea
      ref="editor"
      id="annual-editor"
      v-model="draft"
      rows="9"
      maxlength="32000"
      spellcheck="false"
      :readonly="busy"
      @input="clearResult"
    />
    <div class="fs-row actions">
      <span role="status" aria-live="polite">
        <template v-if="busy">正在复算…</template>
        <template v-else-if="result">
          <strong v-if="issues.length" class="problem">{{ issues.length }} 处待核对</strong>
          <strong v-else class="match">{{ result.checked }} 项核验一致</strong>
        </template>
        <template v-else>{{ changed ? '改动后需要重新核验' : '仅在本页保留' }}</template>
      </span>
      <button class="fs-btn fs-primary" type="button" :disabled="busy || !draft.trim()" @click="check">
        <ListChecks :size="16" />核验副本
      </button>
    </div>
    <p v-if="error" class="problem" role="alert">{{ error }}</p>
    <article v-for="(item, index) in issues.slice(0, 15)" :key="index">
      <div class="fs-row">
        <b>{{ item.label }}</b>
        <button class="fs-link" type="button" @click="locate(item.line)" v-if="item.line">
          定位第 {{ item.line }} 行<LocateFixed :size="14" />
        </button>
      </div>
      <div class="comparison" v-if="item.actual">
        <span>副本</span>
        <div>
          <template v-for="(token, i) in diffTokens(item.actual, item.expected)" :key="i">
            <mark v-if="token.changed">{{ token.text }}</mark><template v-else>{{
              token.text
            }}</template>
          </template>
        </div>
      </div>
      <div class="comparison correct" v-if="item.expected">
        <span>复算</span>
        <div>
          <template v-for="(token, i) in diffTokens(item.expected, item.actual)" :key="i">
            <mark v-if="token.changed">{{ token.text }}</mark><template v-else>{{
              token.text
            }}</template>
          </template>
        </div>
      </div>
      <button type="button" class="fs-link" v-if="item.line && item.expected" @click="repair(item)">
        <CheckCheck :size="15" />修正该行并复核
      </button>
    </article>
    <p v-if="issues.length > 15">先显示前 15 项。请检查报告结构或还原后重试。</p>
    <p class="hint">
      此处只校验年报模板中的财务事实和引用，不包含风险评分，也不会触发合规发布或自动评测。载入错例会从原报告重新开始。
    </p>
  </section>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { CheckCheck, ListChecks, LocateFixed, RotateCcw } from 'lucide-vue-next'
import { checkAnnualDraft } from '../../services/api'
import { stripReportMarkers } from '../../modules/reportText'

const props = defineProps({
  taskId: { type: [String, Number], required: true },
  report: { type: String, required: true },
})
const original = stripReportMarkers(props.report).replace(/\r\n?/g, '\n')
const draft = ref(original)
const editor = ref(null)
const busy = ref(false)
const result = ref(null)
const error = ref('')
const changed = computed(() => draft.value !== original)
const issues = computed(() => result.value?.issues ?? [])
const controller = new AbortController()
const examples = [
  {
    label: '对调本期与上期',
    value: original.replace(/(\| 营业收入 \| )([^|]+) \| ([^|]+) \|/, '$1$3 | $2 |'),
  },
  { label: '换错证据', value: original.replace(/\[E3\]\[E4\]/, '[E3][E6]') },
  {
    label: '混淆收入口径',
    value: original.replace(
      /营业收入为 ([\d.]+) 亿元，营业总收入为 ([\d.]+) 亿元/,
      '营业收入为 $2 亿元，营业总收入为 $1 亿元',
    ),
  },
]
// 将引用和带符号的金额当成一个词显示，避免上下期互换时整行都被标成错误。
function diffTokens(value, other) {
  const split = /(\[E\d+\]|[+-]?\d+(?:\.\d+)?%?)/g
  const tokens = value.split(split)
  const compare = other.split(split)
  if (tokens.length !== compare.length) return [{ text: value, changed: true }]
  return tokens.map((text, i) => ({ text, changed: compare[i] !== text }))
}
function clearResult() {
  result.value = null
  error.value = ''
}
function restore() {
  draft.value = original
  editor.value.scrollTop = 0
  check()
}
async function check() {
  if (busy.value || !draft.value.trim()) return
  clearResult()
  busy.value = true
  try {
    result.value = await checkAnnualDraft(props.taskId, draft.value, controller.signal)
  } catch (e) {
    if (!controller.signal.aborted) error.value = e.message
  } finally {
    busy.value = false
  }
}
async function loadExample(value) {
  draft.value = value
  await check()
  if (issues.value[0]?.line) locate(issues.value[0].line, false)
}
// 选中真实行位置。按编辑器实际换行高度定位，避免窄屏软换行拉长文本后跳偏。
async function locate(line, focus = true) {
  await nextTick()
  const field = editor.value
  if (!field) return
  const rows = draft.value.split('\n')
  const start = rows.slice(0, line - 1).reduce((n, row) => n + row.length + 1, 0)
  const measure = field.cloneNode(false)
  measure.removeAttribute('id')
  measure.setAttribute('aria-hidden', 'true')
  measure.tabIndex = -1
  measure.style.cssText =
    'position:fixed;visibility:hidden;inset:0;min-height:0;height:0;resize:none;width:' +
    field.clientWidth +
    'px'
  measure.value = draft.value.slice(0, start)
  field.after(measure)
  const top = measure.scrollHeight
  measure.remove()
  if (focus) field.focus({ preventScroll: true })
  field.setSelectionRange(start, start + rows[line - 1].length)
  field.scrollTop = Math.max(0, top - field.clientHeight / 2)
  if (focus) field.scrollIntoView({ block: 'center' })
}
async function repair(item) {
  const rows = draft.value.split('\n')
  if (rows[item.line - 1]?.trim() !== item.actual) return
  rows[item.line - 1] = item.expected
  draft.value = rows.join('\n')
  await check()
  await locate(item.line)
}
onMounted(check)
onUnmounted(() => controller.abort())
</script>

<style scoped>
.draft {
  min-width: 0;
}
.draft h3 {
  font-size: 18px;
  font-weight: 620;
  letter-spacing: -0.3px;
}
.draft p,
.draft small,
.draft .actions > span,
.trials > span {
  font-size: 13px;
  color: #526961;
  line-height: 1.7;
}
.draft p {
  margin-top: 8px;
}
.trials,
.actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 9px;
}
.trials {
  margin: 19px 0 21px;
  padding-bottom: 20px;
  border-bottom: 1px solid var(--fs-edge);
}
.trials button {
  min-height: 35px;
  padding: 6px 12px;
  font-size: 13px;
}
.draft label {
  display: flex;
  justify-content: space-between;
  font-size: 14px;
  font-weight: 600;
}
.draft small {
  font-weight: 400;
}
.draft textarea {
  display: block;
  width: 100%;
  min-height: 170px;
  margin: 9px 0 13px;
  padding: 12px 14px;
  font-size: 13px;
  line-height: 1.8;
  resize: vertical;
  border: 1px solid #ccdcd4;
  border-radius: 8px;
  font-family: var(--fs-mono);
  color: #29423a;
  background: #fafcfb;
  overflow-wrap: anywhere;
}
.draft article {
  margin-top: 16px;
  padding-top: 15px;
  border-top: 1px solid var(--fs-edge);
  font-size: 14px;
}
.draft .problem {
  color: #a43720;
}
.comparison mark {
  color: #842a10;
  background: #ffd6c8;
  font-weight: 650;
  border-radius: 3px;
}
.comparison.correct mark {
  color: #064537;
  background: #b3e8ce;
}
.draft .match,
.correct {
  color: var(--fs-green);
}
.comparison {
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr);
  gap: 8px;
  padding: 10px 12px;
  margin: 8px 0;
  border-radius: 6px;
  background: #fff4f0;
  font-size: 13px;
  line-height: 1.7;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.comparison.correct {
  background: #e9f6ef;
}
.comparison span {
  color: #52635b;
}
.draft .hint {
  margin-top: 20px;
}
@media (max-width: 600px) {
  .draft textarea {
    font-size: 16px;
  }
  .trials {
    gap: 7px;
  }
  .trials > span {
    width: 100%;
  }
  .trials button {
    padding: 6px 9px;
  }
  .draft article .fs-row {
    flex-wrap: wrap;
  }
}
</style>
