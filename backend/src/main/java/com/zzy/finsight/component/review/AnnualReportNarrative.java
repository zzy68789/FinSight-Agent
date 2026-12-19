package com.zzy.finsight.component.review;

import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import com.zzy.finsight.domain.stock.FinancialMetricResult;
import com.zzy.finsight.domain.stock.FinancialRiskAssessment;
import com.zzy.finsight.domain.stock.FinancialSnapshot;

import java.math.RoundingMode;
import java.util.List;
import java.util.stream.Collectors;

import static com.zzy.finsight.domain.stock.metric.FinancialMetricInputNames.*;

/** 基于当次冻结证据生成年度对照，所有数值和引用均来自快照，不二次读目录。 */
final class AnnualReportNarrative {
    private final FinancialSnapshot snapshot;
    private final List<FinancialMetricResult> metrics;

    private AnnualReportNarrative(FinancialSnapshot snapshot, List<FinancialMetricResult> metrics) {
        this.snapshot = snapshot;
        this.metrics = metrics;
    }

    /** 按同一年度呈现利润与现金回收的分歧，避免把同步变动解释为因果关系。 */
    static String write(FinancialSnapshot snapshot, List<FinancialMetricResult> metrics, FinancialRiskAssessment risk) {
        var report = new AnnualReportNarrative(snapshot, metrics);
        String year = snapshot.reportPeriod().substring(0, 4);
        StringBuilder text = new StringBuilder("# ").append(snapshot.subject().companyName()).append(" · ")
                .append(year).append(" 年报对照\n\n")
                .append("> 仅作研究辅助，不构成投资建议。\n\n")
                .append(report.bridge())
                .append("## 利润与经营现金流\n\n")
                .append(report.comparison()).append("\n\n")
                .append(period(year)).append("\n\n")
                .append("| 指标 | 本期 | 上年同期 | 同比 | 原始证据 |\n|:--|--:|--:|--:|:--|\n")
                .append(report.row("营业收入", "营收同比", OPERATING_REVENUE, OPERATING_REVENUE_PRIOR))
                .append(report.row("归母净利润", "归母净利润同比", NET_PROFIT, NET_PROFIT_PRIOR))
                .append(report.row("经营现金流净额", "经营现金流净额同比", OPERATING_CASH_FLOW, OPERATING_CASH_FLOW_PRIOR))
                .append("\n## 收入口径\n\n")
                .append("营业收入为 ").append(report.amount(OPERATING_REVENUE)).append("，营业总收入为 ")
                .append(report.amount("TOTAL_REVENUE")).append("。本报告使用前者计算收入增速与毛利率。")
                .append(report.refs(List.of(OPERATING_REVENUE, "TOTAL_REVENUE"))).append("\n\n")
                .append("## 盈利能力与财务结构\n\n");
        for (var m : metrics) {
            if (m.metricName().endsWith("同比") || isBridgeMetric(m.metricName())) continue;
            text.append("- ").append(m.metricName()).append(" 为 ").append(m.displayValue())
                    .append("，按").append(m.formula()).append("计算。").append(report.refs(m.evidenceRefs())).append("\n");
        }
        text.append("\n## 证据边界与待查事项\n\n")
                .append("本次仅使用一份年度报告的合并报表摘录。经营现金流与归母净利润的合并范围、确认时点存在差异。")
                .append("要解释差异，请继续核对现金流量表补充资料中的存货、经营性应收和应付项目。")
                .append("现有数字不能单独证明变动原因。\n\n");
        if (risk != null) {
            text.append("风险附录沿用系统的规则评分。该年报没有提供本次所需的实时行情、市场情绪和新闻证据，")
                    .append("缺失项不能按低风险解读。\n\n");
        }
        return text.toString();
    }

    static final String BRIDGE_HEADING = "## 归母净利润变动拆解";

    /** 分解指标单独成表，避免在正文重复列出影响数。 */
    static boolean isBridgeMetric(String name) {
        return name.equals("归母净利润变动额") || name.startsWith("先换");
    }

