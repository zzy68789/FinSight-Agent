<template>
  <form class="fs-panel run-setup" @submit.prevent="submit">
    <h1>新建研究</h1>
    <fieldset :disabled="loading">
      <legend>证据来源</legend>
      <div class="mode-switch">
        <button
          v-for="choice in modes"
          :key="choice.id"
          :aria-pressed="mode === choice.id"
          type="button"
          @click="switchMode(choice.id)"
        >
          {{ choice.label }}
        </button>
      </div>
      <template v-if="mode === 'filing'">
        <label
          >选择年报
          <select :value="selectedKey" required @change="pick($event.target.value)">
            <option v-for="item in filings" :value="keyOf(item)" :key="keyOf(item)">
              {{ item.company }} · {{ item.year }} 年报
            </option>
          </select>
        </label>
        <p class="setup-caption">披露日 {{ selected?.published }}。只使用所选年报，保留原表页码。</p>
      </template>
      <label v-else
        >证券代码
        <input
          v-model.trim="ticker"
          pattern="[0-9]{6}(\.(SH|SZ|sh|sz))?"
          required
          placeholder="600519 或 588200"
        />
      </label>
      <div v-if="mode === 'filing'" class="topic-choice">
        <span class="setup-label">研究主题</span>
        <div class="mode-switch" role="group" aria-label="选择研究主题">
          <button
            type="button"
            :aria-pressed="question === comparisonQuestion"
            @click="question = comparisonQuestion"
          >
            利润与现金流
          </button>
          <button
            type="button"
            :aria-pressed="question === bridgeQuestion"
            @click="question = bridgeQuestion"
          >
            利润变动拆解
          </button>
        </div>
      </div>
      <label
        >研究问题
        <textarea
          v-model="question"
          :readonly="mode === 'filing'"
          rows="3"
          maxlength="500"
          required
          placeholder="例如，哪些证据可以解释现金流与利润的差异？"
        ></textarea>
      </label>
      <p v-if="mode === 'filing'" class="setup-caption">
        {{
          question === bridgeQuestion
            ? '按两种顺序替换收入和净利率，分别核验分项与总额。'
            : '比较年报中的利润与经营现金流，核对同比方向和收入口径。'
        }}
      </p>
      <label>研究截止日<input type="date" v-model="date" required /></label>
      <div v-if="mode !== 'filing'" class="setup-split">
        <label
          >观察区间
          <select v-model="horizon">
            <option value="6M">近半年</option>
            <option value="1Y">近一年</option>
            <option value="2Y">近两年</option>
            <option value="5Y">近五年</option>
          </select>
        </label>
        <label
          >研究深度
          <select v-model="depth">
            <option value="quick">快速</option>
            <option value="standard">标准</option>
            <option value="deep">深入</option>
          </select>
        </label>
      </div>
      <div v-if="allowsUpload">
        <p class="setup-label">上传 PDF（可选）</p>
        <label
          class="upload-zone"
          @dragover.prevent
          @drop.prevent="selectFiles($event.dataTransfer.files)"
        >
          <UploadCloud :size="19" /> 点击或拖入文件
          <input type="file" multiple accept="application/pdf,.pdf" @change="onFileChange" />
        </label>
        <div v-for="file in files" :key="file.name" class="fs-row file-line">
          <span>{{ file.name }}</span><button
            type="button"
            :aria-label="'移除' + file.name"
            @click="files = files.filter((f) => f !== file)"
          >
            <X :size="14" />
          </button>
        </div>
        <p class="setup-caption">
          最多 5 份，单份不超过 20 MB，合计不超过 50 MB。未选文件时保留并检索已有知识库。
        </p>
        <label v-if="files.length" class="confirm-upload">
          <input type="checkbox" v-model="confirm" required />确认启动时用这些文件替换现有个人知识库
        </label>
      </div>
      <p v-if="mode === 'filing' && selected && date < selected.published" class="setup-alert">
        该日尚未披露，任务会因证据不足而停止。
      </p>
      <p v-if="error" role="alert" class="setup-alert">{{ error }}</p>
      <button
        type="submit"
        class="fs-btn fs-primary"
        :disabled="loading || !question.trim() || (mode === 'filing' && !selected)"
      >
        <LoaderCircle v-if="loading" class="animate-spin" :size="17" /><Play v-else :size="15" />
        {{ loading ? '研究中…' : '启动研究' }}
      </button>
    </fieldset>
    <p class="setup-caption">仅作研究辅助，不构成投资建议。</p>
  </form>
</template>
<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { LoaderCircle, Play, UploadCloud, X } from 'lucide-vue-next'
import { listFilings } from '../../services/api'
import { comparisonQuestion, bridgeQuestion } from '../../modules/filing'

