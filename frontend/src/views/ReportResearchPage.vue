<template>
  <div class="archive-page">
    <header class="archive-header">
      <div class="archive-header-inner">
        <RouterLink :to="{ path: '/', query: { tab: 'reports', reportId: route.params.reportId } }" class="back-link" aria-label="返回报告库">
          <ArrowLeftIcon :size="16" aria-hidden="true" />
          返回报告库
        </RouterLink>
        <div class="archive-brand" aria-label="FinSight 报告档案">
          <img src="/finsight.svg" width="29" height="29" alt="" />
          <b>FinSight</b>
        </div>
        <div v-if="report" class="header-status">
          <span :class="['status-dot', report.reviewStatus === 'PASS' ? 'is-pass' : 'is-fail']"></span>
          {{ statusLabel(report.reviewStatus) }} · V{{ report.version }}
        </div>
      </div>
    </header>

    <main v-if="isLoading" class="state-panel">
      <LoaderCircleIcon class="spin" :size="24" aria-hidden="true" />
      <p>正在读取报告与快照…</p>
    </main>

    <main v-else-if="error" class="state-panel is-error">
      <ShieldAlertIcon :size="28" aria-hidden="true" />
      <h1>报告档案暂不可用</h1>
      <p>{{ error }}</p>
      <RouterLink to="/" class="primary-link">返回登录或报告库</RouterLink>
    </main>

    <main v-else-if="report" class="archive-main">
      <section class="identity-strip" aria-labelledby="report-title">
        <div class="identity-primary">
          <p class="eyebrow">研究档案 #{{ report.id }}</p>
          <h1 id="report-title">{{ subject.companyName || reportTitle(report) }}</h1>
          <p>{{ [subject.fullCode, assetLabel].filter(Boolean).join(' · ') }}</p>
        </div>
        <dl class="identity-metrics">
          <div><dt>证据</dt><dd>{{ evidence.length }}</dd></div>
          <div><dt>有效</dt><dd>{{ effectiveEvidenceCount }}</dd></div>
          <div><dt>版本</dt><dd>V{{ report.version }}</dd></div>
          <div><dt>生成</dt><dd>{{ formatShortDate(report.createdAt) }}</dd></div>
        </dl>
      </section>

      <section v-if="marketSeries.length || etfDeepData" class="signal-band">
        <div class="section-kicker">
          <div>
            <span>MARKET TAPE</span>
            <h2>行情与净值轨迹</h2>
          </div>
          <p v-if="etfDeepData?.navDate">净值日 {{ etfDeepData.navDate }} · 折溢价 {{ formatPercent(etfDeepData.premiumDiscountRate) }}</p>
          <p v-else>行情来自本次冻结快照，不请求实时数据</p>
        </div>
        <MarketSeriesChart v-if="marketSeries.length"
          :series="marketSeries"
          :symbol="subject.fullCode"
          :unit-nav="etfDeepData?.unitNav"
        />
        <dl v-if="etfDeepData" class="etf-ledger">
          <div><dt>基金简称</dt><dd>{{ etfDeepData.fundName || '—' }}</dd></div>
          <div><dt>管理人</dt><dd>{{ etfDeepData.management || '—' }}</dd></div>
          <div><dt>单位净值</dt><dd>{{ formatNumber(etfDeepData.unitNav, 4) }}</dd></div>
          <div><dt>资产净值</dt><dd>{{ formatCompact(etfDeepData.totalNetAsset) }}</dd></div>
          <div class="benchmark"><dt>业绩比较基准</dt><dd>{{ etfDeepData.benchmark || '数据缺失' }}</dd></div>
        </dl>
      </section>

      <section v-if="bullBearResearch" class="debate-ledger" aria-labelledby="debate-title">
        <div class="section-kicker debate-heading">
          <div>
            <span>EVIDENCE-BOUND AGENTS</span>
            <h2 id="debate-title">多空研究 Agent</h2>
          </div>
          <p>{{ bullBearResearch.synthesis }}</p>
        </div>
        <div class="debate-columns">
          <article class="debate-side bull-side">
            <header><TrendingUpIcon :size="18" aria-hidden="true" /><b>多头角色</b><small>BULL CASE</small></header>
            <ol>
              <li v-for="(claim, index) in bullBearResearch.bullCases" :key="`bull-${index}`">
                <strong>{{ claim.title }}</strong>
                <p>{{ claim.statement }}</p>
                <div class="claim-meta">
                  <span>{{ claim.strength }}</span>
                  <a v-for="ref in claim.evidenceRefs" :key="ref" :href="`#evidence-${ref.slice(1)}`">[{{ ref }}]</a>
                </div>
              </li>
            </ol>
          </article>
          <article class="debate-side bear-side">
            <header><TrendingDownIcon :size="18" aria-hidden="true" /><b>空头角色</b><small>BEAR CASE</small></header>
            <ol>
              <li v-for="(claim, index) in bullBearResearch.bearCases" :key="`bear-${index}`">
                <strong>{{ claim.title }}</strong>
                <p>{{ claim.statement }}</p>
                <div class="claim-meta">
                  <span>{{ claim.strength }}</span>
                  <a v-for="ref in claim.evidenceRefs" :key="ref" :href="`#evidence-${ref.slice(1)}`">[{{ ref }}]</a>
                </div>
              </li>
            </ol>
          </article>
        </div>
      </section>

      <div class="archive-grid">
        <aside class="version-rail" aria-label="报告版本">
          <div class="rail-heading">

            <h2>报告版本</h2>
          </div>
          <nav>
            <button
              v-for="version in versions"
              :key="version.id"
              type="button"
              :class="['version-ticket', { active: version.id === report.id }]"
              @click="openVersion(version.id)"
            >
              <span>V{{ version.version }}</span>
              <b>{{ statusLabel(version.reviewStatus) }}</b>
              <small>{{ formatShortDate(version.createdAt) }}</small>
            </button>
          </nav>
          <p v-if="!comparableVersions.length" class="single-note">当前会话只有一版报告。</p>
          <template v-else><label class="compare-select">
            <span>对比基线</span>
            <select v-model="compareReportId">
              <option value="">选择其他版本</option>
              <option v-for="version in comparableVersions" :key="version.id" :value="String(version.id)">
                V{{ version.version }} · {{ formatShortDate(version.createdAt) }}
              </option>
            </select>
          </label>
          <button class="compare-toggle" type="button" :disabled="!compareReportId" @click="showComparison = !showComparison">
            <GitCompareArrowsIcon :size="15" aria-hidden="true" />
            {{ showComparison ? '返回正文' : '版本对比' }}
          </button></template>
        </aside>

        <section class="paper-column">
          <header class="paper-toolbar">
            <div>

              <h2>{{ showComparison ? `V${report.version} 与 ${comparisonLabel}` : '报告正文' }}</h2>
            </div>
            <div v-if="showComparison" class="diff-stats">
              <span class="removed">−{{ diffStats.removed }}</span>
              <span class="added">+{{ diffStats.added }}</span>
            </div>
          </header>
          <article v-if="!showComparison" class="archive-paper report-content" @click="findSource">
            <div v-html="renderedReport"></div>
            <details v-if="appendix"><summary>引用、公式与风险明细</summary><div v-html="appendix"></div></details>
          </article>
          <div v-else class="diff-view" role="table" aria-label="报告版本逐行对比">
            <p class="single-note" v-if="diffLimited">正文较长，仅对照双方前 500 行。</p>
            <div class="diff-head" role="row">
              <span>基线 {{ comparisonLabel }}</span>
              <span>当前 V{{ report.version }}</span>
            </div>
            <div v-for="(row, index) in diffRows" :key="index" :class="['diff-row', row.kind]" role="row">
              <pre>{{ row.left || ' ' }}</pre>
              <pre>{{ row.right || ' ' }}</pre>
            </div>
          </div>
        </section>

        <aside class="evidence-rail" aria-labelledby="evidence-title">
          <div class="rail-heading">

            <h2 id="evidence-title">证据详情</h2><button v-if="returnLink || route.hash" type="button" class="source-back" @click="backToText">返回正文</button>
          </div>
          <label class="evidence-search">
            <SearchIcon :size="14" aria-hidden="true" />
            <input v-model="evidenceKeyword" aria-label="筛选报告证据" type="search" placeholder="来源、指标或摘要" />
          </label>
          <div class="source-filters" aria-label="证据来源筛选">
            <button type="button" :class="{ active: activeSource === '' }" @click="activeSource = ''">全部</button>
            <button
              v-for="source in evidenceSources"
              :key="source"
              type="button"
              :class="{ active: activeSource === source }"
              @click="activeSource = source"
            >{{ sourceLabel(source) }}</button>
          </div>
          <ol class="evidence-list">
            <li
              v-for="entry in filteredEvidence"
              :id="`evidence-${entry.index}`" tabindex="-1"
              :key="entry.index"
              :class="{ invalid: entry.item.issueCode }"
            >
              <div class="evidence-id">
                <b>E{{ entry.index }}</b>
                <span>{{ entry.item.issueCode || '有效' }}</span>
              </div>
              <strong>{{ evidenceName(entry.item) }}</strong>
              <p>{{ entry.item.excerpt || '无摘要' }}</p>
              <dl>
                <div><dt>来源</dt><dd>{{ entry.item.sourceName || '—' }}</dd></div>
                <div><dt>期间</dt><dd>{{ entry.item.reportPeriod || '—' }}</dd></div>
                <div v-if="entry.item.sourceType === 'CNINFO_ANNUAL' && entry.item.asOf"><dt>披露</dt><dd>{{ entry.item.asOf.slice(0,10) }}</dd></div>
                <div v-else><dt>置信</dt><dd>{{ formatConfidence(entry.item.confidence) }}</dd></div>
              </dl>
              <button type="button" class="source-back inline-back" @click="backToText">返回正文</button>
              <a v-if="safeHttpUrl(entry.item.url)" :href="safeHttpUrl(entry.item.url)" target="_blank" rel="noopener noreferrer">
                {{ entry.item.pageNumber ? '查看原件第 ' + entry.item.pageNumber + ' 页' : '查看原始来源' }} <ExternalLinkIcon :size="12" aria-hidden="true" />
              </a>
            </li>
          </ol>
          <p v-if="filteredEvidence.length === 0" class="empty-evidence">没有匹配的证据。</p>
        </aside>
      </div>
    </main>
  </div>
