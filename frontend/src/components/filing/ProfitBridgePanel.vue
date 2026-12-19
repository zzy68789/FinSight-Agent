<template>
  <section
    v-if="bridge"
    id="profit-bridge"
    class="bridge fs-panel"
    tabindex="-1"
    aria-labelledby="bridge-title"
  >
    <div class="bridge-header">
      <div>
        <h2 id="bridge-title">归母净利润变动拆解</h2>
        <p>{{ year - 1 }} 至 {{ year }} 年 · 合并报表 · 金额单位为亿元</p>
      </div>
      <div class="bridge-toggle" role="group" aria-label="选择替换顺序">
        <button type="button" :aria-pressed="incomeFirst" @click="incomeFirst = true">先换收入</button>
        <button type="button" :aria-pressed="!incomeFirst" @click="incomeFirst = false">
          先换净利率
        </button>
      </div>
    </div>
    <div class="bridge-grid">
      <div class="bridge-start">
        <p>归母净利润变动额</p>
        <strong>{{ signed(bridge.difference) }}<small> 亿元</small></strong>
        <div class="bridge-span">
          {{ groupNumber(bridge.previous) }} <ArrowRight :size="16" /> {{ groupNumber(bridge.current) }}
        </div>
        <button v-if="allowResearch" type="button" class="fs-link" @click="$emit('research')">
          生成拆解报告 <ArrowUpRight :size="14" />
        </button>
      </div>
      <div class="bridge-plot" role="group" aria-label="分项变动额" aria-live="polite">
        <div v-for="step of stages" :key="step.label" class="impact-row">
          <span>{{ step.label }}</span>
          <div aria-hidden="true" class="axis">
            <div
              class="bar"
              :class="{ minus: Number(step.amount) < 0 }"
              :style="{ width: barWidth(step.amount) }"
            ></div>
          </div>
          <b>{{ signed(step.amount) }}</b>
        </div>
        <div class="scale" aria-hidden="true"><span>减少</span><span>0</span><span>增加</span></div>
        <p v-if="Number(path.rounding) !== 0">
          分项独立四舍五入，展示尾差 {{ signed(path.rounding) }} 亿元。
        </p>
      </div>
      <div class="bridge-how">
        <h3>如果只替换{{ incomeFirst ? '营业收入' : '归母净利率' }}</h3>
        <p>
          用{{ incomeFirst ? '本期' : '上期' }}营业收入
          {{ groupNumber(incomeFirst ? revenue.value : revenue.previous) }} 亿元， 乘以{{
            incomeFirst ? '上期' : '本期'
          }}归母净利率 {{ incomeFirst ? bridge.priorRate : bridge.currentRate }}%， 得到假设利润
          <b>{{ groupNumber(path.intermediate) }} 亿元</b>。再替换另一项，回到本期利润。
        </p>
        <details>
          <summary>查看原值与计算口径</summary>
          <dl>
            <div v-for="f in [revenue, profit]" :key="f.id">
              <dt>{{ f.name }} · 上期 → 本期</dt>
              <dd>
                {{ groupNumber(f.sources[0].priorRaw) }} → {{ groupNumber(f.sources[0].raw) }}
                {{ f.sources[0].unit }} · 第 {{ f.sources[0].page }} 页
              </dd>
            </div>
          </dl>
          <p>归母净利率等于归母净利润除以营业收入。中间值由原表金额直接计算到分，图中只展示两位小数。</p>
        </details>
      </div>
    </div>
    <p class="bridge-note">
      <Info
        :size="15"
      />两项同时变化时，交互项计入后替换的一项。切换顺序会重新分配这部分差额，总变动不变。算术拆解不能证明经营原因。
    </p>
  </section>
</template>
<script setup>
import { ref, computed } from 'vue'
import { ArrowRight, ArrowUpRight, Info } from 'lucide-vue-next'
import { findFact, groupNumber } from '../../modules/filing'

