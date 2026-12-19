package com.zzy.finsight.component.review;

import com.zzy.finsight.component.analysis.FinancialMetricEngine;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import com.zzy.finsight.domain.stock.FinancialMetricResult;
import com.zzy.finsight.domain.stock.FinancialSnapshot;

import java.math.RoundingMode;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.regex.Pattern;

import static com.zzy.finsight.domain.stock.metric.FinancialMetricInputNames.*;

/**
 * 专用于冻结年报模板的逐行校验器。只信任快照中的原值，独立复算指标并核对展示精度、期间和引用。
 * 正文不允许任意新增数字，其他模式仍由通用数字审查处理。
 */
public final class AnnualReportAudit {
    private static final String APPENDIX = "## 引用与数据快照";
    private static final Pattern NUMBER = Pattern.compile("[0-9０-９%％]|\\[E");
    private static final Pattern REFERENCE = Pattern.compile("\\[E[0-9]+]");
    private static final Set<String> PRIOR = Set.of(OPERATING_REVENUE_PRIOR, NET_PROFIT_PRIOR,
            OPERATING_CASH_FLOW_PRIOR, BEGINNING_EQUITY);
    private static final Set<String> CURRENT = Set.of(OPERATING_REVENUE, NET_PROFIT, OPERATING_CASH_FLOW,
            OPERATING_COST, ENDING_EQUITY, TOTAL_ASSETS, TOTAL_LIABILITIES, "TOTAL_REVENUE");
    private static final FinancialMetricEngine ENGINE = new FinancialMetricEngine();

    private final FinancialSnapshot snapshot;
    private final List<String> lines;
    private final List<Issue> issues = new ArrayList<>();
    private final Set<Integer> checked = new HashSet<>();
    private final Map<String, FinancialEvidenceItem> inputs = new HashMap<>();
    private final Map<String, FinancialMetricResult> calculations = new LinkedHashMap<>();
    private final int boundary;
    private int checks;

    /**
     * 一处需要复核的差异，行号从一开始，零表示缺行或快照异常。
     * @param line 行号
     * @param code 稳定分类
     * @param label 校验项目
     * @param actual 当前行内容
     * @param expected 从快照独立复算得到的预期内容
     */
    public record Issue(int line, String code, String label, String actual, String expected) {}

    /**
     * @param checked 已执行的校验项数量
     * @param issues 所有不匹配项目
     */
    public record Result(int checked, List<Issue> issues) {
        public Result {
            issues = List.copyOf(issues);
        }
    }

    private AnnualReportAudit(String report, FinancialSnapshot snapshot) {
        this.snapshot = snapshot;
        this.lines = report.lines().map(String::strip).toList();
        this.boundary = lines.indexOf(APPENDIX);
    }

    /** 对草稿直接使用当时冻结的原始数据，重新推导全部指标。 */
    public static Result replay(String report, FinancialSnapshot snapshot) {
        return perform(report, snapshot, null, true);
    }

    /** 重新计算整份报告，不调用模型、行情源或实时目录。 */
    public static Result check(String report, FinancialSnapshot snapshot, List<FinancialMetricResult> metrics) {
        return perform(report, snapshot, metrics, false);
    }

    /** 正式审查额外比对运行时提交的指标，草稿重放仅依赖已冻结的证据。 */
    private static Result perform(String report, FinancialSnapshot snapshot, List<FinancialMetricResult> metrics,
                                  boolean replay) {
        var audit = new AnnualReportAudit(report == null ? "" : report, snapshot);
        if (!audit.index(metrics, replay)) {
            return new Result(1, List.of(new Issue(0, "FILING_INPUT", "证据或计算结果不完整",
                    "", "须为同一年度的有效年报、指定比较列和可复算的指标")));
        }
        if (audit.boundary <= 0 || audit.boundary != audit.lines.lastIndexOf(APPENDIX)) {
            return new Result(1, List.of(new Issue(0, "FILING_STRUCTURE", "引用附录缺失或重复", "", APPENDIX)));
        }
        audit.review();
        return new Result(audit.checks, audit.issues);
    }

