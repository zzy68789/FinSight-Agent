<template>
  <section class="review-output">
    <h3>报告审查</h3>
    <div class="run-stat" v-for="[name, status] in statuses" :key="name">
      <span>{{ name }}</span>
      <b :class="status === 'PASS' ? 'pass' : ''">{{
        status === 'PASS' ? '通过' : status === 'FAIL' ? '未通过' : '未执行'
      }}</b>
    </div>
    <p v-for="(issue, i) in run.compliance?.issues" :key="i">
      {{ issue.category }} · {{ issue.description }}
    </p>
    <p v-for="reason in run.evaluation?.failedReasons" :key="reason">{{ reason }}</p>
    <details v-if="run.evaluation?.metricScores?.length">
      <summary>查看各项评测结果</summary>
      <div v-for="m in run.evaluation.metricScores" :key="m.metricName" class="run-stat">
        <span>{{ checkNames[m.metricName] || m.metricName }}</span><span
          >{{ m.status }} · {{ m.score }}</span
        >
      </div>
    </details>
    <template v-if="run.riskAssessment">
      <h3>风险评分 {{ run.riskAssessment.finalScore }} / 10</h3>
      <p>规则评分只描述当前证据中的风险。缺少行情和情绪证据时，请结合下方缺口阅读。</p>
      <article v-for="item in run.riskAssessment.dimensions" :key="item.name">
        <div class="fs-row">
          <b>{{ item.name }}</b
          ><span>{{ item.score }} / 10 · 权重 {{ item.weight }}%</span>
        </div>
        <p>{{ item.reason }}</p>
      </article>
    </template>
    <form @submit.prevent="feedback" v-if="run.taskId && !busy">
      <h3>记录问题</h3>
      <label
        >问题类型
        <select v-model="type">
          <option v-for="option in ['数字错', '引用错', '逻辑错', '信息过期']" :key="option">
            {{ option }}
          </option>
        </select>
      </label>
      <label>补充说明（可选）<textarea v-model.trim="detail" rows="2" maxlength="500" /></label>
      <button class="fs-btn" type="submit" :disabled="saving">保存反馈</button>
      <p role="status">{{ message }}</p>
    </form>
  </section>
</template>
<script setup>
import { computed, ref } from 'vue'
import { saveStockFeedback } from '../../services/api'
const props = defineProps({ run: Object, busy: Boolean })
const statuses = computed(() => [
  ['引用与数字核对', props.run.reviewStatus],
  ['合规审查', props.run.compliance?.status],
  ['自动评测', props.run.evaluation?.status],
])
const checkNames = {
  unsupported_claim_rate: '无证据声明检查',
  numeric_consistency: '数字一致性',
  citation_integrity: '引用完整性',
  period_consistency: '报告期一致性',
  directional_claim_support: '方向性结论依据',
  numeric_fact_support: '财务数字支持度',
}
const type = ref('数字错')
const detail = ref('')
const message = ref('')
const saving = ref(false)
async function feedback() {
  saving.value = true
  try {
    await saveStockFeedback(props.run.taskId, type.value, detail.value)
    detail.value = ''
    message.value = '反馈已关联当前任务及冻结快照。'
  } catch (e) {
    message.value = e.message
  } finally {
    saving.value = false
  }
}
</script>
<style scoped>
.review-output {
  font-size: 14px;
  line-height: 1.65;
}
h3:not(:first-child),
form {
  margin-top: 26px;
}
.pass {
  color: var(--fs-green);
}
details {
  margin-top: 13px;
}
summary {
  cursor: pointer;
  color: var(--fs-green);
}
article {
  padding: 13px 0;
  border-bottom: 1px solid var(--fs-edge);
}
p,
article span {
  font-size: 13px;
  color: var(--fs-muted);
  margin-top: 3px;
}
b {
  font-weight: 550;
}
label {
  display: block;
  margin: 14px 0;
  font-weight: 500;
}
select,
textarea {
  display: block;
  margin-top: 5px;
  border: 1px solid #cbdad4;
  padding: 8px 11px;
  min-height: 40px;
  width: 100%;
  resize: vertical;
  border-radius: 7px;
}
</style>