</template>

<script setup>
import { safeHttpUrl, stripReportMarkers } from '../modules/reportText'
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import {
  ArrowLeftIcon,
  ExternalLinkIcon,
  GitCompareArrowsIcon,
  LoaderCircleIcon,
  SearchIcon,
  ShieldAlertIcon,
  TrendingDownIcon,
  TrendingUpIcon
} from 'lucide-vue-next';
import { reportSections, reportTitle } from '../modules/reportMarkdown'
import { evidenceName } from '../modules/metricName'
import { statusLabel } from '../modules/presentation'
import MarketSeriesChart from '../components/MarketSeriesChart.vue';
import {
  getCurrentUser,
  getReport,
  getStockReplay,
  getTaskLogs,
  getThreadReports
} from '../services/api';

const route = useRoute();
const router = useRouter();
const report = ref(null);
const versions = ref([]);
const replay = ref(null);
const taskLogs = ref([]);
const isLoading = ref(true);
const error = ref('');
const compareReportId = ref('');
const showComparison = ref(false);
const evidenceKeyword = ref('');
const activeSource = ref('');


const safeJson = (value, fallback = null) => {
  if (value && typeof value === 'object') return value;
  if (typeof value !== 'string' || !value.trim()) return fallback;
  try { return JSON.parse(value); } catch { return fallback; }
};

