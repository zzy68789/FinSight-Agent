import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { listFilings, verifyFiling } from '../services/api'
import { resolveFilingLink, sampleText, repair, checklist, downloadChecklist } from '../modules/filing'

export function useFilingAudit(initialQuery = {}) {
  const invalidLink = ref(false)
  let loadedOnce = false
  const notices = ref([])
  const notice = ref(null)
  const cutoff = ref('')
  const text = ref('')
  const checked = ref('')
  const result = shallowRef(null)
  const undo = ref(null)
  const busy = ref(false)
  const error = ref('')
  const message = ref('')
  const sample = ref(0)
  let current
  const drafts = new Map()
  const ready = computed(() => result.value?.state === 'READY')
  const isSample = computed(
    () => ready.value && text.value === sampleText(notice.value, result.value.facts, sample.value),
  )
  const fresh = computed(
    () => ready.value && text.value === checked.value && !busy.value && !error.value,
  )
  const checks = computed(() => (fresh.value ? result.value.checks : []))
  const mismatches = computed(() => checks.value.filter((row) => row.status === 'MISMATCH'))
  const counts = computed(() =>
    checks.value.reduce((a, c) => ({ ...a, [c.status]: (a[c.status] || 0) + 1 }), {}),
  )

  // 任何后发请求（包括切换公司、日期）都会让前一个请求失效。
  async function request(work) {
    current?.abort()
    const controller = new AbortController()
    current = controller
    busy.value = true
    error.value = ''
    message.value = ''
    try {
      await work(controller.signal)
    } catch (e) {
      if (controller.signal.aborted) return
      error.value =
        e.message === 'Failed to fetch' ? '连接不到核验服务，请检查本地服务后重试。' : e.message
    } finally {
      if (!controller.signal.aborted) busy.value = false
    }
  }
  function key(item) {
    return item.ticker + '-' + item.year
  }
  function submit(signal, draft) {
    const { ticker, year } = notice.value
    return verifyFiling({ ticker, year, asOfDate: cutoff.value, text: draft }, signal)
  }
  async function read(signal, initial) {
    if (!cutoff.value) {
      error.value = '请选择有效的研究截止日。'
      return
    }
    const draft = text.value
    let data = await submit(signal, draft)
    if (signal.aborted) return
    if (initial && data.state === 'READY' && !text.value) {
      text.value = sampleText(notice.value, data.facts, sample.value)
      const example = text.value
      data = await submit(signal, example)
      if (signal.aborted) return
      checked.value = example
    } else checked.value = draft
    if (data.state === 'READY') loadedOnce = true
    result.value = data
  }
  async function init(reset = false) {
    return request(async (signal) => {
      const items = await listFilings(signal)
      if (signal.aborted) return
      if (!items.length) throw new Error('当前没有可核验的年报。')
      notices.value = items
      const target = resolveFilingLink(items, reset ? {} : initialQuery)
      invalidLink.value = !target
      if (!target) {
        error.value = '链接中的公司、年度或截止日无效，未载入其他年报。'
        return
      }
      notice.value = target.item
      cutoff.value = target.date
      await read(signal, true)
    })
  }
  function choose(ticker, year) {
    const next = notices.value.find((n) => n.ticker === ticker && n.year === year)
    if (!next) return
    drafts.set(key(notice.value), { text: text.value, sample: sample.value, loadedOnce })
    const saved = drafts.get(key(next))
    text.value = saved?.text ?? ''
    sample.value = saved?.sample ?? 0
    loadedOnce = saved?.loadedOnce ?? false
    notice.value = next
    cutoff.value = next.published
    result.value = null
    undo.value = null
    return request((signal) => read(signal, !loadedOnce))
  }
  function changeDate(date) {
    cutoff.value = date
    result.value = null
    undo.value = null
    return request((signal) => read(signal, !loadedOnce))
  }
  function changeText(draft) {
    if (current && busy.value && ready.value) {
      current.abort()
      busy.value = false
    }
    text.value = draft
    undo.value = null
    message.value = ''
    error.value = ''
  }
  function run(note = '') {
    if (text.value.length > 2000) {
      error.value = '文本超过 2,000 个字符，请分段核验。'
      return
    }
    return request(async (signal) => {
      await read(signal, false)
      if (!signal.aborted && ready.value) message.value = note
    })
  }
  function replaceAndCheck(draft, note) {
    if (draft.length > 2000) {
      error.value = '修订后超过 2,000 字，请分段核验。'
      return
    }
    undo.value = text.value
    text.value = draft
    return run(note)
  }
  function loadSample(index) {
    sample.value = index
    const draft = sampleText(notice.value, result.value.facts, index)
    return replaceAndCheck(draft, '已载入练习文本')
  }
  function apply(rows = mismatches.value) {
    if (!fresh.value || !rows.length) return
    try {
      return replaceAndCheck(repair(text.value, rows), '已修正 ' + rows.length + ' 处并重新核验')
    } catch (e) {
      error.value = e.message
    }
  }
  function revert() {
    text.value = undo.value ?? ''
    undo.value = null
    return run('已还原上一次文本')
  }
  function save() {
    if (!checks.value.length) return
    downloadChecklist(
      key(notice.value) + '-财报核验',
      checklist(notice.value, cutoff.value, text.value, result.value),
    )
  }
  onUnmounted(() => current?.abort())
  return {
    notices,
    invalidLink,
    notice,
    cutoff,
    text,
    result,
    undo,
    busy,
    error,
    message,
    sample,
    ready,
    isSample,
    fresh,
    checks,
    mismatches,
    counts,
    init,
    choose,
    changeDate,
    changeText,
    run,
    loadSample,
    apply,
    revert,
    save,
  }
}
