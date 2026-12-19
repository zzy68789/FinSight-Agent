package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.annotation.JsonIgnore;
import com.zzy.finsight.domain.filing.AnnualFiling;
import com.zzy.finsight.domain.filing.Statement;
import com.zzy.finsight.domain.filing.UploadedStatement;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/** 从合并报表计算可逐项核验的数值。金额内部统一使用元，比例内部使用百分数。 */
public final class FilingCalculator {
    private static final List<String> FIELDS = List.of("revenue", "profit", "cash", "totalRevenue",
            "cost", "assets", "liabilities", "equity");
    private static final Map<String, String> LABELS = Map.of(
            "revenue", "营业收入", "profit", "归母净利润", "cash", "经营现金流净额",
            "totalRevenue", "营业总收入", "cost", "营业成本", "assets", "总资产",
            "liabilities", "负债合计", "equity", "归母净资产");
    private static final Map<String, String> ROW_NAMES = Map.of(
            "profit", "归属于上市公司股东的净利润", "cash", "经营活动产生的现金流量净额",
            "equity", "归属于上市公司股东的净资产");

    private FilingCalculator() {}

    /**
     * 可回到原件的单行数字。
     * @param name 报表项目原名
     * @param year 原件所属年
     * @param page 文件物理页码
     * @param url 该页锚点
     * @param raw 原表金额
     * @param priorRaw 同一张表里的上年金额，单季表没有比较列
     * @param unit 原表单位
     * @param originalPrior 若另有调整前列，保留原表该列，priorRaw 取调整后
     */
    public record Source(String name, int year, int page, String url, String raw, String priorRaw, String unit,
                         String originalPrior) {}

    /**
     * 同一期间的展示值和核验基准，避免把展示舍入值再次用于计算。
     * @param id 指标标识
     * @param name 指标短名
     * @param quarter 单季序号，全年为零
     * @param value 本期展示值
     * @param previous 上期展示值
     * @param unit 展示单位
     * @param change 同比变化
     * @param changeUnit 变化的单位
     * @param formula 计算口径
     * @param sources 参与运算的原表行
     * @param exact 本期未按展示精度舍入的值
     * @param prior 上期未按展示精度舍入的值
     * @param delta 未按展示精度舍入的变化
     */
    public record Fact(String id, String name, int quarter, String value, String previous, String unit,
                       String change, String changeUnit, String formula, List<Source> sources,
                       @JsonIgnore BigDecimal exact, @JsonIgnore BigDecimal prior, @JsonIgnore BigDecimal delta) {
        public boolean ratio() {
            return "%".equals(unit);
        }
    }

    /** 年度采用本年报的比较列，单季取上年原件相同季度。不将累计值当单季值。 */
    public static List<Fact> compute(AnnualFiling f, AnnualFiling previous) {
        List<Fact> facts = new ArrayList<>();
        for (String id : FIELDS) {
            var row = f.rows().get(id);
            facts.add(annual(f, id));
            for (int quarter = 1; quarter <= row.quarters().size(); quarter++) {
                Source current = source(f, id, quarter);
                Source prior = previous == null ? null : source(previous, id, quarter);
                facts.add(build(id, LABELS.get(id), quarter, f.yuan(current.raw()),
                        prior == null ? null : previous.yuan(prior.raw()), false,
                        "分季度表第 " + quarter + " 季度单季金额，统一换算为亿元",
                        prior == null ? List.of(current) : List.of(current, prior)));
            }
        }
        facts.add(ratio(f, "grossMargin", "毛利率", "revenue", "cost",
                "（营业收入 − 营业成本）÷ 营业收入 × 100%"));
        facts.add(ratio(f, "debtRatio", "资产负债率", "assets", "liabilities", "负债合计 ÷ 总资产 × 100%"));
        facts.add(ratio(f, "cashRatio", "经营现金流与归母净利润之比", "profit", "cash",
                "经营现金流净额 ÷ 归母净利润 × 100%"));
        return List.copyOf(facts);
    }

    /** 上传的主要会计数据仅覆盖三项流量指标及其本期和比较期。 */
    public static List<Fact> summary(UploadedStatement statement) {
        return List.of(annual(statement, "revenue"), annual(statement, "profit"), annual(statement, "cash"));
    }

    private static Fact annual(Statement f, String id) {
        var row = f.rows().get(id);
        return build(id, LABELS.get(id), 0, f.yuan(row.current()), f.yuan(row.prior()), false,
                "原表金额 × " + String.format(java.util.Locale.ROOT, "%,d", f.yuan("1").intValueExact()) + " ÷ 100,000,000",
                List.of(source(f, id, 0)));
    }

    /** 负数或零基数无法用常规增长率可靠比较，保留空值给调用方提示。 */
    static BigDecimal percent(BigDecimal numerator, BigDecimal denominator) {
        if (denominator == null || denominator.signum() <= 0) return null;
        return numerator.movePointRight(2).divide(denominator, 16, RoundingMode.HALF_UP);
    }

    private static Source source(Statement f, String id, int quarter) {
        var row = f.rows().get(id);
        int page = quarter == 0 ? row.page() : f.quarterPage();
        String label = ROW_NAMES.getOrDefault(id, LABELS.get(id));
        String original = null;
        if (f instanceof UploadedStatement upload) {
            original = upload.originalPrior().get(id);
            if ("profit".equals(id)) label = upload.profitLabel();
        }
        return new Source(label, f.year(), page, f.url() + "#page=" + page,
                quarter == 0 ? row.current() : row.quarters().get(quarter - 1),
                quarter == 0 ? row.prior() : null, f.unit(), original);
    }

    /** 毛利率分子使用收入减成本，其余比率直接用目标行；两期独立计算。 */
    private static Fact ratio(AnnualFiling f, String id, String name, String base, String field, String formula) {
        Source denominator = source(f, base, 0);
        Source numerator = source(f, field, 0);
        BigDecimal d = f.yuan(denominator.raw());
        BigDecimal p = f.yuan(denominator.priorRaw());
        BigDecimal n = f.yuan(numerator.raw());
        BigDecimal q = f.yuan(numerator.priorRaw());
        boolean margin = id.equals("grossMargin");
        return build(id, name, 0, percent(margin ? d.subtract(n) : n, d),
                percent(margin ? p.subtract(q) : q, p), true, formula, List.of(denominator, numerator));
    }

    /** 金额展示相对增幅，百分数展示百分点变化。 */
    private static Fact build(String id, String name, int quarter, BigDecimal value, BigDecimal previous,
                              boolean ratio, String formula, List<Source> sources) {
        BigDecimal diff = value == null || previous == null ? null : value.subtract(previous);
        BigDecimal change = ratio || diff == null ? diff : percent(diff, previous);
        return new Fact(id, name, quarter, display(value, ratio), display(previous, ratio),
                ratio ? "%" : "亿元", display(change, true), ratio ? "个百分点" : "%", formula,
                sources, value, previous, change);
    }

    private static String display(BigDecimal value, boolean ratio) {
        if (value == null) return null;
        return (ratio ? value : value.movePointLeft(8)).setScale(2, RoundingMode.HALF_UP).toPlainString();
    }
}
