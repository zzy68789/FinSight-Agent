<template>
  <div class="fs-chart">
    <div class="fs-row chart-legend">
      <span>单季金额 · 亿元</span>
      <span class="legend-series">
        <span v-if="paired"><i class="prior"></i>{{ year - 1 }}</span>
        <span><i></i>{{ year }}</span>
      </span>
    </div>
    <div class="plot" role="group" :aria-label="name + '各季度，点击查看原值'">
      <div
        v-for="tick in ticks"
        :key="tick"
        class="tick"
        :class="{ baseline: tick === 0 }"
        :style="{ bottom: y(tick) }"
      >
        <span>{{ groupNumber(tick) }}</span>
      </div>
      <button
        v-for="point in quarters"
        :key="point.quarter"
        type="button"
        :aria-label="describe(point)"
        class="bar-group"
        @focus="active = point.quarter"
        @blur="active = 0"
        @pointerenter="active = point.quarter"
        @pointerleave="active = 0"
        @click="emit('open', point)"
      >
        <span v-if="point.previous != null" :style="barStyle(point.previous)" class="bar prior" />
        <span
          :style="barStyle(point.value)"
          class="bar current"
          :class="{ negative: Number(point.value) < 0 }"
        />
        <span class="x-label">Q{{ point.quarter }}</span>
      </button>
      <aside v-if="hover" aria-hidden="true" :class="['chart-pop', { right: active > 2 }]">
        <b>Q{{ active }} · {{ name }}</b>
        <div>
          {{ year }} 年 <strong>{{ groupNumber(hover.value) }} 亿</strong>
        </div>
        <div v-if="paired">
          {{ year - 1 }} 年 <strong>{{ groupNumber(hover.previous) }} 亿</strong>
        </div>
        <small>点击查看单季原值</small>
      </aside>
    </div>
  </div>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import { groupNumber } from '../../modules/filing'
const props = defineProps({ quarters: { type: Array, required: true }, year: Number, name: String })
const emit = defineEmits(['open'])
const paired = computed(() => props.quarters.some((f) => f.previous != null))
const active = ref(0)
const hover = computed(() => props.quarters.find((f) => f.quarter === active.value))
watch(
  () => props.quarters,
  () => {
    active.value = 0
  },
)
// 浏览器只把服务端给出的展示值映射为绘图坐标，纵轴始终经过零。
const ticks = computed(() => {
  const values = props.quarters.flatMap((point) => [Number(point.value), Number(point.previous)])
  const min = Math.min(...values, 0)
  const max = Math.max(...values, 0)
  const rough = (max - min || 4) / 4
  const order = 10 ** Math.floor(Math.log10(rough))
  const gap = [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].find((n) => n * order >= rough) * order
  const first = Math.floor(min / gap)
  const last = Math.ceil(max / gap)
  return Array.from({ length: Math.max(2, last - first + 1) }, (_, i) =>
    Number(((first + i) * gap).toPrecision(5)),
  )
})
function y(value) {
  const list = ticks.value
  return ((value - list[0]) / (list.at(-1) - list[0])) * 100 + '%'
}
function barStyle(value) {
  const list = ticks.value
  return {
    bottom: y(Math.min(0, Number(value))),
    height: (Math.abs(Number(value)) / (list.at(-1) - list[0])) * 100 + '%',
  }
}
function describe(point) {
  const prior = paired.value ? '，上年同期 ' + point.previous + ' 亿元' : ''
  return (
    'Q' +
    point.quarter +
    ' · ' +
    props.year +
    ' 年第 ' +
    point.quarter +
    ' 季度 ' +
    props.name +
    ' ' +
    point.value +
    ' 亿元' +
    prior
  )
}
</script>
<style scoped>
.fs-chart {
  --bar: #157c68;
  --bar-old: #c0d9d1;
}
.chart-legend {
  font-size: 12px;
  color: var(--fs-muted);
  margin-block: 18px 28px;
}
.legend-series,
.legend-series span {
  display: flex;
  align-items: center;
  gap: 14px;
}
.legend-series span {
  gap: 6px;
}
.legend-series i {
  width: 10px;
  height: 10px;
  display: inline-block;
  background: var(--bar);
  border-radius: 2px;
}
.legend-series i.prior,
.bar.prior {
  background: var(--bar-old);
}
.plot {
  display: grid;
  position: relative;
  grid-template-columns: repeat(4, 1fr);
  height: 168px;
  margin: 0 0 39px 39px;
}
.tick {
  position: absolute;
  left: 0;
  right: 0;
  border-bottom: 1px dashed #dbe6e1;
  text-align: right;
  pointer-events: none;
}
.tick.baseline {
  border-bottom: 1px solid #a6bbb3;
}
.tick span {
  font-size: 11px;
  color: var(--fs-muted);
  position: absolute;
  right: calc(100% + 10px);
  transform: translateY(-50%);
}
.bar-group {
  position: relative;
  display: flex;
  justify-content: center;
  border-radius: 3px;
}
.bar-group:hover {
  background: #14776108;
}
.bar {
  position: absolute;
  width: min(26%, 25px);
  border-radius: 4px 4px 0 0;
  background: var(--bar);
  transition:
    height 0.28s ease-out,
    bottom 0.28s ease-out;
}
.bar.prior {
  right: calc(50% + 2px);
}
.bar.prior + .bar.current {
  left: calc(50% + 2px);
}
.bar.negative {
  border-radius: 0 0 4px 4px;
}
.x-label {
  position: absolute;
  top: calc(100% + 9px);
  font-size: 12px;
  color: var(--fs-muted);
}
.chart-pop {
  pointer-events: none;
  position: absolute;
  top: 0;
  right: 0;
  z-index: 1;
  background: #13332e;
  color: white;
  border-radius: 7px;
  padding: 12px 14px;
  font-size: 12px;
  box-shadow: 0 6px 24px #0b292025;
}
.chart-pop.right {
  left: 0;
  right: auto;
}
.chart-pop div {
  margin-top: 4px;
  display: flex;
  gap: 12px;
  justify-content: space-between;
}
.chart-pop small {
  display: block;
  color: #cce7dd;
  margin-top: 4px;
}
@media (prefers-reduced-motion: reduce) {
  .bar {
    transition: none;
  }
}
</style>
