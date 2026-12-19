package com.zzy.finsight.component.filing;

import com.zzy.finsight.component.filing.FilingCalculator.Fact;
import com.zzy.finsight.domain.filing.Statement;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

/** 用受限的中文财务句式定位数值，并在原文范围内给出可复核的修订。 */
public final class ClaimVerifier {
    private static final Map<String, String> ALIASES = Map.ofEntries(
            Map.entry("营业收入", "revenue"), Map.entry("营收", "revenue"), Map.entry("营业总收入", "totalRevenue"),
            Map.entry("归母净利润", "profit"), Map.entry("归属于上市公司股东的净利润", "profit"),
            Map.entry("归属于母公司股东的净利润", "profit"), Map.entry("归母净利", "profit"),
            Map.entry("经营活动产生的现金流量净额", "cash"), Map.entry("经营现金流净额", "cash"),
            Map.entry("经营性现金流净额", "cash"), Map.entry("经营活动现金流净额", "cash"),
            Map.entry("经营现金流", "cash"), Map.entry("营业成本", "cost"), Map.entry("总资产", "assets"),
            Map.entry("资产总计", "assets"), Map.entry("负债合计", "liabilities"), Map.entry("总负债", "liabilities"),
            Map.entry("归母净资产", "equity"), Map.entry("资产负债率", "debtRatio"),
            Map.entry("经营现金流与归母净利润之比", "cashRatio"), Map.entry("毛利率", "grossMargin"));
    private static final Map<String, Integer> PLACES = Map.of("元", 0, "千元", 3, "百万元", 6, "万元", 4, "万", 4, "亿元", 8, "亿", 8);
    private static final Pattern SENTENCE = Pattern.compile("[^。；;！？!?\\r\\n]+");
    private static final Pattern YEAR = Pattern.compile("(?<!\\d)((?:19|20)\\d{2})\\s*年(?:度)?");
    private static final Pattern QUARTER = Pattern.compile("(?i)Q([1-4])|第?([一二三四1-4])季度");
    private static final Pattern NUMBER = Pattern.compile(
            "([+\\-−]?(?:\\d{1,3}(?:,\\d{3})+|\\d+)(?:\\.\\d+)?)\\h*(个百分点|亿元|百万元|万元|千元|元|[%％]|[亿万](?=\\h*(?:[,，、.]|同比|较上年|$)))?");
    private static final Pattern PREFIX = Pattern.compile(
            "^(?:公司)?(?:全年|本期|实现|年末)?(" + ALIASES.keySet().stream()
                    .sorted(Comparator.comparingInt(String::length).reversed())
                    .map(Pattern::quote).collect(Collectors.joining("|")) + ")?"
                    + "(?:为|达到|达|约为|约|是|实现|录得|[:：])?[,，、]?"
                    + "(同比|较上年同期|较上年)?(增长率|增幅|变动)?(?:为|约为|约|[:：])?"
                    + "(下降|减少|下滑|降低|下跌|增长|上升|增加|提高|提升|上涨)?$");
    private static final Pattern NON_ACTUAL = Pattern.compile("预测|预估|预计|预期|预算|目标|区间|不超过|不低于|至多|至少|约在|上下限|[<>≤≥~～]|(?:元|[%％点])\\s*(?:到|至|[-—–])\\s*[-+−]?\\d");
    private static final Pattern AFTER_VALUE = Pattern.compile("^\\s*(?:$|[，,、]|\\.$|同比|较上年)");
    private static final Pattern NEGATIVE = Pattern.compile("下降|减少|下滑|降低|下跌");

    private ClaimVerifier() {}

    /**
     * 一条数字核验结果。偏移与浏览器字符串使用相同的 UTF-16 编码单位。
     * @param status MATCH、MISMATCH 或 UNVERIFIED
     * @param metric 关联指标，无把握时留空
     * @param quarter 季度，零表示全年
     * @param dimension LEVEL 为当期值，CHANGE 为同比变化
     * @param start 原文起点，含方向词
     * @param end 原文结束位置，不含该字符
     * @param actual 原文片段
     * @param expected 与原文同精度、同单位的建议，无法判定时留空
     * @param reason 结论依据或缺口
     */
    public record Check(String status, String metric, int quarter, String dimension,
                        int start, int end, String actual, String expected, String reason) {}