const props = defineProps({
  result: { type: Object, required: true },
  year: { type: Number, required: true },
  allowResearch: Boolean,
})
defineEmits(['research'])
const bridge = computed(() => props.result.profitBridge)
const revenue = computed(() => findFact(props.result.facts, 'revenue'))
const profit = computed(() => findFact(props.result.facts, 'profit'))
const incomeFirst = ref(true)
const path = computed(() => (incomeFirst.value ? bridge.value.incomeFirst : bridge.value.marginFirst))
// 金额与尾差完全由后端给出，浏览器只计算相对于两条路径共享坐标轴的长度。
const extent = computed(() =>
  Math.max(
    0.01,
    ...[bridge.value.incomeFirst, bridge.value.marginFirst].flatMap((item) => [
      Math.abs(Number(item.incomeEffect)),
      Math.abs(Number(item.marginEffect)),
    ]),
  ),
)
const stages = computed(() => [
  { label: '收入项', amount: path.value.incomeEffect },
  { label: '净利率项', amount: path.value.marginEffect },
])
function signed(amount) {
  return (Number(amount) > 0 ? '+' : '') + groupNumber(amount)
}
function barWidth(amount) {
  return (Math.abs(Number(amount)) / extent.value) * 48 + '%'
}
</script>
<style scoped>
.bridge {
  margin-top: 22px;
  padding: 27px 30px;
  scroll-margin-top: 110px;
  min-width: 0;
  color: var(--fs-ink);
  font-variant-numeric: tabular-nums;
}
.bridge:focus {
  outline: none;
}
.bridge:focus-visible {
  outline: 2px solid var(--fs-green);
  outline-offset: 2px;
}
.bridge-header,
.bridge-span,
.bridge-note,
.bridge-toggle {
  display: flex;
  align-items: center;
}
.bridge-header {
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.bridge h2 {
  font-size: 18px;
  font-weight: 640;
  line-height: 1.45;
  letter-spacing: -0.3px;
}
.bridge p {
  font-size: 13px;
  color: #526960;
  line-height: 1.75;
  margin: 5px 0 0;
}
.bridge-toggle {
  border: 1px solid var(--fs-edge);
  padding: 3px;
  gap: 3px;
  border-radius: 9px;
}
.bridge-toggle button {
  font-size: 13px;
  padding: 7px 13px;
  border-radius: 6px;
  color: #455e54;
  min-height: 34px;
}
.bridge-toggle button[aria-pressed='true'] {
  color: var(--fs-green);
  background: #e6f5ee;
  font-weight: 600;
}
.bridge-grid {
  display: grid;
  grid-template-columns: minmax(170px, 0.55fr) minmax(300px, 1.1fr) minmax(280px, 1fr);
  align-items: start;
  gap: clamp(24px, 3.6vw, 62px);
  margin: 24px 0;
}
.bridge-start {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 7px;
}
.bridge-start p {
  margin-top: 0;
}
.bridge-start strong {
  font: 600 31px/1.25 var(--fs-numeric);
  letter-spacing: -0.7px;
  overflow-wrap: anywhere;
}
.bridge-start small {
  font-size: 14px;
  letter-spacing: 0;
}
.bridge-span {
  gap: 10px;
  font-family: var(--fs-numeric);
  font-size: 15px;
  color: #475e56;
  overflow-wrap: anywhere;
  flex-wrap: wrap;
}
.bridge-plot {
  min-width: 0;
  margin-top: 7px;
}
.impact-row {
  display: grid;
  grid-template-columns: 62px minmax(50px, 1fr) 74px;
  align-items: center;
  gap: 10px;
  font-size: 14px;
  margin-bottom: 18px;
}
.impact-row b {
  font-family: var(--fs-numeric);
  text-align: right;
  overflow-wrap: anywhere;
}
.axis {
  position: relative;
  background: linear-gradient(to right, #f5f3ef 0 50%, #eff6f3 50% 100%);
  height: 20px;
  border-radius: 4px;
}
.axis::before {
  content: '';
  position: absolute;
  left: 50%;
  top: -5px;
  height: 30px;
  width: 1px;
  background: #81948d;
}
.bar {
  position: absolute;
  top: 3px;
  bottom: 3px;
  left: 50%;
  background: #17856c;
  border-radius: 0 3px 3px 0;
  transition: width 0.25s;
}
.bar.minus {
  background: #bf6746;
  left: auto;
  right: 50%;
  border-radius: 3px 0 0 3px;
}
.scale {
  display: flex;
  justify-content: space-between;
  margin: -6px 84px 0 72px;
  font-size: 12px;
  color: #587064;
}
.bridge-how {
  border-left: 1px solid var(--fs-edge);
  padding-left: clamp(20px, 2.3vw, 33px);
}
.bridge h3 {
  font-size: 15px;
  font-weight: 600;
}
.bridge-how b {
  color: var(--fs-ink);
}
.bridge-how p,
.bridge-how dd {
  overflow-wrap: anywhere;
}
.bridge details {
  font-size: 13px;
  margin-top: 7px;
}
.bridge summary {
  cursor: pointer;
  color: var(--fs-green);
  font-weight: 550;
  line-height: 1.8;
}
.bridge dt {
  color: var(--fs-muted);
  margin-top: 10px;
}
.bridge dd {
  margin-top: 3px;
  font-family: var(--fs-numeric);
}
.bridge-note {
  border-top: 1px solid var(--fs-edge);
  padding-top: 16px;
  gap: 8px;
  align-items: flex-start;
}
.bridge-note svg {
  flex-shrink: 0;
  margin-top: 4px;
}
@media (max-width: 1020px) {
  .bridge-grid {
    grid-template-columns: minmax(162px, 0.65fr) minmax(255px, 1fr);
    gap: 19px;
  }
  .bridge-how {
    grid-column: 1/-1;
    border: 0;
    padding: 0;
  }
  .bridge {
    padding: 23px;
  }
}
@media (max-width: 640px) {
  .bridge {
    padding: 18px;
    margin-top: 16px;
  }
  .bridge-grid {
    grid-template-columns: 1fr;
    gap: 18px;
    margin: 19px 0;
  }
  .bridge-start {
    gap: 5px;
  }
  .bridge-toggle {
    width: 100%;
  }
  .bridge-toggle button {
    flex: 1;
    padding: 7px;
  }
  .bridge-start strong {
    font-size: 27px;
  }
  .impact-row {
    grid-template-columns: 56px minmax(38px, 1fr) 66px;
    font-size: 13px;
    gap: 7px;
  }
  .scale {
    margin-inline: 63px 73px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .bar {
    transition: none;
  }
}
</style>
