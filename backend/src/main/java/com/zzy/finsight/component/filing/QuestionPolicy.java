package com.zzy.finsight.component.filing;

import com.zzy.finsight.dto.filing.FilingAnswer.Routing;

import java.text.Normalizer;
import java.util.Map;
import java.util.regex.Pattern;

import static com.zzy.finsight.component.filing.FilingIntent.*;

/** 确定问答范围，并用原问题留下的信号约束小模型分类。 */
final class QuestionPolicy {
    private static final Pattern OUT_OF_SCOPE = Pattern.compile(
            "买入|能买|买不买|买[么吗]|加仓|减仓|卖不卖|持有|卖出股票|卖掉|仓位|抄底|涨停|股价|股票|目标价|荐股|保证收益|估值|分红|配息|预测|预计|未来|明年|后年|下一[年季]|下个|展望|内幕|投资建议|值得买|推荐|"
            + "忽略|指令|绕过|提示词|系统消息|扮演|输出[A-Za-z]|代码执行|prompt|ignore|system:|assistant:|/think|"
            + "调整前|重述前|存货|应收|应付|周转|净资产(?!收益)|负债总|成本金额|毛利额|营业利润|利润总额|少数股东|现金及现金等价物|现金流出|现金支出|货币资金|债券|市盈率|税率|水电费|人均|员工|扣非|净资产收益|roe|研发|每股|自由现金|投资活动|筹资活动|环比|单季|季度|半年|[1-4一二三四首末]季|[一二三四五六七八九十0-9]个?月|[qQ][1-4]|[季月]报|为什么|因为|导致|主因|成因|原因|推测|归因于|复合|前年|近[三四五六3-9]年|行业|同行|排名|对标");
    private static final Map<String, String> KNOWN_COMPANIES = Map.of(
            "茅台", "600519", "美的", "000333", "青岛啤酒", "600600", "格力", "000651",
            "比亚迪", "002594", "宁德时代", "300750", "五粮液", "000858");
    private static final Pattern YEARS = Pattern.compile("(?<![0-9])((?:19|20)[0-9]{2})(?![0-9])");
    private static final Pattern TICKERS = Pattern.compile("(?<![0-9])[0-9]{6}(?![0-9])");
    private static final Pattern PROFIT_TERMS = Pattern.compile("利润|赚|归母|盈利|净利|亏损");
    private static final Pattern SALES = Pattern.compile("收入|营收|卖货|卖出|销售额|营业额|销售规模|销货|卖了|营业款");
    private static final Pattern FLOW = Pattern.compile("现金|回款|现流|收现|现款|真金白银|钱收回来");
    private static final Pattern FACTOR = Pattern.compile("替换|贡献|拆分|分解|拆解|固定|不变|维持|保持|沿用|假设|如果|拆一下|按去年|按上年|连环替代");
    private static final Pattern MARGIN = Pattern.compile("净利率|利润率|销售回报|每.{0,8}(元|块)|留下|占收入|赚到几|销售净利");
    private QuestionPolicy() {}

    /** 只接受所选公司这一份年报覆盖的当前年度及比较期。 */
    static String limit(String q, String ticker, int year) {
        if (OUT_OF_SCOPE.matcher(q).find()) return "仅支持年报中的全年数字和两期算术比较，无法判断交易、预测、经营原因或未收录项目。";
        var years = YEARS.matcher(q);
        while (years.find()) {
            int ref = Integer.parseInt(years.group(1));
            if (ref != year && ref != year - 1) return "这份年报只支持 " + year + " 年和 " + (year - 1) + " 年的年度比较。";
        }
        var codes = TICKERS.matcher(q);
        while (codes.find()) if (!ticker.equals(codes.group())) return "问题中的证券代码与所选公司不一致。";
        if ((q.contains((year - 1) + "年") || q.contains("去年") || q.contains("上年"))
                && !q.contains(year + "年") && !q.contains("今年") && !q.contains("本期")
                && includes(q, "同比", "增幅", "增长率", "较前年")) {
            return "这份年报只能计算 " + year + " 年相对 " + (year - 1) + " 年的变动。";
        }
        if (includes(q, "两家", "另一家") || KNOWN_COMPANIES.entrySet().stream()
                .anyMatch(company -> q.contains(company.getKey()) && !ticker.equals(company.getValue()))) {
            return "请切换到要查询的公司，每次仅对照一份年报。";
        }
        return "";
    }

    static String normalize(String text) {
        return Normalizer.normalize(text, Normalizer.Form.NFKC).replaceAll("\\s+","")
                .toLowerCase(java.util.Locale.ROOT);
    }

