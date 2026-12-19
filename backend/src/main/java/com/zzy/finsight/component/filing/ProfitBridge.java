package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.annotation.JsonIgnore;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.List;

/**
 * 将归母净利润拆成营业收入与归母净利率的乘积，分别固定其中一个因素。
 * 金额按元输入，在乘除后统一舍入到分，展示时才换算为亿元。替换顺序影响交互项归属。
 * @param previous 上期归母净利润，亿元
 * @param current 本期归母净利润，亿元
 * @param priorRate 上期归母净利率，百分数
 * @param currentRate 本期归母净利率，百分数
 * @param difference 两期归母净利润差额，亿元
 * @param incomeFirst 先替换收入的结果
 * @param marginFirst 先替换归母净利率的结果
 * @param totalYuan 归母净利润变化原值，元
 */
public record ProfitBridge(String previous, String current, String priorRate, String currentRate, String difference,
                           Path incomeFirst, Path marginFirst, @JsonIgnore BigDecimal totalYuan) {
    /**
     * @param intermediate 只替换第一个因素后的假设利润，亿元
     * @param incomeEffect 收入变化对应的金额，亿元
     * @param marginEffect 净利率变化对应的金额，亿元
     * @param rounding 总变动展示值减去分项展示值之和，亿元
     * @param incomeYuan 收入项，元
     * @param marginYuan 净利率项，元
     */
    public record Path(String intermediate, String incomeEffect, String marginEffect, String rounding,
                       @JsonIgnore BigDecimal incomeYuan, @JsonIgnore BigDecimal marginYuan) {}

    /** 仅选用年度比较列，避免将一季度金额误当成上年同期的年值。 */
    public static ProfitBridge from(List<FilingCalculator.Fact> facts) {
        var revenue = annual(facts, "revenue");
        var profit = annual(facts, "profit");
        if (revenue == null || profit == null) return null;
        return calculate(revenue.prior(), revenue.exact(), profit.prior(), profit.exact());
    }

    private static FilingCalculator.Fact annual(List<FilingCalculator.Fact> facts, String id) {
        return facts.stream().filter(f -> id.equals(f.id()) && f.quarter() == 0).findFirst().orElse(null);
    }

    /** 收入缺失或非正时不外推利润率。净利润可以为负，金额差额仍然可比。 */
    public static ProfitBridge calculate(BigDecimal priorIncome, BigDecimal income,
                                          BigDecimal priorProfit, BigDecimal profit) {
        if (priorIncome == null || income == null || priorProfit == null || profit == null
                || priorIncome.signum() <= 0 || income.signum() <= 0) return null;
        BigDecimal movement = profit.subtract(priorProfit);
        BigDecimal atPriorRate = income.multiply(priorProfit).divide(priorIncome, 2, RoundingMode.HALF_UP);
        BigDecimal atCurrentRate = priorIncome.multiply(profit).divide(income, 2, RoundingMode.HALF_UP);
        return new ProfitBridge(display(priorProfit), display(profit),
                percent(priorProfit, priorIncome), percent(profit, income), display(movement),
                path(atPriorRate, atPriorRate.subtract(priorProfit), profit.subtract(atPriorRate)),
                path(atCurrentRate, profit.subtract(atCurrentRate), atCurrentRate.subtract(priorProfit)), movement);
    }

    /** 两项使用同一中间值作差，确保以元计的两项之和始终等于归母净利润变化。 */
    private static Path path(BigDecimal intermediate, BigDecimal income, BigDecimal margin) {
        BigDecimal total = new BigDecimal(display(income.add(margin)));
        BigDecimal tail = total.subtract(new BigDecimal(display(income))).subtract(new BigDecimal(display(margin)));
        return new Path(display(intermediate), display(income), display(margin), tail.toPlainString(), income, margin);
    }

    private static String percent(BigDecimal amount, BigDecimal income) {
        return amount.movePointRight(2).divide(income, 2, RoundingMode.HALF_UP).toPlainString();
    }

    private static String display(BigDecimal amount) {
        return amount.movePointLeft(8).setScale(2, RoundingMode.HALF_UP).toPlainString();
    }
}