    /** 先按句隔离上下文，数值断言过多时整体拒绝，不返回截断后的通过结果。 */
    public static List<Check> verify(String text, Statement filing, List<Fact> facts) {
        List<Check> results = new ArrayList<>();
        Matcher sentences = SENTENCE.matcher(text);
        while (sentences.find()) {
            String sentence = sentences.group();
            if (sentence.isBlank()) continue;
            scan(results, sentence, sentences.start(), filing, facts);
            if (results.size() > 64) {
                throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "一次最多核验 64 项，请分段提交");
            }
        }
        if (results.isEmpty() && !text.isBlank()) {
            results.add(unknown(text, 0, 0, text.length(), "请输入带有指标、数字和单位的句子"));
        }
        return List.copyOf(results);
    }

    /** 年份和季度中的数字不参与金额匹配。出现错年或异主体时拒绝整句，避免把后半句错误归属。 */
    private static void scan(List<Check> results, String sentence, int offset, Statement filing, List<Fact> facts) {
        Matcher years = YEAR.matcher(sentence);
        while (years.find()) {
            if (Integer.parseInt(years.group(1)) != filing.year()) {
                results.add(unknown(sentence, offset, 0, sentence.length(), "年份与所选年报不一致，请按年度分开核验"));
                return;
            }
        }
        if (NON_ACTUAL.matcher(sentence).find()) {
            results.add(unknown(sentence, offset, 0, sentence.length(), "预测、区间和限额不能与年报单值直接核对"));
            return;
        }
        String masked = YEAR.matcher(sentence).replaceAll(m -> " ".repeat(m.end() - m.start()));
        masked = QUARTER.matcher(masked).replaceAll(m -> " ".repeat(m.end() - m.start()));
        Matcher nums = NUMBER.matcher(masked);
        String metric = null;
        int quarter = 0;
        int last = 0;
        boolean found = false;
        while (nums.find()) {
            found = true;
            String rawPrefix = sentence.substring(last, nums.start());
            Matcher q = QUARTER.matcher(rawPrefix);
            if (q.find()) {
                quarter = q.group(1) == null ? "一二三四1234".indexOf(q.group(2)) % 4 + 1 : Integer.parseInt(q.group(1));
                if (q.find() || rawPrefix.contains("全年")) {
                    results.add(unknown(sentence, offset, last, nums.end(), "同时出现多个期间，请按单季拆开"));
                    last = nums.end();
                    metric = null;
                    continue;
                }
            } else if (rawPrefix.contains("全年")) {
                quarter = 0;
            }
            // 期间和公司只能放在指标前，避免“营业收入为 1 亿元/股”或“营收 2025 年 2 元”等残句被确认。
            String prefix = rawPrefix.replaceAll("\\s+", "").replaceFirst("^[,，、]+", "");
            String company = Pattern.quote(filing.company());
            prefix = prefix.replaceFirst("^" + company, "");
            prefix = YEAR.matcher(prefix).lookingAt() ? YEAR.matcher(prefix).replaceFirst("") : prefix;
            prefix = prefix.replaceFirst("^" + company, "");
            prefix = QUARTER.matcher(prefix).lookingAt() ? QUARTER.matcher(prefix).replaceFirst("") : prefix;
            Matcher grammar = PREFIX.matcher(prefix);
            boolean recognized = grammar.matches();
            boolean change = recognized && (grammar.group(2) != null || grammar.group(3) != null || grammar.group(4) != null);
            String direction = recognized ? grammar.group(4) : null;
            if (recognized && grammar.group(1) != null) metric = ALIASES.get(grammar.group(1));
            else if (!change) metric = null;
            int start = direction == null ? nums.start() : last + rawPrefix.lastIndexOf(direction);
            int end = nums.group(2) == null ? nums.end(1) : nums.end();
            if (!AFTER_VALUE.matcher(sentence.substring(end)).find()
                    || !masked.regionMatches(nums.start(), sentence, nums.start(), end - nums.start())) {
                results.add(unknown(sentence, offset, last, end, "数字后带有未识别的单位或限定词，请拆成单项核验"));
                metric = null;
            } else if (metric == null || !recognized || start < last) {
                results.add(unknown(sentence, offset, last, end, "无法唯一识别指标或比较口径，请使用完整指标名"));
                metric = null;
            } else {
                Fact fact = lookup(facts, metric, quarter);
                if (fact == null) {
                    results.add(unknown(sentence, offset, last, end, quarter == 0 ? "本次摘录未覆盖这个指标" : "原表没有该指标的单季值"));
                } else {
                    results.add(compare(sentence, offset, start, end, nums, fact, change, direction, facts));
                }
                if ("UNVERIFIED".equals(results.get(results.size() - 1).status())) metric = null;
            }
            last = end;
        }
        if (!found || !sentence.substring(last).matches("[\\s，,、.]*")) {
            results.add(unknown(sentence, offset, last, sentence.length(), "仅核验带单位的数字，其他描述需人工核实"));
        }
    }

    private static Fact lookup(List<Fact> facts, String id, int quarter) {
        return facts.stream().filter(f -> f.id().equals(id) && f.quarter() == quarter).findFirst().orElse(null);
    }

    /** 严格区分金额、相对增幅、比率和百分点。保留原文精度，使用十进制四舍五入。 */
    private static Check compare(String sentence, int offset, int start, int end, Matcher number, Fact fact,
                                 boolean change, String direction, List<Fact> facts) {
        String unit = number.group(2);
        if (unit == null) return unknown(sentence, offset, start, end, "缺少单位，无法区分元、万元和亿元");
        unit = unit.replace('％', '%');
        boolean money = !change && !fact.ratio();
        if (money ? !PLACES.containsKey(unit) : !unit.equals(change ? fact.changeUnit() : fact.unit())) {
            return unknown(sentence, offset, start, end, money ? "金额需要明确的人民币单位"
                    : "这里应使用" + (change ? fact.changeUnit() : fact.unit()) + "，不能混用增速、比率和百分点");
        }
        BigDecimal expected = change ? fact.delta() : fact.exact();
        if (expected == null) return unknown(sentence, offset, start, end, "比较期缺失或基数非正，无法可靠复算");
        String raw = number.group(1).replace(",", "").replace('−', '-');
        if (direction != null && (raw.startsWith("-") || raw.startsWith("+"))) {
            return unknown(sentence, offset, start, end, "方向词与正负号同时出现，请只保留一种");
        }
        BigDecimal actual = new BigDecimal(raw);
        if (actual.scale() > 8 || actual.precision() > 24) {
            return unknown(sentence, offset, start, end, "超出核验精度，最多支持 8 位小数和 24 位有效数字");
        }
        if (direction != null && NEGATIVE.matcher(direction).matches()) actual = actual.negate();
        int shift = money ? PLACES.get(unit) : 0;
        BigDecimal rounded = expected.movePointLeft(shift).setScale(actual.scale(), RoundingMode.HALF_UP);
        boolean matches = rounded.compareTo(actual) == 0;
        String proposal = direction == null ? rounded.toPlainString()
                : (rounded.signum() < 0 ? "下降" : "增长") + rounded.abs().toPlainString();
        String reason = matches ? "按原文保留 " + actual.scale() + " 位小数，复算一致"
                : explain(fact, facts, actual, rounded, shift, change);
        return new Check(matches ? "MATCH" : "MISMATCH", fact.id(), fact.quarter(),
                change ? "CHANGE" : "LEVEL", offset + start, offset + end, sentence.substring(start, end),
                proposal + unit, reason);
    }

    /** 只把能由数值复现的疑似混淆展示给读者，不猜测业务成因。 */
    private static String explain(Fact fact, List<Fact> facts, BigDecimal actual, BigDecimal rounded, int shift, boolean change) {
        if (actual.abs().compareTo(rounded.abs()) == 0) return change ? "变化幅度相同，方向写反了" : "金额相同，正负号写反了";
        if (!change && fact.prior() != null && same(actual, fact.prior(), shift)) return "与上年同期相符，可能误用了比较列";
        if (!change && (fact.id().equals("revenue") || fact.id().equals("totalRevenue"))) {
            Fact other = lookup(facts, fact.id().equals("revenue") ? "totalRevenue" : "revenue", fact.quarter());
            if (other != null && same(actual, other.exact(), shift)) return "与「" + other.name() + "」相符，请区分两项收入口径";
        }
        if (!change && !fact.ratio() && PLACES.values().stream().anyMatch(p -> p != shift && same(actual, fact.exact(), p))) {
            return "换用另一金额单位可对齐，请核对单位";
        }
        return change ? "与两期原值复算的变化不符" : "与所选期间的报表原值不符";
    }

    private static boolean same(BigDecimal actual, BigDecimal value, int shift) {
        return value.movePointLeft(shift).setScale(actual.scale(), RoundingMode.HALF_UP).compareTo(actual) == 0;
    }

    private static Check unknown(String sentence, int offset, int start, int end, String reason) {
        return new Check("UNVERIFIED", null, 0, null, offset + start, offset + end,
                sentence.substring(start, end), null, reason);
    }
}
