package com.zzy.finsight.domain.stock.metric;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * 集中维护金融指标定义及目录版本。
 */
public class MetricDefinitionCatalog {
    public static final String CATALOG_VERSION = "financial-metrics-v5-profit-bridge";

    private final Map<String, MetricDefinition> definitions;

    public MetricDefinitionCatalog() {
        Map<String, MetricDefinition> items = new LinkedHashMap<>();
        register(items, "revenue_yoy", "营收同比", "（本期营业收入 - 上年同期营业收入）/ 上年同期营业收入",
                FinancialMetricInputNames.OPERATING_REVENUE, FinancialMetricInputNames.OPERATING_REVENUE_PRIOR);
        register(items, "profit_yoy", "归母净利润同比", "（本期归母净利润 - 同期归母净利润）/ 同期归母净利润",
                FinancialMetricInputNames.NET_PROFIT, FinancialMetricInputNames.NET_PROFIT_PRIOR);
        register(items, "cash_yoy", "经营现金流净额同比", "（本期经营净现金流 - 同期经营净现金流）/ 同期经营净现金流",
                FinancialMetricInputNames.OPERATING_CASH_FLOW, FinancialMetricInputNames.OPERATING_CASH_FLOW_PRIOR);
        register(items, "gross_margin_profit", "毛利率", "毛利 / 营业收入",
                FinancialMetricInputNames.GROSS_PROFIT, FinancialMetricInputNames.OPERATING_REVENUE);
        register(items, "gross_margin_cost", "毛利率", "（营业收入 - 营业成本）/ 营业收入",
                FinancialMetricInputNames.OPERATING_REVENUE, FinancialMetricInputNames.OPERATING_COST);
        register(items, "net_margin", "净利率", "净利润 / 营业收入",
                FinancialMetricInputNames.NET_PROFIT, FinancialMetricInputNames.OPERATING_REVENUE);
        registerVersioned(items, "roe", "ROE", "净利润 / ((年初归母权益 + 期末归母权益) / 2)", "v2",
                FinancialMetricInputNames.NET_PROFIT,
                FinancialMetricInputNames.BEGINNING_EQUITY,
                FinancialMetricInputNames.ENDING_EQUITY);
        registerVersioned(items, "roe_average", "ROE", "净利润 / 平均净资产", "v1",
                FinancialMetricInputNames.NET_PROFIT, FinancialMetricInputNames.AVERAGE_EQUITY);
        register(items, "debt_ratio", "资产负债率", "总负债 / 总资产",
                FinancialMetricInputNames.TOTAL_LIABILITIES, FinancialMetricInputNames.TOTAL_ASSETS);
        register(items, "cashflow_profit", "经营现金流 / 净利润", "经营活动现金流量净额 / 净利润",
                FinancialMetricInputNames.OPERATING_CASH_FLOW, FinancialMetricInputNames.NET_PROFIT);
        // 分解保持两条路径相同的量纲，归母净利率取归母净利润除以营业收入。
        String r = FinancialMetricInputNames.OPERATING_REVENUE;
        String priorR = FinancialMetricInputNames.OPERATING_REVENUE_PRIOR;
        String p = FinancialMetricInputNames.NET_PROFIT;
        String priorP = FinancialMetricInputNames.NET_PROFIT_PRIOR;
        register(items, "profit_change", "归母净利润变动额", "本期归母净利润 − 上期归母净利润", p, priorP);
        register(items, "income_first_scale", "先换收入的收入项", "收入差额 × 上期归母净利率", r, priorR, priorP);
        register(items, "income_first_rate", "先换收入的利润率项", "本期营业收入 × 归母净利率差额", r, priorR, p, priorP);
        register(items, "rate_first_scale", "先换利润率的收入项", "收入差额 × 本期归母净利率", r, priorR, p);
        register(items, "rate_first_rate", "先换利润率的利润率项", "上期营业收入 × 归母净利率差额", r, priorR, p, priorP);
        register(items, "etf_close", "ETF收盘价", "ETF二级市场收盘价", FinancialMetricInputNames.ETF_CLOSE);
        register(items, "etf_pct_change", "ETF涨跌幅", "ETF二级市场涨跌幅", FinancialMetricInputNames.ETF_PCT_CHANGE);
        register(items, "etf_amount", "ETF成交额", "ETF二级市场成交额", FinancialMetricInputNames.ETF_AMOUNT);
        register(items, "etf_unit_nav", "ETF单位净值", "ETF最新披露单位净值", FinancialMetricInputNames.ETF_UNIT_NAV);
        register(items, "etf_premium_discount", "ETF折溢价率", "（收盘价 - 同日单位净值）/ 同日单位净值",
                FinancialMetricInputNames.ETF_PREMIUM_DISCOUNT_RATE);
        definitions = Map.copyOf(items);
    }

    public MetricDefinition get(String code) {
        MetricDefinition definition = definitions.get(code);
        if (definition == null) {
            throw new IllegalArgumentException("未注册的金融指标：" + code);
        }
        return definition;
    }

    public String catalogVersion() {
        return CATALOG_VERSION;
    }

    private void register(Map<String, MetricDefinition> items, String code, String name, String formula, String... dependencies) {
        items.put(code, new MetricDefinition(code, name, formula, "v1", List.of(dependencies)));
    }

    private void registerVersioned(
            Map<String, MetricDefinition> items,
            String code,
            String name,
            String formula,
            String formulaVersion,
            String... dependencies
    ) {
        items.put(code, new MetricDefinition(code, name, formula, formulaVersion, List.of(dependencies)));
    }
}
