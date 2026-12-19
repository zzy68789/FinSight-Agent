package com.zzy.finsight.component.filing;

import com.zzy.finsight.component.filing.FilingCalculator.Fact;
import com.zzy.finsight.component.filing.FilingCalculator.Source;
import com.zzy.finsight.dto.filing.FilingAnswer;
import com.zzy.finsight.dto.filing.FilingAnswer.Routing;
import com.zzy.finsight.dto.filing.FilingAnswer.Value;
import org.springframework.stereotype.Component;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.List;
import java.util.stream.Stream;

/** 先隔离证券与期间，再执行有明确输入、公式和引用的问答。模型看不到原件和数字。 */
@Component
public class FilingQuestionEngine {
    private final LocalQuestionRouter router;

    public FilingQuestionEngine(LocalQuestionRouter router) {
        this.router = router;
    }

    /** 输入事实只来自本次选择的年报。没有足够依据时停止，不能回填其他公司的数据。 */
    public FilingAnswer answer(String question, String ticker, int year, List<Fact> facts) {
        String limited = QuestionPolicy.limit(QuestionPolicy.normalize(question), ticker, year);
        if (!limited.isEmpty()) return stop("OUT_OF_SCOPE", limited);
        var decision = QuestionPolicy.decide(question, router);
        var book = new AnnualData(facts, year, decision);
        return switch (FilingIntent.valueOf(decision.selected())) {
            case INCOME -> book.amount("revenue");
            case PROFIT -> book.amount("profit");
            case CASH -> book.amount("cash");
            case NET_MARGIN -> book.ratio("归母净利率", "profit", "revenue");
            case GROSS_MARGIN -> book.reportedRatio("grossMargin");
            case LEVERAGE -> book.reportedRatio("debtRatio");
            case CASH_QUALITY -> book.cashQuality();
            case PROFIT_DRIVERS -> book.bridge();
            case DUAL_REVENUE -> book.revenue();
            case NO_ANSWER -> new FilingAnswer("CLARIFY", "需要更明确的问题",
                    "请一次询问一项年报指标，或明确要求对照利润与经营现金流。", List.of(), List.of(), decision);
        };
    }

    /** 尚未披露或问题越界时，严格在模型调用前停止。 */
    public static FilingAnswer stop(String state, String reason) {
        return new FilingAnswer(state, "本次未计算", reason, List.of(), List.of(),
                new Routing("GUARD", "NO_ANSWER", "", "未调用模型，未输出财务数字", 0, 0, 0));
    }

    /**
     * 本次请求独享的事实视图。
     * @param facts 同一年度的指标及来源
     * @param year 当前报告年度
     * @param decision 完成校验的计算选择
     */
    private record AnnualData(List<Fact> facts, int year, Routing decision) {
        private Fact find(String key) {
            return facts.stream().filter(f -> f.quarter() == 0 && key.equals(f.id())).findFirst().orElse(null);
        }

        private FilingAnswer missing() {
            return new FilingAnswer("DATA_MISSING", "这份年报摘录缺少计算依据",
                    "所需原表行缺失或分母不适用，未从其他文件补数。", List.of(), List.of(), decision);
        }

        private FilingAnswer answer(String title, String explanation, List<Value> values, Fact... used) {
            List<Source> rows = Stream.of(used).flatMap(f -> f.sources().stream()).distinct().toList();
            return new FilingAnswer("ANSWERED", title, explanation, values, rows, decision);
        }

        private Value current(Fact fact) {
            return new Value(year + " 年" + fact.name(), fact.value() + " 亿元", "本期列");
        }

        private Value previous(Fact fact) {
            return new Value((year - 1) + " 年" + fact.name(), fact.previous() + " 亿元", "同表上期列");
        }

        /** 绝对差与同比独立计算，不能用已舍入的展示值相减。 */
        private FilingAnswer amount(String key) {
            var item = find(key);
            if (item == null || item.exact() == null || item.prior() == null) return missing();
            return answer(item.name() + "两年对照",
                    ("profit".equals(key) ? "利润使用归母口径。" : "")
                            + "变动额由两期原值相减，比较基数非正时不计算同比增幅。",
                    List.of(current(item), previous(item),
                            new Value("变动额", amountText(item.exact().subtract(item.prior())), "本期 − 上期"),
                            new Value("同比", item.change() == null ? "不适用" : item.change() + "%", "变动额 ÷ 上期")), item);
        }