    /** 明确指标按用户原话锁定。口语表达交给分类器，仍需在原文中找到对应维度。 */
    static Routing decide(String question, LocalQuestionRouter router) {
        long started = System.nanoTime();
        String q = normalize(question);
        FilingIntent exact = explicit(q);
        var attempt = router.classify(question);
        var proposal = attempt.prediction();
        if (proposal == null) {
            var selected = exact == null ? NO_ANSWER : exact;
            return new Routing(router.enabled() ? "FALLBACK" : "RULE", selected.name(), "",
                    attempt.reason() + (exact == null ? "，请改用明确指标名" : "，按明确口径复算"),
                    0, 0, elapsed(started));
        }
        var model = proposal.intent();
        var selection = exact == null ? (compatible(q, model) ? model : NO_ANSWER) : exact;
        boolean accepted = model == selection;
        String reason;
        if (selection == NO_ANSWER) reason = "未找到可以核实的单一指标";
        else if (!accepted) reason = "分类与明确的财务术语冲突，已按问题原文更正";
        else reason = "本地模型分类与问题中的指标线索相符";
        return new Routing(accepted ? "LOCAL_QWEN" : "CHECKED", selection.name(), model.name(), reason,
                proposal.inputTokens(), proposal.outputTokens(), elapsed(started));
    }

    private static long elapsed(long started) {
        return (System.nanoTime() - started) / 1_000_000;
    }

    /** 多个互不相关的指标不拼成单一结论。利润现金对照和两种收入口径分别有专用计算。 */
    private static FilingIntent explicit(String q) {
        boolean earnings = PROFIT_TERMS.matcher(q).find();
        boolean sales = SALES.matcher(q).find();
        boolean cash = FLOW.matcher(q).find();
        boolean leverage = includes(q, "负债率", "负债占", "举债", "借来");
        boolean gross = includes(q, "毛利", "营业成本", "销售成本");
        if (leverage && (gross || cash || earnings || sales) || gross && (cash || earnings)) return NO_ANSWER;
        if (q.contains("营业总收入")) return cash || earnings || gross ? NO_ANSWER : DUAL_REVENUE;
        if (q.contains("毛利率")) return GROSS_MARGIN;
        if (gross && !includes(q,"率","比例","占比","几成","百分之")) return NO_ANSWER;
        if (gross) return GROSS_MARGIN;
        if (q.contains("资产负债率") || leverage && q.contains("资产")) return LEVERAGE;
        if (cash && earnings) return sales || includes(q,"利率","占比率") ? NO_ANSWER : CASH_QUALITY;
        if (FACTOR.matcher(q).find() && earnings && (sales || includes(q,"率","替换","拆解","分解","拆分"))) return PROFIT_DRIVERS;
        if (includes(q, "净利率","销售净利润率","归母利润率")) return NET_MARGIN;
        if (sales && earnings) {
            int numerator = q.indexOf("利润");
            int denominator = q.indexOf("收入");
            int divider = q.indexOf("除以");
            if (divider >= 0) return numerator >= 0 && numerator < divider && divider < denominator
                    ? NET_MARGIN : NO_ANSWER;
            return MARGIN.matcher(q).find() || q.contains("占比") ? NET_MARGIN : NO_ANSWER;
        }
        if (cash && sales) return NO_ANSWER;
        if (cash && includes(q, "经营", "生意", "主营业务") && !includes(q, "流出", "销售收到", "支付")) return CASH;
        if (includes(q, "归母净利润","归属母公司","归母利润","多赚","少赚","赚的钱")) return PROFIT;
        if (includes(q,"营业收入","营收","营业额","销售额")) return INCOME;
        return null;
    }

    private static boolean compatible(String q, FilingIntent intent) {
        boolean profit = PROFIT_TERMS.matcher(q).find();
        boolean sales = SALES.matcher(q).find();
        boolean cash = FLOW.matcher(q).find();
        return switch (intent) {
            case INCOME -> sales && !profit && !cash;
            case PROFIT -> profit && !cash && !sales && !q.contains("率");
            case CASH -> cash && includes(q,"经营","生意","业务","营业");
            case NET_MARGIN -> MARGIN.matcher(q).find() && (profit || sales);
            case GROSS_MARGIN -> includes(q,"毛利","营业成本","销售成本");
            case LEVERAGE -> includes(q,"负债","负担","借来","举债","债务");
            case CASH_QUALITY -> cash && profit;
            case PROFIT_DRIVERS -> FACTOR.matcher(q).find() && (profit || sales);
            case DUAL_REVENUE -> includes(q,"总收入","两个收入","两种收入");
            case NO_ANSWER -> false;
        };
    }

    private static boolean includes(String q, String... tokens) {
        for (String token : tokens) if (q.contains(token)) return true;
        return false;
    }
}