const snapshot = computed(() => safeJson(replay.value?.snapshotJson, {}) || {});
const subject = computed(() => snapshot.value.subject || {});
const marketSeries = computed(() => snapshot.value.marketSeries || []);
const etfDeepData = computed(() => snapshot.value.etfDeepData || null);
const assetLabel = computed(() => subject.value.assetType === 'ETF' ? 'ETF 深度研究' : 'A 股公司研究');
const evidence = computed(() => (replay.value?.evidenceJson || []).map((item) => safeJson(item, {})));
const effectiveEvidenceCount = computed(() => evidence.value.filter((item) => !item.issueCode).length);
const evidenceSources = computed(() => [...new Set(evidence.value.map((item) => item.sourceType || 'UNKNOWN'))]);
const comparableVersions = computed(() => versions.value.filter((item) => item.id !== report.value?.id));
const comparisonReport = computed(() => versions.value.find((item) => String(item.id) === compareReportId.value) || null);
const comparisonLabel = computed(() => comparisonReport.value ? `V${comparisonReport.value.version}` : '基线');

const bullBearResearch = computed(() => {
  const log = [...taskLogs.value].reverse().find((item) => String(item.stepName).toLowerCase() === 'bull_bear_research');
  const output = safeJson(log?.outputSnapshot, {});
  return output?.research || output?.data?.research || null;
});

