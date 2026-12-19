<template>
  <dialog
    ref="modal"
    class="fact-drawer"
    aria-labelledby="proof-title"
    @click.self="close"
    @close="reset"
  >
    <div class="proof-body">
      <header class="fs-row">
        <button v-if="back && fact" class="fs-link" @click="showAll">
          <ChevronLeft :size="15" />全部指标
        </button>
        <span v-else>{{ notice.company }} · {{ notice.year }} 年报</span>
        <button class="fs-icon" type="button" aria-label="关闭详情" autofocus @click="close">
          <X :size="20" />
        </button>
      </header>
      <h2 id="proof-title">{{ all ? '全部财报指标' : labelFor(fact, check) }}</h2>
      <template v-if="all">
        <p class="proof-desc">金额以亿元为单位。点击指标核对原表与公式。</p>
        <div class="fact-list">
          <div><span>项目</span><span>本期</span><span>上年同期</span><span></span></div>
          <button
            v-for="item in result.facts.filter((f) => !f.quarter)"
            :key="item.id"
            type="button"
            @click="drill(item)"
          >
            <span>{{ item.name }}</span><b>{{ format(item, 'value') }}</b>
            <span>{{ format(item, 'previous') }}</span><ChevronRight :size="15" />
          </button>
        </div>
      </template>
      <template v-else>
        <div v-if="check" :class="['finding', check.status]">
          <div class="fs-row">
            <b>{{ statusText[check.status] }}</b><small v-if="fact">{{ period }}</small>
          </div>
          <div class="diff">
            <div>
              <label>原文</label><strong>{{ check.actual }}</strong>
            </div>
            <ArrowRight v-if="check.expected" :size="19" />
            <div v-if="check.expected">
              <label>复算</label><strong>{{ check.expected }}</strong>
            </div>
          </div>
          <p>{{ check.reason }}</p>
        </div>
        <div v-if="!fact" class="proof-help">
          <h3>可以这样写</h3>
          <p>
            把公司和年份与所选年报对齐，写清指标和单位。用“归母净利润”指明利润的口径，单季数据使用“第四季度”或“Q4”。
          </p>
          <p>
            金额可以使用元、千元、万元或亿元。金额的同比增速用
            %，比率的差额用百分点。原因、预测和估值未在核验范围内。
          </p>
        </div>
        <template v-if="fact">
          <div v-if="!check" class="standalone-value">
            <span>{{ period }}</span>
            <strong>{{ value(fact, 'value') }}</strong>
            <span v-if="fact.change != null">同比 {{ signedChange }}</span>
          </div>
          <h3>复算过程</h3>
          <div class="formula">
            <p v-if="fact.id === 'cost' && result.unit === '千元'">
              原表以括号表示扣减项，计算成本使用金额绝对值。
            </p>
            <p>{{ fact.formula }}</p>
            <b>{{ formula }}</b>
            <template v-if="fact.change != null">
              <p>
                {{
                  fact.ratio || fact.unit === '%'
                    ? '本期比率 − 上期比率'
                    : '（本期金额 − 上年同期金额）÷ 上年同期金额 × 100%'
                }}
              </p>
              <b>同比 {{ signedChange }}</b>
            </template>
            <p v-else>缺少可比的上年同期数据，未计算同比。</p>
            <small>先按原始精度计算，再四舍五入。表中保留两位小数，核验沿用原文精度。</small>
          </div>
          <h3>原表证据</h3>
          <article v-for="source in fact.sources" :key="source.year + source.name">
            <div class="fs-row">
              <span>{{ source.year }} 年度报告</span>
              <a :href="source.url" class="fs-link" target="_blank" rel="noopener noreferrer">
                PDF 第 {{ source.page }} 页 <ExternalLink :size="14" />
              </a>
            </div>
            <strong>{{ source.name }}</strong>
            <dl>
              <div>
                <dt>{{ fact.quarter ? 'Q' + fact.quarter : '本期' }}</dt>
                <dd>{{ groupNumber(source.raw) }} {{ source.unit }}</dd>
              </div>
              <div v-if="source.priorRaw != null">
                <dt>上期</dt>
                <dd>{{ groupNumber(source.priorRaw) }} {{ source.unit }}</dd>
              </div>
            </dl>
          </article>
          <p class="proof-desc">页码按 PDF 文件顺序计数。部分浏览器打开原件后需手动跳页。</p>
          <details>
            <summary>本期年报校验值 · SHA-256</summary>
            <code>{{ result.sha256 }}</code>
          </details>
        </template>
        <div v-if="check" class="drawer-actions">
          <button type="button" class="fs-btn" @click="act('locate')">定位原文</button>
          <button
            v-if="check.status === 'MISMATCH'"
            type="button"
            class="fs-btn fs-primary"
            @click="act('repair')"
          >
            修正这处并复核
          </button>
        </div>
      </template>
    </div>
  </dialog>