    /** 一项证据仅属于一个期间。即使数值相同，字段、计算依赖或起止年度不同也须拦截。 */
    private boolean index(List<FinancialMetricResult> supplied, boolean replay) {
        if (snapshot == null || snapshot.subject() == null || !"filing".equals(snapshot.searchMode())
                || snapshot.reportPeriod() == null || !snapshot.reportPeriod().matches("20\\d{2}1231")
                || snapshot.subject().isEtf() || snapshot.evidenceItems().size() != PRIOR.size() + CURRENT.size()) return false;
        String prior = (Integer.parseInt(snapshot.reportPeriod().substring(0, 4)) - 1) + "1231";
        for (var item : snapshot.evidenceItems()) {
            String key = item.metricName();
            if (!item.effective() || !"CNINFO_ANNUAL".equals(item.sourceType()) || key == null
                    || item.normalizedValue() == null || item.rawValue() == null
                    || inputs.putIfAbsent(key, item) != null) return false;
            if (PRIOR.contains(key)) {
                if (!prior.equals(item.reportPeriod())) return false;
            } else if (!CURRENT.contains(key) || !snapshot.reportPeriod().equals(item.reportPeriod())) return false;
        }
        var results = lines.contains(AnnualReportNarrative.BRIDGE_HEADING)
                ? ENGINE.computeWithProfitBridge(snapshot) : ENGINE.compute(snapshot);
        for (var metric : results) {
            if (!"OK".equals(metric.status()) || metric.value() == null) return false;
            calculations.put(metric.metricName(), metric);
        }
        if (replay) return true;
        if (supplied == null || supplied.size() != calculations.size()) return false;
        var seen = new HashSet<String>();
        for (var value : supplied) {
            var expected = calculations.get(value.metricName());
            if (expected == null || !seen.add(value.metricName()) || !"OK".equals(value.status())
                    || !expected.displayValue().equals(value.displayValue())
                    || !expected.formula().equals(value.formula()) || !expected.formulaVersion().equals(value.formulaVersion())
                    || !expected.evidenceRefs().equals(value.evidenceRefs()) || value.value() == null
                    || expected.value().compareTo(value.value()) != 0) return false;
        }
        return true;
    }

    /** 表格按固定列核对，同一行出现两项事实时各自保留完整的证据集合。 */
    private void review() {
        String year = snapshot.reportPeriod().substring(0, 4);
        body("# ", "主体与年度", "# " + snapshot.subject().companyName() + " · " + year + " 年报对照");
        body("报告期口径", "报告期", AnnualReportNarrative.period(year));
        if (calculations.containsKey("归母净利润变动额")) reviewBridge();
        body("| 指标", "表格期间", "| 指标 | 本期 | 上年同期 | 同比 | 原始证据 |");
        row("营业收入", OPERATING_REVENUE, OPERATING_REVENUE_PRIOR, "营收同比");
        row("归母净利润", NET_PROFIT, NET_PROFIT_PRIOR, "归母净利润同比");
        row("经营现金流净额", OPERATING_CASH_FLOW, OPERATING_CASH_FLOW_PRIOR, "经营现金流净额同比");
        var profit = calculations.get("归母净利润同比");
        var cash = calculations.get("经营现金流净额同比");
        body("**", "变化方向", "**" + AnnualReportNarrative.direction(profit, cash) + "**");
        body("归母净利润同比", "利润与现金流同比", "归母净利润同比 " + profit.displayValue() + refs(profit.evidenceRefs())
                + "，经营现金流净额同比 " + cash.displayValue() + "。" + refs(cash.evidenceRefs()));
        body("营业收入为", "收入口径", "营业收入为 " + amount(OPERATING_REVENUE) + "，营业总收入为 "
                + amount("TOTAL_REVENUE") + "。本报告使用前者计算收入增速与毛利率。"
                + refs(List.of(OPERATING_REVENUE, "TOTAL_REVENUE")));
        for (var metric : calculations.values()) {
            String name = metric.metricName();
            String references = refs(metric.evidenceRefs());
            if (!name.endsWith("同比") && !AnnualReportNarrative.isBridgeMetric(name)) {
                body("- " + name + " 为 ", name, "- " + name + " 为 " + metric.displayValue() + "，按"
                        + metric.formula() + "计算。" + references);
            }
            appendix("- " + name + "：", name + "公式", "- " + name + "：OK，" + metric.formula()
                    + "，" + metric.displayValue() + " " + references);
        }
        int index = 0;
        for (var item : snapshot.evidenceItems()) {
            String label = "[E" + (++index) + "]";
            appendix("- " + label, label + " 原件与页码", "- " + label + " " + item.excerpt()
                    + " [查看原件](" + item.url() + ")");
        }
        // 风险附录是单独的规则评分，不能将阈值或权重作为报告正文的财务证据。
        for (int i = 0; i < lines.size(); i++) {
            if (checked.contains(i)) continue;
            String line = lines.get(i);
            if (i < boundary && NUMBER.matcher(line).find() || i > boundary && line.contains("[E")) {
                checks++;
                issues.add(new Issue(i + 1, "FILING_UNBOUND", "无法绑定至年报模板的数字或引用", line, ""));
            }
        }
    }