const sections = computed(() => reportSections(report.value?.content))
const renderedReport = computed(() => sections.value[0])
const appendix = computed(() => sections.value[1])
const returnLink = ref(null)
async function focusSource(hash) {
  if (!/^#evidence-[1-9]\d*$/.test(hash)) return
  evidenceKeyword.value = ''
  activeSource.value = ''
  await nextTick()
  const target = document.getElementById(hash.slice(1))
  if(target) {
    target.focus({ preventScroll:true })
    target.scrollIntoView({ block:'center' })
  }
}
function findSource(event) {
  const link = event.target.closest('a[href^="#evidence-"]')
  if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  returnLink.value = link
  focusSource(link.hash)
}
function backToText() {
  const link = returnLink.value
  returnLink.value = null
  if(link?.isConnected) {
    link.focus({ preventScroll:true })
    link.scrollIntoView({ block:'center' })
  } else {
    document.querySelector('.paper-column')?.scrollIntoView({ block:'start' })
  }
}

const filteredEvidence = computed(() => {
  const keyword = evidenceKeyword.value.trim().toLowerCase();
  return evidence.value
    .map((item, index) => ({ item, index: index + 1 }))
    .filter(({ item }) => !activeSource.value || (item.sourceType || 'UNKNOWN') === activeSource.value)
    .filter(({ item }) => !keyword || [item.sourceName, item.metricName, evidenceName(item), item.excerpt, item.reportPeriod]
      .some((value) => String(value || '').toLowerCase().includes(keyword)));
});

const buildDiff = (leftText, rightText) => {
  const left = String(leftText || '').split('\n').slice(0, 500);
  const right = String(rightText || '').split('\n').slice(0, 500);
  const table = Array.from({ length: left.length + 1 }, () => new Uint16Array(right.length + 1));
  for (let i = 1; i <= left.length; i += 1) {
    for (let j = 1; j <= right.length; j += 1) {
      table[i][j] = left[i - 1] === right[j - 1]
        ? table[i - 1][j - 1] + 1
        : Math.max(table[i - 1][j], table[i][j - 1]);
    }
  }
  const rows = [];
  let i = left.length;
  let j = right.length;
  while (i > 0 || j > 0) {
    if (i > 0 && j > 0 && left[i - 1] === right[j - 1]) {
      rows.push({ left: left[i - 1], right: right[j - 1], kind: 'same' }); i -= 1; j -= 1;
    } else if (j > 0 && (i === 0 || table[i][j - 1] >= table[i - 1][j])) {
      rows.push({ left: '', right: right[j - 1], kind: 'added' }); j -= 1;
    } else {
      rows.push({ left: left[i - 1], right: '', kind: 'removed' }); i -= 1;
    }
  }
  return rows.reverse();
};

const comparisonTexts = computed(() => [comparisonReport.value, report.value].map(item => stripReportMarkers(item?.content)))
const diffLimited = computed(() => comparisonTexts.value.some(text => text.split('\n').length > 500))
const diffRows = computed(() => buildDiff(...comparisonTexts.value))
const diffStats = computed(() => diffRows.value.reduce((result, row) => {
  if (row.kind === 'added') result.added += 1;
  if (row.kind === 'removed') result.removed += 1;
  return result;
}, { added: 0, removed: 0 }));

let revision = 0
// 异步取回报告、版本、证据与步骤后一起呈现，防止快速切换时混入其他版本。
async function loadReportArchive() {
  const ticket = ++revision
  const id = route.params.reportId
  if (!id) return
  isLoading.value = true
  error.value = ''
  evidenceKeyword.value = activeSource.value = ''
  compareReportId.value = ''
  showComparison.value = false
  returnLink.value = null
  try {
    await getCurrentUser()
    const item = await getReport(id)
    const [related, snapshot, steps] = await Promise.all([
      getThreadReports(item.threadId),
      item.taskId ? getStockReplay(item.taskId) : null,
      item.taskId ? getTaskLogs(item.taskId) : [],
    ])
    if (ticket !== revision) return
    report.value = item
    versions.value = related
    replay.value = snapshot
    taskLogs.value = steps
  } catch (reason) {
    if(ticket === revision) error.value = reason?.message || '无法读取报告，请确认登录状态和报告权限。'
  } finally {
    if(ticket === revision) {
      isLoading.value = false
      if(!error.value) await focusSource(route.hash)
    }
  }
}

const openVersion = (reportId) => {
  if (Number(reportId) !== Number(report.value?.id)) router.push(`/reports/${reportId}`);
};

const formatShortDate = (value) => {
  if (!value) return '—';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? String(value).slice(0, 10) : date.toLocaleDateString('zh-CN');
};
const formatNumber = (value, digits = 2) => value == null ? '—' : Number(value).toFixed(digits).replace(/\.0+$/, '');
const formatCompact = (value) => {
  if (value == null) return '—';
  return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 2 }).format(Number(value));
};
const formatPercent = (value) => value == null ? '—' : `${Number(value).toFixed(2)}%`;
const formatConfidence = (value) => value == null ? '—' : `${Math.round(Number(value) * 100)}%`;
const sourceLabel = (value) => ({
  CNINFO_ANNUAL: '公开年报',
  AUTHORIZED_MARKET: '行情',
  UPLOADED_REPORT: '上传资料',
  PUBLIC_MARKET: '公开网页',
  DATA_PROVIDER: '数据源'
}[value] || value);