</template>
<script setup>
import { computed, ref } from 'vue'
import { ArrowRight, ChevronLeft, ChevronRight, X, ExternalLink } from 'lucide-vue-next'
import { labelFor, statusText, groupNumber } from '../../modules/filing'
const props = defineProps({ notice: Object, result: Object })
const emit = defineEmits(['repair', 'locate'])
const modal = ref(null)
const fact = ref(null)
const check = ref(null)
const back = ref(false)
const all = ref(true)
const period = computed(
  () => props.notice.year + ' 年' + (fact.value?.quarter ? ' Q' + fact.value.quarter : '全年'),
)
const signedChange = computed(
  () => (Number(fact.value.change) > 0 ? '+' : '') + fact.value.change + fact.value.changeUnit,
)
function format(item, key) {
  return item[key] == null ? '—' : groupNumber(item[key]) + (item.unit === '%' ? '%' : '')
}
function value(item, key) {
  return item[key] == null ? '—' : groupNumber(item[key]) + ' ' + item.unit
}
const formula = computed(() => {
  const item = fact.value
  const [base, other] = item.sources.map((s) => groupNumber(s.raw))
  let input = base + ' ' + item.sources[0].unit
  if (item.id === 'grossMargin') input = `(${base} − ${other}) ÷ ${base} × 100%`
  else if (item.unit === '%') input = `${other} ÷ ${base} × 100%`
  return input + ' ≈ ' + value(item, 'value')
})
function showAll() {
  reset()
  if (!modal.value.open) modal.value.showModal()
  modal.value.scrollTop = 0
}
function reset() {
  fact.value = null
  check.value = null
  all.value = true
  back.value = false
}
function drill(next) {
  fact.value = next
  back.value = true
  all.value = false
  modal.value.scrollTop = 0
}
function open(item, row) {
  fact.value = item
  check.value = row ?? null
  back.value = false
  all.value = false
  modal.value.showModal()
  modal.value.scrollTop = 0
}
function act(action) {
  const row = check.value
  close()
  emit(action, row)
}
function close() {
  modal.value.close()
}
defineExpose({ open, showAll })
</script>
<style scoped>
.fact-drawer {
  inset: 0 0 0 auto;
  height: 100dvh;
  max-height: none;
  width: min(510px, 100%);
  max-width: none;
  background: white;
  border: 0;
  overflow: auto;
  overscroll-behavior: contain;
  color: var(--fs-ink);
  margin: 0;
  padding: 0;
  box-shadow: -14px 0 70px #041e1a24;
}
.proof-body {
  padding: 22px clamp(18px, 4vw, 34px) 42px;
  overflow-wrap: anywhere;
  font-size: 14px;
  line-height: 1.65;
}
header {
  font-size: 13px;
  color: var(--fs-muted);
}
.proof-body h2 {
  font-size: 23px;
  margin: 20px 0;
  letter-spacing: -0.45px;
}
.proof-body h3 {
  font-size: 15px;
  font-weight: 650;
  margin: 27px 0 10px;
}
.finding,
.standalone-value {
  background: #eef7f2;
  border-radius: 10px;
  padding: 18px;
  color: #125a48;
}
.finding.MISMATCH {
  background: #fff4ec;
  color: var(--fs-wrong);
}
.finding.UNVERIFIED {
  background: #f1f3f4;
  color: var(--fs-ink);
}
.diff {
  display: flex;
  gap: 15px;
  align-items: center;
  margin: 12px 0;
}
.diff svg {
  flex-shrink: 0;
  margin-top: 16px;
}
.diff strong,
.diff label,
.standalone-value strong {
  display: block;
}
.diff label {
  font-size: 12px;
}
.diff strong {
  font-size: clamp(16px, 4vw, 20px);
  font-weight: 600;
}
.standalone-value strong {
  font-size: 25px;
}
.formula {
  background: #f5f8f6;
  padding: 17px;
  border-radius: 9px;
}
.formula b {
  font-weight: 600;
  display: block;
  margin: 4px 0 12px;
}
.formula p,
.proof-desc,
.proof-help p,
.formula small,
details {
  color: var(--fs-muted);
  font-size: 13px;
}
.proof-desc,
.proof-help p {
  margin-top: 14px;
}
.formula small {
  display: block;
  font-size: 12px;
  line-height: 1.55;
}
article {
  border: 1px solid var(--fs-edge);
  border-radius: 9px;
  padding: 15px 17px;
  margin-top: 12px;
}
article .fs-row {
  font-size: 12px;
  color: var(--fs-muted);
  margin-bottom: 12px;
}
article strong {
  font-weight: 600;
}
dl > div {
  display: flex;
  justify-content: space-between;
  gap: 15px;
  margin-top: 8px;
}
dl dt {
  color: var(--fs-muted);
}
dl dd {
  font-weight: 550;
  text-align: right;
}
details {
  margin: 17px 0;
}
summary {
  cursor: pointer;
}
code {
  font-size: 12px;
  display: block;
  margin-top: 8px;
}
.drawer-actions {
  margin-top: 24px;
  display: flex;
  gap: 10px;
}
.fact-list {
  margin-top: 20px;
}
.fact-list > div,
.fact-list > button {
  width: 100%;
  display: grid;
  grid-template-columns: minmax(96px, 1.4fr) 1fr 1fr 16px;
  align-items: center;
  gap: 6px;
  text-align: right;
  padding: 13px 3px;
  border-bottom: 1px solid var(--fs-edge);
}
.fact-list > button:hover {
  background: #f2f7f5;
}
.fact-list > div {
  font-size: 12px;
  color: var(--fs-muted);
}
.fact-list span:first-child {
  text-align: left;
}
.fact-list b {
  font-weight: 550;
}
.fact-list svg {
  justify-self: end;
  color: var(--fs-muted);
}
@media (max-width: 420px) {
  .fact-list {
    font-size: 12px;
  }
  .diff {
    gap: 9px;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .fact-drawer[open] {
    animation: reveal 0.2s ease-out;
  }
  @keyframes reveal {
    from {
      opacity: 0;
      transform: translateX(12px);
    }
  }
}
</style>