    /** 按两条路径展示同一总差额，明确交互项的顺序依赖和舍入限制。 */
    private String bridge() {
        if (metrics.stream().noneMatch(m -> isBridgeMetric(m.metricName()))) return "";
        var total = metric("归母净利润变动额");
        return BRIDGE_HEADING + "\n\n归母净利润变动额为 " + total.displayValue() + "。" + refs(total.evidenceRefs())
                + "\n\n| 替换顺序 | 收入项 | 利润率项 | 原始证据 |\n|:--|--:|--:|:--|\n"
                + path("先换收入") + path("先换利润率")
                + "\n归母净利率按归母净利润除以营业收入计算。两个因素同时变化时，交互项归给后替换的因素。"
                + "两条路径的总变动一致，分项独立舍入后可能有尾差。算术分解不能证明经营原因。\n\n";
    }

    private String path(String label) {
        return "| " + label + " | " + metric(label + "的收入项").displayValue() + " | "
                + metric(label + "的利润率项").displayValue() + " | "
                + refs(List.of(OPERATING_REVENUE, OPERATING_REVENUE_PRIOR, NET_PROFIT, NET_PROFIT_PRIOR)) + " |\n";
    }

    /** 优先回答同向、背离或缺证，不把降幅更大表述为现金流为负。 */
    private String comparison() {
        var profit = metric("归母净利润同比");
        var cash = metric("经营现金流净额同比");
        return "**" + direction(profit, cash) + "**\n\n归母净利润同比 " + profit.displayValue() + refs(profit.evidenceRefs())
                + "，经营现金流净额同比 " + cash.displayValue() + "。" + refs(cash.evidenceRefs());
    }

    /** 报告期与权益口径在正文和审查中使用同一解释。 */
    static String period(String year) {
        return "报告期口径为 " + year + " 年全年及本年报上年比较列，使用合并报表。"
                + "净利润按归母口径，净利率与 ROE 同样使用归母净利润。ROE 按期初期末平均权益估算，"
                + "与公告中的加权平均净资产收益率计算方式不同。";
    }

    /** 只依赖两项已计算的同比值给出方向判断。 */
    static String direction(FinancialMetricResult profit, FinancialMetricResult cash) {
        if (profit.value() == null || cash.value() == null) return "缺少可比的上年数据，无法判断变化方向。";
        int p = profit.value().signum();
        int c = cash.value().signum();
        String headline;
        if (p * c < 0) headline = p > 0 ? "归母净利润增加，经营现金流净额却减少。" : "归母净利润减少，经营现金流净额却增加。";
        else if (p == 0 || c == 0) headline = "按展示精度，至少一项与上年持平。";
        else if (p < 0) headline = "两项均减少。";
        else headline = "两项均增加。";
        return headline;
    }

    private String row(String label, String change, String current, String prior) {
        return "| " + label + " | " + amount(current) + " | " + amount(prior) + " | "
                + metric(change).displayValue() + " | " + refs(List.of(current, prior)) + " |\n";
    }

    private FinancialMetricResult metric(String name) {
        return metrics.stream().filter(m -> m.metricName().equals(name)).findFirst().orElseThrow();
    }

    private String amount(String name) {
        return snapshot.evidenceItems().stream().filter(FinancialEvidenceItem::effective)
                .filter(item -> name.equals(item.metricName()) && item.normalizedValue() != null)
                .findFirst().map(item -> item.normalizedValue().movePointLeft(8)
                        .setScale(2, RoundingMode.HALF_UP).toPlainString() + " 亿元").orElse("数据缺失");
    }

    private String refs(List<String> names) {
        return java.util.stream.IntStream.range(0, snapshot.evidenceItems().size())
                .filter(i -> snapshot.evidenceItems().get(i).effective()
                        && names.contains(snapshot.evidenceItems().get(i).metricName()))
                .mapToObj(i -> "[E" + (i + 1) + "]").collect(Collectors.joining());
    }
}