watch(() => route.params.reportId, loadReportArchive)
watch(() => route.hash, hash => { if(!isLoading.value) focusSource(hash) })
watch(compareReportId, (value) => { if (!value) showComparison.value = false; });
onMounted(loadReportArchive);
</script>

<style scoped>
.archive-page {
  min-height: 100vh;
  color: #18313a;
  background: #f4f7f5;
  overflow-wrap:anywhere;
  font-family:-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
}
.archive-header { position: sticky; top: 0; z-index: 20; color: #edf5f4; background: #0c332e; }
.archive-header-inner { max-width: 1480px; min-height: 58px; margin: auto; padding: 0 24px; display: grid; grid-template-columns: 1fr auto 1fr; align-items: center; }
.back-link { color: #b8c9cc; text-decoration: none; display: inline-flex; align-items: center; gap: 8px; font-size:14px; }
.back-link:hover { color: white; }
.archive-brand { display: flex; align-items: center; gap: 10px; }
.archive-brand b {font-size:20px; letter-spacing:-.65px;font-weight:650;}
.archive-brand img{border-radius:7px;}
.single-note{font-size:13px;line-height:1.6;color:#53695e;margin:0 16px 18px;}
.source-back {color:var(--fs-green);font-size:13px;font-weight:550;}
.source-back:hover{text-decoration:underline}
.inline-back{float:right;margin-top:10px;}
.evidence-list li:not(:focus-within) .inline-back{display:none;}
.evidence-rail .rail-heading{display:flex;align-items:center;justify-content:space-between;}
.paper-column {scroll-margin-top:74px;}
.archive-page :is(button,select,a,summary):focus-visible {outline:2px solid #289574;outline-offset:2px;}

.header-status { justify-self: end; display: flex; align-items: center; gap: 7px; color: #b8c9cc; font-size:13px; }
.status-dot { width: 7px; height: 7px; border-radius: 50%; background: #c15b49; box-shadow: 0 0 0 4px rgba(193, 91, 73, .12); }
.status-dot.is-pass { background: #64a996; box-shadow: 0 0 0 4px rgba(100, 169, 150, .12); }
.archive-main { max-width: 1580px; margin: auto; padding: 28px 24px 64px; }
.identity-strip{display:flex;align-items:center;justify-content:space-between;gap:28px;padding:0 0 4px;}
.eyebrow, .section-kicker span{font-size:13px;color:#53695e;margin-bottom:7px}
.identity-primary h1{font-size:clamp(26px,2.4vw,34px);line-height:1.3;letter-spacing:-.8px;color:var(--fs-ink);font-weight:650;}
.identity-primary > p:last-child {margin-top:6px;color:#52665e;font-size:14px;}
.identity-metrics { min-width: 420px; display:grid;grid-template-columns: repeat(3,1fr) auto; }
.identity-metrics div { padding:0 20px; border-left:1px solid #cedbd4; }
.identity-metrics dt { color:#52665e;font-size:13px; }
.identity-metrics dd { margin:4px 0 0;color:#233e34;font:600 19px var(--fs-numeric); font-variant-numeric:tabular-nums; }

.signal-band, .debate-ledger { margin-top: 24px; padding: 20px 22px; background: rgba(249, 251, 250, .92); border: 1px solid #bcc9cc; box-shadow: 0 12px 36px rgba(9, 26, 34, .05); }
.section-kicker { display: flex; align-items: end; justify-content: space-between; gap: 20px; padding-bottom: 12px; border-bottom: 1px solid #d2dcde; }
.section-kicker h2, .rail-heading h2, .paper-toolbar h2 { margin: 0; color: #18313a; font: 500 20px ui-serif, Georgia, serif; }
.section-kicker p { max-width: 620px; margin: 0; color: #718287; font-size: 11px; text-align: right; }
.etf-ledger { margin: 4px 0 0; padding-top: 14px; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)) 2fr; gap: 1px; background: #cad4d6; border: 1px solid #cad4d6; }
.etf-ledger div { min-width: 0; padding: 10px 12px; background: #f7f9f8; }
.etf-ledger dt { color: #7b8b90; font-size: 9px; letter-spacing: .08em; }
.etf-ledger dd { margin: 5px 0 0; overflow: hidden; color: #233d46; font-size: 12px; font-weight: 650; text-overflow: ellipsis; white-space: nowrap; }
.debate-heading { align-items: center; }
.debate-columns { display: grid; grid-template-columns: 1fr 1fr; gap: 1px; margin-top: 16px; background: #c7d2d4; border: 1px solid #c7d2d4; }
.debate-side { padding: 18px; background: #f8faf9; }
.debate-side header { display: grid; grid-template-columns: auto 1fr auto; align-items: center; gap: 8px; padding-bottom: 12px; border-bottom: 2px solid #c15b49; }
.bear-side header { border-color: #2f7d6d; }
.debate-side header b { font-family: ui-serif, Georgia, serif; }
.debate-side header small { color: #7c8c91; font: 700 9px ui-monospace, monospace; letter-spacing: .14em; }
.debate-side ol { margin: 0; padding: 0; list-style: none; }
.debate-side li { padding: 13px 0 10px; border-bottom: 1px solid #dbe2e3; }
.debate-side strong { color: #29434c; font-size: 12px; }
.debate-side p { margin: 5px 0 8px; color: #566b72; font-size: 12px; line-height: 1.65; }
.claim-meta { display: flex; gap: 6px; }
.claim-meta span, .claim-meta a { color: #826d43; font: 700 9px ui-monospace, monospace; text-decoration: none; }
.archive-grid {display:grid;grid-template-columns:190px minmax(0,1fr) 320px;gap:18px;align-items:start;margin-top:24px;}
.version-rail, .evidence-rail, .paper-column { min-width:0;background:#fff;border:1px solid var(--fs-edge); }
.version-rail, .evidence-rail {position:sticky;top:82px;max-height:calc(100dvh - 104px);overflow:auto;}
.rail-heading, .paper-toolbar{padding:18px 19px;border-bottom:1px solid var(--fs-edge); }
.rail-heading h2,.paper-toolbar h2 {font:inherit; font-size:16px;font-weight:650;}
.version-rail nav {padding:8px;}
.version-ticket {width:100%;padding:12px;display:grid;grid-template-columns:auto 1fr;gap:4px 8px;text-align:left;border:0;border-radius:7px;background:transparent;color:#50675d;cursor:pointer;}
.version-ticket:hover {background:#f2f8f5;}
.version-ticket.active {color:#154437;background:#e9f5ed;}
.version-ticket span {font:600 15px var(--fs-mono);}
.version-ticket b {justify-self:end;color:#146552;font-size:12px;}
.version-ticket small {grid-column:1 / -1;font-size:13px;}
.compare-select {display:block;margin:8px 12px;padding-top:12px;border-top:1px solid var(--fs-edge);}
.compare-select span {display:block;margin-bottom:6px;color:#51655a;font-size:13px}
.compare-select select {width:100%;min-height:36px;border:1px solid #bdcacc;background:#fff;color:#29434c;font-size:13px;border-radius:7px;}
.compare-toggle {width:calc(100% - 24px);min-height:36px;margin:6px 12px 14px;display:flex;align-items:center;justify-content:center;gap:7px;border-radius:7px;background:var(--fs-green);color:white;font-size:13px;}
.compare-toggle:disabled {opacity:.45;cursor:not-allowed;}
.paper-toolbar {display:flex;align-items:center;justify-content:space-between;}
.diff-stats{display:flex;gap:8px;font:600 13px var(--fs-mono);}
.diff-stats .removed {color:#a24c40;}.diff-stats .added {color:#287363;}
.archive-paper {min-height:640px;color:#2c4148;}
.archive-paper :deep(h1) {margin:0 0 22px;color:var(--fs-ink);font:inherit;font-size:25px;font-weight:650;border:0;padding:0;}
.archive-paper :deep(h2) {margin:30px 0 13px;font:inherit;color:#163a2e;font-size:19px;font-weight:650;border:0;padding:0;}
.archive-paper :deep(h3) {margin-top:26px;color:#285343;font-size:16px;font-weight:600;}
.archive-paper :deep(p), .archive-paper :deep(li) {font-size:15px;line-height:1.9;}
.archive-paper :deep(blockquote) {margin:12px 0;padding:0;border:none;background:none;}
.archive-paper :deep(blockquote p){font-size:14px;color:#53695e;margin:6px 0;}
.archive-paper :deep(a) {color:var(--fs-green);text-decoration-color:#a9c3c8;text-underline-offset:3px;}

.diff-view { max-height: 76vh; overflow: auto; background: #fff; }
.diff-head, .diff-row { display: grid; grid-template-columns: 1fr 1fr; }
.diff-head { position: sticky; top: 0; z-index: 2; color: #dce8e7; background: #18313a; font: 700 10px ui-monospace, monospace; letter-spacing: .08em; }
.diff-head span, .diff-row pre { min-width: 0; margin: 0; padding: 8px 12px; border-right: 1px solid #d8e0e2; }
.diff-row pre { overflow-wrap: anywhere; color: #4b6067; font: 11px/1.55 ui-monospace, monospace; white-space: pre-wrap; }
.diff-row.removed pre:first-child { background: #fff0ed; color: #914439; }.diff-row.removed pre:last-child { background: #fafafa; }
.diff-row.added pre:last-child { background: #eaf6f2; color: #246756; }.diff-row.added pre:first-child { background: #fafafa; }
.evidence-search {margin:14px;padding:0 10px;min-height:38px;display:flex;align-items:center;gap:7px;border:1px solid #c3d3ca;border-radius:7px;background:white;}
.evidence-search input {min-width:0;width:100%;border:0;outline:0;color:#314a52;font-size:14px;}
.evidence-search input::placeholder {color:#636f67;}
.source-filters {display:flex;flex-wrap:wrap;gap:6px;padding:0 14px 13px;}
.source-filters button {padding:5px 10px;border-radius:6px;background:#f4f7f5;color:#54675f;font-size:13px;cursor:pointer;}
.source-filters button.active {color:#075442;background:#ddf2e9;}
.evidence-list {margin:0;padding:0 14px 16px;list-style:none;}
.evidence-list li {scroll-margin-top:90px;margin-top:9px;padding:13px;background:#fff;border:1px solid var(--fs-edge);border-radius:8px;}
.evidence-list li:target {outline:2px solid #398373;}
.evidence-list li.invalid {border-color:#c15b49;}
.evidence-id {display:flex;align-items:center;justify-content:space-between;font-size:12px;color:var(--fs-green);}
.evidence-id b {font:600 13px var(--fs-mono);}
.evidence-list > li > strong {display:block;margin-top:9px;color:#243e47;font-size:14px;}
.evidence-list p {margin:5px 0 10px;color:#4b6258;font-size:13px;line-height:1.65;}
.evidence-list dl {margin:0;padding-top:7px;border-top:1px solid #e0e6e7;}
.evidence-list dl div {display:grid;grid-template-columns:36px 1fr;gap:6px;margin-top:4px;font-size:12px;}
.evidence-list dt {color:#53665e;}.evidence-list dd {margin:0;color:#4f646b;overflow-wrap:anywhere;}
.evidence-list a {margin-top:10px;display:inline-flex;align-items:center;gap:5px;color:var(--fs-green);font-size:13px;text-decoration:none;}
.evidence-list a:hover{text-decoration:underline}
.empty-evidence {padding:24px;color:#53665e;font-size:14px;text-align:center;}

.state-panel { min-height: 70vh; display: grid; place-content: center; justify-items: center; color: #60757b; text-align: center; }
.state-panel h1 { margin: 12px 0 4px; color: #243d46; font-family: ui-serif, Georgia, serif; }.state-panel p { max-width: 480px; }
.state-panel.is-error svg { color: #b65343; }.primary-link { margin-top: 10px; padding: 9px 14px; color: white; background: #18313a; text-decoration: none; font-size: 12px; }
.spin { animation: spin 1s linear infinite; } @keyframes spin { to { transform: rotate(360deg); } }
@media (max-width: 1180px) {
  .archive-grid { grid-template-columns: 170px minmax(0, 1fr); }
  .evidence-rail { position: static; grid-column: 1 / -1; max-height: none; }
  .evidence-list { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; }
  .evidence-list li { margin: 0; }
}
@media (max-width: 820px) {
  .archive-header-inner { grid-template-columns: 1fr auto; padding: 0 14px; }.archive-brand { display: none; }
  .archive-main { padding: 18px 12px 42px; }.identity-strip { align-items: start; flex-direction: column; }
  .identity-metrics { width: 100%; min-width: 0; }.identity-metrics div { padding: 0 8px; }.identity-metrics {grid-template-columns:1fr 1fr 1fr auto;}.identity-metrics dd{font-size:14px;}
  .section-kicker { align-items: start; flex-direction: column; }.section-kicker p { text-align: left; }
  .etf-ledger { grid-template-columns: 1fr 1fr; }.etf-ledger .benchmark { grid-column: 1 / -1; }
  .debate-columns { grid-template-columns: 1fr; }.archive-grid { grid-template-columns: minmax(0,1fr); }
  .version-rail, .evidence-rail { position: static; max-height: none; }.version-rail nav { display: flex; overflow-x: auto; }
  .version-ticket { min-width: 130px; }.evidence-list { grid-template-columns: 1fr; }
  .archive-paper { padding: 24px 18px; }.diff-row pre { font-size: 12px; padding: 7px; }
}
.archive-grid > * {min-width:0;border-radius:10px;}
.archive-paper {background:#fff;padding:clamp(18px,3vw,40px);border-radius:0 0 10px 10px;}
.archive-paper :deep(table){display:block;width:fit-content;max-width:100%;overflow:auto;box-shadow:none}
.archive-paper :deep(th),.archive-paper :deep(td){white-space:nowrap;padding:10px 12px;}
.archive-paper :deep(a[href^="#evidence-"]){padding:2px 4px;border-radius:4px;background:#e4f6ee;color:#0b6955;text-decoration:none;font-size:12px;margin-inline:2px;}
.archive-paper summary{color:#0b6955;font-size:14px;font-weight:600;cursor:pointer;border-top:1px solid #dae5df;padding-top:17px;}
.evidence-list li:focus{outline:2px solid #398373;background:#f4fdf8;}
.evidence-search:focus-within{outline:2px solid #398373;}
@media (max-width:820px){
 .identity-strip{gap:20px}
 .archive-grid{gap:14px;margin-top:17px}
 .archive-paper :deep(h1){font-size:24px}
 .paper-column{overflow-wrap:anywhere}
 .version-rail:has(.version-ticket:only-child){display:none}
 .evidence-list{grid-template-columns:minmax(0,1fr)}
}
@media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
</style>