        /** 已有的毛利率与资产负债率直接复用同一原值计算器。 */
        private FilingAnswer reportedRatio(String key) {
            var item = find(key);
            if (item == null || item.delta() == null) return missing();
            return pairedRates(item.name(), item.formula(), item.exact(), item.prior(), item);
        }

        private FilingAnswer ratio(String name, String numeratorKey, String denominatorKey) {
            var numerator = find(numeratorKey);
            var denominator = find(denominatorKey);
            if (numerator == null || denominator == null) return missing();
            var actual = FilingCalculator.percent(numerator.exact(), denominator.exact());
            var prior = FilingCalculator.percent(numerator.prior(), denominator.prior());
            if (actual == null || prior == null) return missing();
            return pairedRates(name, numerator.name() + " ÷ " + denominator.name() + " × 100%",
                    actual, prior, numerator, denominator);
        }

        private FilingAnswer pairedRates(String name, String formula, BigDecimal actual, BigDecimal prior, Fact... used) {
            return answer(name + "变化", formula + "。比率的差额按百分点列示。",
                    List.of(new Value(year + " 年", percentText(actual), "本期原值复算"),
                            new Value((year - 1) + " 年", percentText(prior), "上期原值复算"),
                            new Value("变化", decimal(actual.subtract(prior)) + " 个百分点", "本期比率 − 上期比率")), used);
        }

        /** 现金流与归母净利润的合并范围不同，比例不能解释为收款率。 */
        private FilingAnswer cashQuality() {
            var cash = find("cash");
            var profit = find("profit");
            if (cash == null || profit == null) return missing();
            int direction = cash.exact().compareTo(cash.prior()) * profit.exact().compareTo(profit.prior());
            String wording = direction > 0 ? "与上年同向变化" : direction < 0 ? "与上年变化方向相反" : "至少一项与上年持平";
            var ratio = profit.exact().signum() <= 0 ? "不适用"
                    : decimal(cash.exact().divide(profit.exact(), 2, RoundingMode.HALF_UP)) + " 倍";
            return answer("归母净利润与经营现金流", wording + "。两者口径不同，该比值不能直接当作收款率。",
                    List.of(current(profit), current(cash),
                            new Value("利润变动额", amountText(profit.exact().subtract(profit.prior())), "归母净利润本期 − 上期"),
                            new Value("现金流变动额", amountText(cash.exact().subtract(cash.prior())), "经营现金流净额本期 − 上期"),
                            new Value("现金流与利润之比", ratio, "本期经营现金流净额 ÷ 归母净利润")), profit, cash);
        }

        /** 列出两条反事实路径的中间值，禁止把金额差额推断成经营原因。 */
        private FilingAnswer bridge() {
            var b = ProfitBridge.from(facts);
            if (b == null) return missing();
            return answer("归母净利润变动拆解", "用营业收入乘以归母净利率。两种替换顺序下，收入项与净利率项相加都等于利润变动额。该拆解不能证明经营原因。",
                    List.of(new Value("维持上期净利率", b.incomeFirst().intermediate() + " 亿元", "本期收入 × 上期净利率"),
                            new Value("维持上期收入", b.marginFirst().intermediate() + " 亿元", "上期收入 × 本期净利率"),
                            new Value("本期实际利润", b.current() + " 亿元", "归母净利润本期列"),
                            new Value("利润变动额", b.difference() + " 亿元", "归母净利润本期 − 上期"),
                            new Value("先换收入", b.incomeFirst().incomeEffect() + " / " + b.incomeFirst().marginEffect() + " 亿元", "收入项 / 净利率项"),
                            new Value("先换净利率", b.marginFirst().incomeEffect() + " / " + b.marginFirst().marginEffect() + " 亿元", "收入项 / 净利率项")),
                    find("revenue"), find("profit"));
        }

        private FilingAnswer revenue() {
            var income = find("revenue");
            var total = find("totalRevenue");
            if (total == null || income == null) return missing();
            return answer("营业总收入与营业收入", "本项目使用营业收入计算营收增速与毛利率。差额的具体构成需要回到合并利润表。",
                    List.of(current(total), current(income),
                            new Value("本期差额", amountText(total.exact().subtract(income.exact())), "营业总收入 − 营业收入"),
                            previous(total), previous(income)), total, income);
        }

        private static String amountText(BigDecimal value) {
            return decimal(value.movePointLeft(8)) + " 亿元";
        }

        private static String percentText(BigDecimal value) {
            return decimal(value) + "%";
        }

        private static String decimal(BigDecimal value) {
            return value.setScale(2, RoundingMode.HALF_UP).toPlainString();
        }
    }
}
