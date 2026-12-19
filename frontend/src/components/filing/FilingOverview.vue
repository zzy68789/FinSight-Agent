<template>
  <section class="fs-panel fs-overview" aria-labelledby="overview-heading">
    <div class="fs-row">
      <h2 id="overview-heading">年报速览</h2>
      <button type="button" class="fs-link" @click="emit('list')">
        全部指标 <ArrowUpRight :size="15" />
      </button>
    </div>
    <div class="fs-list">
      <div class="metric-labels"><span>核心指标</span><span>本期（亿元）</span><span>同比</span></div>
      <button
        v-for="row in focus"
        :key="row.id"
        type="button"
        @click="selected = row.id"
        :aria-pressed="selected === row.id"
      >
        <span>{{ row.name }}</span>
        <b>{{ groupNumber(row.value) }}</b>
        <span class="number">{{ Number(row.change) > 0 ? '+' : '' }}{{ row.change }}%</span>
      </button>
    </div>
    <div class="fs-row chart-title">
      <h3>{{ current.name }}</h3>
      <button type="button" class="fs-link" @click="emit('open', current)">
        原表与计算 <ChevronRight :size="15" />
      </button>
    </div>
    <QuarterChart :year="year" :name="current.name" :quarters="quarters" @open="emit('open', $event)" />
    <p v-if="noPrior" class="fs-caption">此年报未列上年单季数据，图中仅展示本年。</p>
    <footer>
      <div class="source-seal" aria-hidden="true"><FileText :size="21" /></div>
      <div>
        <strong>{{ notice.company }} {{ year }} 年年度报告</strong>
        <span>原表单位为{{ result.unit }} · 合并报表</span>
      </div>
      <a
        class="fs-icon"
        :href="result.url"
        aria-label="在新标签页查看年报原件"
        title="查看年报原件"
        target="_blank"
        rel="noopener noreferrer"
        ><ExternalLink :size="17"
      /></a>
    </footer>
  </section>
</template>
<script setup>
import { computed, ref } from 'vue'
import { ArrowUpRight, ChevronRight, FileText, ExternalLink } from 'lucide-vue-next'
import QuarterChart from './QuarterChart.vue'
import { findFact, groupNumber } from '../../modules/filing'
const props = defineProps({ notice: Object, result: Object })
const emit = defineEmits(['open', 'list'])
const year = computed(() => props.notice.year)
const selected = ref('revenue')
const focus = computed(() => ['revenue', 'profit', 'cash'].map((id) => findFact(props.result.facts, id)))
const current = computed(() => findFact(props.result.facts, selected.value))
const quarters = computed(() => props.result.facts.filter((f) => f.id === selected.value && f.quarter))
const noPrior = computed(() => quarters.value.every((f) => f.previous == null))
</script>
<style scoped>
.fs-overview {
  align-self: start;
  padding: var(--panel-pad);
}
.fs-list {
  margin: 19px 0 25px;
}
.fs-list > button,
.metric-labels {
  display: grid;
  grid-template-columns: 1.1fr 1fr 0.84fr;
  align-items: center;
  text-align: right;
  width: 100%;
  padding: 0 12px;
  gap: 6px;
}
.metric-labels {
  color: var(--fs-muted);
  font-size: 12px;
  min-height: 28px;
  margin-bottom: 5px;
}
.fs-list > button {
  position: relative;
  font-size: 14px;
  min-height: 49px;
  border-radius: 7px;
}
.fs-list > button:hover {
  background: #f2f7f4;
}
.fs-list > button[aria-pressed='true'] {
  color: #095f50;
  background: #e8f5ef;
}
.fs-list > button[aria-pressed='true']::before {
  content: '';
  position: absolute;
  left: 0;
  width: 3px;
  height: 22px;
  background: #127663;
  border-radius: 3px;
}
.fs-list > button b {
  font-size: 17px;
  font-weight: 600;
  letter-spacing: -0.35px;
}
.fs-list span:first-child {
  text-align: left;
}
.number {
  font-weight: 550;
}
.chart-title {
  border-top: 1px solid var(--fs-edge);
  padding-top: 22px;
}
.chart-title h3 {
  font-size: 15px;
  font-weight: 650;
}
footer {
  display: flex;
  align-items: center;
  gap: 12px;
  border-top: 1px solid var(--fs-edge);
  padding-top: 19px;
  margin-top: 22px;
}
.source-seal {
  display: grid;
  place-items: center;
  flex: 0 0 37px;
  height: 44px;
  background: #f0f5f2;
  border: 1px solid var(--fs-edge);
  color: #44695f;
  border-radius: 6px;
}
footer strong {
  display: block;
  font-size: 14px;
  font-weight: 550;
}
footer span {
  display: block;
  font-size: 12px;
  color: var(--fs-muted);
  margin-top: 4px;
}
footer a {
  margin-left: auto;
}
@media (max-width: 420px) {
  .fs-list > button,
  .metric-labels {
    padding-inline: 9px;
    font-size: 12px;
    gap: 3px;
  }
  .fs-list > button b {
    font-size: 15px;
  }
  .metric-labels {
    font-size: 11px;
  }
}
</style>
