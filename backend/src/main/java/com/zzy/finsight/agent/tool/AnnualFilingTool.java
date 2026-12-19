package com.zzy.finsight.agent.tool;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.component.filing.FilingCatalog;
import com.zzy.finsight.domain.filing.AnnualFiling;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import org.springframework.stereotype.Component;

import java.math.BigDecimal;
import java.util.List;
import java.util.Map;

import static com.zzy.finsight.domain.stock.metric.FinancialMetricInputNames.*;

/** 只读年报工具。请求锁定证券、年度与截止日，模型不能改写这些条件。 */
@Component
public final class AnnualFilingTool implements ResearchTool<NoToolArguments> {
    public static final String NAME = "get_annual_filing";
    public static final String SOURCE = "CNINFO_ANNUAL";
    private final FilingCatalog catalog;

    public AnnualFilingTool(FilingCatalog catalog) {
        this.catalog = catalog;
    }

    @Override
    public String name() {
        return NAME;
    }

    @Override
    public String description() {
        return "读取选定年度且截至研究日已披露的合并财报，返回当期、同期及原件页码。";
    }

    @Override
    public boolean producesEvidence() {
        return true;
    }

    @Override
    public ToolDefinition definition() {
        return new ToolDefinition(NAME, description(), false, true, true, true,
                List.of(), Map.of("evidence", "FinancialEvidenceItem[]", "effectiveCount", "integer"));
    }

    @Override
    public NoToolArguments decode(Map<String, Object> arguments, ObjectMapper mapper) {
        return ToolDecoders.noArguments(arguments);
    }

    /** 手动选择不存在的年度时不回退，不调用行情或网页工具弥补缺口。 */
    @Override
    public ToolResult execute(ToolContext context, NoToolArguments arguments) {
        var request = context.request();
        if (context.subject() == null || !"filing".equals(request.searchMode())) {
            return ToolResult.failure("须先选择年报模式并解析证券", "FILING_CONTEXT_REQUIRED", false);
        }
        String ticker = context.subject().ticker();
        var selected = request.filingYear() == null
                ? catalog.latest(ticker, request.asOfDate())
                : catalog.find(ticker, request.filingYear(), request.asOfDate());
        List<FinancialEvidenceItem> evidence = selected.map(this::evidence).orElse(List.of());
        String summary = selected.map(f -> f.title() + "，已取得 " + evidence.size() + " 条可回溯证据")
                .orElse("DATA_MISSING：截止日尚未披露所选年报，或该公司与年度未收录");
        return ToolResult.success(summary, new ToolPayload.Evidence(
                SOURCE, "", evidence, null, List.of(), null, evidence.size(), evidence.size()));
    }

    /** 指标输入来自同一张年报；上年同期和年初权益使用比较列，归母与合并净利润不混用。 */
    private List<FinancialEvidenceItem> evidence(AnnualFiling f) {
        return List.of(
                item(f, "revenue", OPERATING_REVENUE, "营业收入", false),
                item(f, "revenue", OPERATING_REVENUE_PRIOR, "营业收入", true),
                item(f, "profit", NET_PROFIT, "归母净利润", false),
                item(f, "profit", NET_PROFIT_PRIOR, "归母净利润", true),
                item(f, "cash", OPERATING_CASH_FLOW, "经营活动产生的现金流量净额", false),
                item(f, "cash", OPERATING_CASH_FLOW_PRIOR, "经营活动产生的现金流量净额", true),
                item(f, "cost", OPERATING_COST, "营业成本（减项金额）", false),
                item(f, "equity", BEGINNING_EQUITY, "归母净资产", true),
                item(f, "equity", ENDING_EQUITY, "归母净资产", false),
                item(f, "assets", TOTAL_ASSETS, "总资产", false),
                item(f, "liabilities", TOTAL_LIABILITIES, "负债合计", false),
                item(f, "totalRevenue", "TOTAL_REVENUE", "营业总收入", false));
    }

    /** 保持原表量纲用于回查，只有标准化金额进入计算引擎。 */
    private FinancialEvidenceItem item(AnnualFiling f, String id, String field, String label, boolean prior) {
        var row = f.rows().get(id);
        String raw = prior ? row.prior() : row.current();
        int year = prior ? f.year() - 1 : f.year();
        String excerpt = year + " 年" + label + " " + raw + " " + f.unit()
                + "（合并报表，PDF 第 " + row.page() + " 页，" + f.published() + " 披露）";
        return new FinancialEvidenceItem(SOURCE, f.title(), f.url() + "#page=" + row.page(), row.page(),
                year + "1231", field, new BigDecimal(raw), f.yuan(raw), excerpt,
                BigDecimal.ONE, f.published().atStartOfDay(), "");
    }
}