const props = defineProps({ preset: Object, loading: Boolean })
const emit = defineEmits(['submit'])
const modes = [
  { id: 'filing', label: '公开年报' },
  { id: 'document', label: '个人文档' },
  { id: 'web', label: '联网检索' },
  { id: 'hybrid', label: '混合检索' },
]
const mode = ref('filing')
const filings = ref([])
const keyOf = (item) => item.ticker + '-' + item.year
const selectedKey = ref('')
const selected = computed(() => filings.value.find((f) => keyOf(f) === selectedKey.value))
const ticker = ref('600519')
const question = ref(comparisonQuestion)
const custom = ref('分析该证券的财务表现、主要风险和后续需要跟踪的证据。')
const date = ref('')
const horizon = ref('2Y')
const depth = ref('standard')
const files = ref([])
const confirm = ref(false)
const error = ref('')
const allowsUpload = computed(() => ['hybrid', 'document'].includes(mode.value))
function switchMode(next) {
  if (props.loading) return
  if (mode.value !== 'filing') custom.value = question.value
  const fromFiling = mode.value === 'filing'
  mode.value = next
  question.value = next === 'filing' ? comparisonQuestion : custom.value
  error.value = ''
  if (next === 'filing' && selected.value) pick(selectedKey.value)
  else if (fromFiling) date.value = new Date().toLocaleDateString('sv-SE')
}
function pick(key, cutoff) {
  selectedKey.value = key
  date.value = cutoff || selected.value?.published || ''
  ticker.value = selected.value?.ticker || ticker.value
}
function loadPreset(preset) {
  if (!preset) return
  switchMode('filing')
  pick(keyOf(preset), preset.asOfDate)
  question.value = preset.bridge ? bridgeQuestion : comparisonQuestion
}
function onFileChange(event) {
  selectFiles(event.target.files)
  event.target.value = ''
}
function selectFiles(input) {
  if (props.loading) return
  const incoming = Array.from(input || [])
  confirm.value = false
  error.value = ''
  if (
    incoming.length > 5 ||
    incoming.some((f) => !f.name.toLowerCase().endsWith('.pdf') || f.size > 20 * 1024 ** 2) ||
    incoming.reduce((n, f) => n + f.size, 0) > 50 * 1024 ** 2
  ) {
    error.value = '请确认格式、文件数量与大小限制。'
    files.value = []
    return
  }
  files.value = incoming
}
function submit() {
  if (props.loading || (allowsUpload.value && files.value.length && !confirm.value)) return
  const filing = mode.value === 'filing'
  const request = {
    ticker: filing ? selected.value.ticker : ticker.value.toUpperCase(),
    research_question: question.value.trim(),
    search_mode: mode.value,
    as_of_date: date.value,
    time_horizon: filing ? '2Y' : horizon.value,
    research_depth: filing ? 'standard' : depth.value,
  }
  if (filing) request.filing_year = selected.value.year
  emit('submit', request, allowsUpload.value ? [...files.value] : [], () => {
    files.value = []
    confirm.value = false
  })
}
watch(() => props.preset, loadPreset)
onMounted(async () => {
  try {
    filings.value = await listFilings()
    loadPreset(props.preset || filings.value[0])
  } catch {
    error.value = '年报目录未加载，请刷新重试。'
  }
})
</script>
<style scoped>
.run-setup {
  padding: 22px 23px;
  align-self: start;
}
.run-setup h1 {
  font-size: 20px;
  font-weight: 650;
  letter-spacing: -0.5px;
  margin-bottom: 21px;
}
.run-setup label,
.setup-label,
.run-setup legend {
  display: block;
  font-weight: 550;
  font-size: 14px;
  color: var(--fs-ink);
}
.run-setup fieldset {
  min-width: 0;
}
.mode-switch {
  margin-block: 9px 0;
  display: grid;
  gap: 6px;
  grid-template-columns: 1fr 1fr;
}
.mode-switch button {
  border: 1px solid var(--fs-edge);
  font-size: 13px;
  border-radius: 7px;
  min-height: 38px;
}
.mode-switch button[aria-pressed='true'] {
  background: #eaf7f1;
  color: var(--fs-green);
  border-color: #75aa9a;
  font-weight: 550;
}
.run-setup label,
.setup-label {
  margin-top: 18px;
}
.run-setup :is(textarea, input:not([type='file'], [type='checkbox']), select) {
  display: block;
  margin-top: 8px;
  border: 1px solid #d1ded7;
  border-radius: 7px;
  background: white;
  color: #213a34;
  min-height: 42px;
  padding: 9px 11px;
  font-size: 14px;
  font-weight: 400;
  width: 100%;
  min-width: 0;
  line-height: 1.65;
}
.run-setup textarea {
  resize: vertical;
}
.run-setup textarea[readonly] {
  background: #f5f8f6;
}
.setup-split {
  display: grid;
  gap: 12px;
  grid-template-columns: 1fr 1fr;
}
.setup-caption {
  font-size: 12px;
  line-height: 1.65;
  color: var(--fs-muted);
  margin-top: 8px;
}
.run-setup > .setup-caption {
  text-align: center;
  margin-top: 15px;
}
.run-setup .fs-btn {
  width: 100%;
  margin-top: 23px;
  min-height: 43px;
}
.setup-alert {
  font-size: 13px;
  color: var(--fs-wrong);
  margin-top: 12px;
}
.run-setup .upload-zone {
  display: flex;
  position: relative;
  justify-content: center;
  align-items: center;
  gap: 8px;
  border: 1px dashed #9fbbb0;
  font-size: 13px;
  padding: 16px;
  margin-top: 6px;
  border-radius: 8px;
  color: var(--fs-green);
}
.upload-zone input {
  opacity: 0;
  position: absolute;
  inset: 0;
  cursor: pointer;
  width: 100%;
}
.upload-zone:focus-within {
  outline: 2px solid var(--fs-green);
}
.file-line {
  margin-top: 8px;
  color: var(--fs-green);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.run-setup .confirm-upload {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  font-size: 13px;
  color: var(--fs-wrong);
}
.confirm-upload input {
  accent-color: var(--fs-green);
  margin-top: 4px;
}
</style>