    /** 两种替换顺序必须能回到同一组原表，列位置不能互换。 */
    private void reviewBridge() {
        var total = calculations.get("归母净利润变动额");
        body("归母净利润变动额为", "利润总变动", "归母净利润变动额为 " + total.displayValue() + "。" + refs(total.evidenceRefs()));
        body("| 替换顺序", "分解表列名", "| 替换顺序 | 收入项 | 利润率项 | 原始证据 |");
        for (String path : List.of("先换收入", "先换利润率")) {
            String scale = calculations.get(path + "的收入项").displayValue();
            String rate = calculations.get(path + "的利润率项").displayValue();
            body("| " + path + " |", path, "| " + path + " | " + scale + " | " + rate + " | "
                    + refs(List.of(OPERATING_REVENUE, OPERATING_REVENUE_PRIOR, NET_PROFIT, NET_PROFIT_PRIOR)) + " |");
        }
    }

    private void row(String label, String current, String prior, String change) {
        body("| " + label + " |", label + "对照行", "| " + label + " | " + amount(current) + " | " + amount(prior)
                + " | " + calculations.get(change).displayValue() + " | " + refs(List.of(current, prior)) + " |");
    }

    private String amount(String key) {
        return inputs.get(key).normalizedValue().movePointLeft(8).setScale(2, RoundingMode.HALF_UP).toPlainString() + " 亿元";
    }

    private String refs(List<String> names) {
        var evidence = snapshot.evidenceItems();
        var refs = new StringBuilder();
        for (int i = 0; i < evidence.size(); i++) {
            if (names.contains(evidence.get(i).metricName())) refs.append("[E").append(i + 1).append("]");
        }
        return refs.toString();
    }

    private void body(String prefix, String label, String expected) {
        verify(prefix, label, expected, 0, boundary);
    }

    private void appendix(String prefix, String label, String expected) {
        verify(prefix, label, expected, boundary + 1, lines.size());
    }

    /** 每个模板位置必须恰好出现一次。重复行会进入后续未绑定项检查。 */
    private void verify(String prefix, String label, String expected, int start, int end) {
        checks++;
        for (int i = start; i < end; i++) {
            String actual = lines.get(i);
            if (!actual.startsWith(prefix) || !checked.add(i)) continue;
            if (!actual.equals(expected)) {
                boolean refsOnly = REFERENCE.matcher(actual).replaceAll("").equals(REFERENCE.matcher(expected).replaceAll(""));
                issues.add(new Issue(i + 1, refsOnly ? "FILING_CITATION" : "FILING_VALUE", label, actual, expected));
            }
            return;
        }
        issues.add(new Issue(0, "FILING_MISSING", label, "", expected));
    }
}
