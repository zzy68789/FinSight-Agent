<template>
  <section class="run-evidence">
    <h3>证据账本 · {{ run.evidence.length }} 条</h3>
    <p v-if="!run.evidence.length" class="run-note">本次尚未取得证据。</p>
    <details v-if="run.metrics.length">
      <summary>查看 {{ run.metrics.length }} 项确定性指标</summary>
      <div v-for="item in run.metrics" :key="item.metricName" class="run-stat" :title="item.formula">
        <span>{{ item.metricName }}</span><b>{{ item.displayValue }}</b>
      </div>
    </details>
    <article
      v-for="(item, i) in run.evidence"
      :key="i"
      tabindex="-1"
      :id="'source-' + (i + 1)"
      :class="{ selected: selected === i + 1 }"
    >
      <div class="fs-row">
        <strong>E{{ i + 1 }} · {{ formatSource(item.sourceType) }}</strong>
        <a
          v-if="safeHttpUrl(item.url)"
          class="fs-link"
          :href="safeHttpUrl(item.url)"
          target="_blank"
          rel="noopener noreferrer"
        >
          {{ item.pageNumber ? '原件第 ' + item.pageNumber + ' 页' : '打开原文' }}
          <ExternalLink :size="14" />
        </a>
      </div>
      <p>{{ item.excerpt || item.sourceName }}</p>
      <small>{{ evidenceName(item) }} · {{ item.issueCode || '有效' }}</small>
    </article>
    <details v-if="replay">
      <summary>查看冻结快照</summary>
      <pre>{{ prettySnapshot }}</pre>
    </details>
  </section>
</template>
<script setup>
import { computed } from 'vue'
import { evidenceName } from '../../modules/metricName'
import { ExternalLink } from 'lucide-vue-next'
import { formatSource, safeHttpUrl } from '../../modules/reportText'
const props = defineProps({ run: Object, selected: Number, replay: Object })
const prettySnapshot = computed(() => {
  const raw = props.replay?.snapshotJson
  try {
    return JSON.stringify(typeof raw === 'string' ? JSON.parse(raw) : raw, null, 2)
  } catch {
    return raw
  }
})
</script>
<style scoped>
.run-evidence {
  font-size: 14px;
  line-height: 1.72;
  overflow-wrap: anywhere;
}
summary {
  margin-block: 13px;
  color: var(--fs-green);
  cursor: pointer;
}
article {
  padding: 16px 14px;
  margin: 12px 0;
  border: 1px solid var(--fs-edge);
  border-radius: 9px;
  scroll-margin-top: 116px;
}
article.selected {
  background: #f1f9f5;
  border-color: #78af9d;
}
p {
  margin-block: 7px;
}
small {
  font-size: 12px;
  color: var(--fs-muted);
}
pre {
  font-size: 12px;
  white-space: pre-wrap;
  max-height: 500px;
  overflow: auto;
  background: #f3f6f5;
  padding: 14px;
}
</style>
