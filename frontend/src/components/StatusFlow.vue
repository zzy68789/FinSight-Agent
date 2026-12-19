<template>
  <section aria-labelledby="run-flow-title" class="run-flow">
    <div class="fs-row">
      <h3 id="run-flow-title">执行轨迹</h3>
      <span v-if="run.budget"
        >最多 {{ run.budget.maxTurns }} 轮 · {{ run.budget.maxToolCalls }} 次工具调用</span
      >
    </div>
    <div v-if="run.plan" class="run-note">
      <b>{{ run.degraded ? '规则规划' : '模型规划' }}</b> · {{ run.plan.goal }}
      <p v-if="run.plan.requiredEvidence?.length">
        所需材料包括{{ run.plan.requiredEvidence.join('、') }}。
      </p>
    </div>
    <details v-if="trace?.plannerPerformance">
      <summary>规划与工具用量</summary>
      <p>
        规划记录 {{ performance.callCount }} 条，输入 {{ performance.inputTokens }}、输出
        {{ performance.outputTokens }} 个 token。规划耗时 P95 为 {{ performance.durationP95Ms }} ms。
      </p>
      <div v-for="call in trace.toolCalls" :key="call.callId" class="run-stat">
        <span>{{ call.toolName }}</span>
        <span>
          <template v-if="!['INTERRUPTED', 'RUNNING'].includes(call.status)"
            >{{ call.durationMs }} ms ·
          </template>
          {{ statusLabel(call.status) }}
        </span>
      </div>
    </details>
    <ol>
      <li v-for="(entry, index) in run.events" :key="entry.id">
        <span class="sequence">{{ String(index + 1).padStart(2, '0') }}</span>
        <div>
          <h4>
            {{ agentEventTypeLabel(entry.type) }}
            <small v-if="entry.turnNo">第 {{ entry.turnNo }} 轮</small>
          </h4>
          <code v-if="entry.toolName">{{ entry.toolName }}</code>
          <p v-if="entry.summary">{{ entry.summary }}</p>
        </div>
        <span
          :class="['event-state', { warn: !['SUCCESS', 'PASS', 'COMPLETED'].includes(entry.status) }]"
        >
          {{ entry.status === 'DEGRADED' ? '规则回退' : statusLabel(entry.status) }}
        </span>
      </li>
    </ol>
    <details>
      <summary>运行日志</summary>
      <pre>{{ run.logs.join('\n') }}</pre>
    </details>
  </section>
</template>
<script setup>
import { computed } from 'vue'
import { statusLabel } from '../modules/presentation'
import { agentEventTypeLabel } from '../modules/agentEventProjection'
const props = defineProps({ run: { type: Object, required: true }, trace: Object })
const performance = computed(() => props.trace?.plannerPerformance)
</script>
<style scoped>
.run-flow {
  font-size: 14px;
  overflow-wrap: anywhere;
}
.run-flow .fs-row span,
small {
  font-size: 12px;
  color: var(--fs-muted);
  font-weight: 400;
}
ol {
  margin: 20px 0;
}
li {
  display: grid;
  grid-template-columns: 35px minmax(0, 1fr) auto;
  gap: 14px;
  position: relative;
  padding-block: 0 17px;
  align-items: start;
}
li:not(:last-child):before {
  content: '';
  position: absolute;
  left: 16px;
  top: 28px;
  bottom: -1px;
  width: 1px;
  background: #d1e5de;
}
.sequence {
  border-radius: 50%;
  width: 33px;
  height: 33px;
  font: 12px var(--fs-mono);
  color: var(--fs-green);
  background: #edf6f2;
  display: grid;
  place-items: center;
  position: relative;
}
h4 {
  font-weight: 550;
  line-height: 2.1;
}
small {
  margin-left: 5px;
}
code {
  font-size: 12px;
  color: var(--fs-green);
}
p {
  font-size: 13px;
  color: var(--fs-muted);
  line-height: 1.7;
}
.event-state {
  font-size: 13px;
  color: var(--fs-green);
  padding-block: 4px;
}
.warn {
  color: #99541d;
}
details {
  margin-block: 14px;
}
summary {
  color: var(--fs-green);
  font-size: 14px;
  cursor: pointer;
  margin-block: 12px;
}
pre {
  white-space: pre-wrap;
  background: #14332d;
  color: #e1f2ed;
  padding: 15px;
  font-size: 12px;
  border-radius: 9px;
}
</style>
