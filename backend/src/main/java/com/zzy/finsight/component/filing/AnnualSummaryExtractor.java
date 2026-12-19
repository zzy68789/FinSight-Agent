package com.zzy.finsight.component.filing;

import com.zzy.finsight.domain.filing.AnnualFiling.Row;
import com.zzy.finsight.domain.filing.UploadedStatement;
import org.apache.pdfbox.Loader;
import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.text.PDFTextStripper;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

import java.io.IOException;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

/** 在前 24 页识别同页的主要会计数据表。保留原表列，不机械选择数字最密集的页面。 */
public final class AnnualSummaryExtractor {
    private static final Pattern YEAR = Pattern.compile("(?<!\\d)(20\\d{2})\\s*年\\s*(?:年\\s*)?度\\s*报\\s*告(?!\\s*摘要)");
    private static final Pattern CODE = Pattern.compile("(?:公司|证券|股票)代码[：: \\t]*(\\d{6})(?!\\d)");
    private static final Pattern NAME = Pattern.compile("(?:公司|证券|股票)简称[：: \\t]*(?!(?:公司|股票|证券)代码)"
            + "([\\p{IsHan}A-Za-z0-9*\\-]{2,18}?)(?=\\h|\\R|[（(]A\\s*股[）)]|(?:股票|证券|公司)代码|$)");
    private static final Pattern UNIT = Pattern.compile("单位(?:[:：]|为)(?:人民币)?(百万元|千元|元)(?![/／])");
    private static final Pattern RESTATED = Pattern.compile("调整前|调整后|重述前|重述后|追溯前|追溯后");
    private static final Pattern FOREIGN = Pattern.compile("美元|港元|港币|日元|欧元|英镑|币种[:：](?!人民币)");
    private static final Pattern QUARTER_TABLE = Pattern.compile("(?m)^[\\h一二三四五六七八九十、.()（）0-9]*分季度主要财务指标");
    private static final String NUMBER = "([+\\-−]?(?:\\d{1,3}(?:,\\d{3}){1,6}|\\d{1,20})(?:\\.\\d{1,6})?)";
    private static final String PERCENT = "([+\\-−]?\\d+(?:\\.\\d{1,4})?)[%％]?";
    private static final String PARENT_PROFIT = "归属于母公司股东的净利润";
    private static final String LISTED_PROFIT = "归属于上市公司股东的净利润";
    private static final Map<String, String> LABELS = Map.of(
            "revenue", "营业收入", "profit", LISTED_PROFIT, "cash", "经营活动产生的现金流量净额");
    private static final Pattern REVENUE = row("营业收入", false);
    private AnnualSummaryExtractor() {}

    /** 标签允许跨行。调整表的五个数字必须同列顺序、同行且完整，不能把调整前金额当成增速。 */
    private static Pattern row(String name, boolean adjusted) {
        String label = name.codePoints().mapToObj(Character::toString).collect(Collectors.joining("\\s*"));
        String head = "(?m)^\\h*" + label + "\\s*(?:[（(]\\s*(?:人民币)?(百万元|千元|元)\\s*[）)])?\\s*"
                + NUMBER + "\\h+" + NUMBER;
        String tail = adjusted ? "\\h+" + NUMBER + "\\h+" + PERCENT + "\\h+" + NUMBER + "\\h*$"
                : "(?=\\h|$)(?:\\h+" + PERCENT + "(?=\\h|$))?";
        return Pattern.compile(head + tail);
    }

    /** 只读取有文本层且允许提取的 PDF。文件字节、整页文本和用户草稿不写入业务存储。 */
    public static UploadedStatement read(byte[] pdf) {
        if (pdf.length < 5 || !"%PDF-".equals(new String(pdf, 0, 5, StandardCharsets.US_ASCII))) {
            throw invalid("请选择有效的年报 PDF 文件");
        }
        try (PDDocument document = Loader.loadPDF(pdf)) {
            if (document.isEncrypted() || !document.getCurrentAccessPermission().canExtractContent()) {
                throw invalid("请使用未加密且允许提取文字的年报");
            }
            int count = document.getNumberOfPages();
            if (count < 1 || count > 800) throw invalid("仅支持 1 至 800 页的年报");
            PDFTextStripper parser = new PDFTextStripper();
            // 相邻列的间隙小于默认容差时，会将同比与第三年金额粘连。只利用排版间隔，不猜小数位切割。
            parser.setAverageCharTolerance(0.15f);
            parser.setSpacingTolerance(0.15f);
            List<String> pages = new ArrayList<>();
            for (int i = 1; i <= Math.min(count, 24); i++) {
                parser.setStartPage(i);
                parser.setEndPage(i);
                String text = parser.getText(document);
                if (text.length() > 40_000) throw invalid("单页文字量超出限制");
                pages.add(text.replace('\u3000', ' ').replace('\u00a0', ' '));
            }
            return fromPages(pages, HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(pdf)));
        } catch (ResponseStatusException e) {
            throw e;
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("当前环境无法计算文件摘要", e);
        } catch (IOException | RuntimeException e) {
            throw invalid("无法解析文件，请确认是未加密、可复制文字的完整年报");
        }
    }

    /** 仅识别明确的单页海外监管公告前置页。证券简称选 A 股，不能把 H 股代码当内地证券代码。 */
    static UploadedStatement fromPages(List<String> pages, String digest) {
        if (pages.isEmpty()) throw invalid("未找到年报正文");
        String cover = pages.get(0);
        if (pages.size() > 1 && compact(cover).contains("海外監管公告") && !YEAR.matcher(cover).find()) {
            cover = pages.get(1);
        }
        if (compact(cover).contains("年度报告摘要")) throw invalid("请上传年度报告全文，暂不支持摘要");
        int year = Integer.parseInt(unique(YEAR, cover, "封面会计年度"));
        String front = String.join("\n", pages);
        String ticker = unique(CODE, front, "股票代码");
        String company = unique(NAME, front.replaceAll("H\\h*股股票简称", ""), "公司简称");
        UploadedStatement match = null;
        for (int i = 0; i < pages.size(); i++) {
            String page = pages.get(i);
            if (!compact(page).contains("主要会计数据")) continue;
            Matcher revenue = REVENUE.matcher(page);
            if (!revenue.find()) continue;
            String prefix = compact(page.substring(0, revenue.start()));
            String periods = year + "年" + (year - 1) + "年";
            int at = prefix.lastIndexOf(periods);
            int section = prefix.indexOf("主要会计数据");
            if (at < 0 || section < 0 || section > at || prefix.length() - at > 220) continue;
            if (match != null) throw invalid("有多张候选表，不能唯一确认年度数据");
            boolean adjusted = usesAdjustedPrior(year, prefix.substring(at));
            var quarter = QUARTER_TABLE.matcher(page);
            String table = quarter.find(revenue.end()) ? page.substring(0, quarter.start()) : page;
            match = parseTable(ticker, company, year, table, prefix.substring(section), i + 1, digest, adjusted);
        }
        if (match == null) throw invalid("前 24 页未找到明确标有本年、上年的主要会计数据表，请检查文本层与表头");
        return match;
    }

    /** 仅接受三年度、上期先调整后再调整前、随后是增速与第三年金额的版式。 */
    private static boolean usesAdjustedPrior(int year, String header) {
        if (!RESTATED.matcher(header).find()) return false;
        String periods = year + "年" + (year - 1) + "年";
        String shape = periods + "本期比上年同期增减(%)" + (year - 2) + "年调整后调整前";
        if (shape.equals(header.replace('（', '(').replace('）', ')').replace('％', '%'))) return true;
        throw invalid("调整前后列的位置不明确，请人工复核比较口径");
    }

    /** 使用同一页的表头和三行原值，不从其他章节补数。保留调整前金额供人工对照。 */
    private static UploadedStatement parseTable(String code, String company, int year, String page,
                                                 String header, int number, String digest, boolean adjusted) {
        if (FOREIGN.matcher(header).find()) throw invalid("目前只核对人民币金额");
        Set<String> units = new HashSet<>();
        Matcher unit = UNIT.matcher(header);
        while (unit.find()) units.add(unit.group(1));
        boolean tableUnit = units.size() == 1;
        Map<String, Row> rows = new LinkedHashMap<>();
        Map<String, String> original = new LinkedHashMap<>();
        String profit = row(PARENT_PROFIT, adjusted).matcher(page).find() ? PARENT_PROFIT : LISTED_PROFIT;
        if (profit.equals(PARENT_PROFIT) && row(LISTED_PROFIT, adjusted).matcher(page).find()) {
            throw invalid("归母净利润有多个候选行，请人工复核");
        }
        for (var entry : LABELS.entrySet()) {
            String key = entry.getKey();
            String name = "profit".equals(key) ? profit : entry.getValue();
            Matcher row = row(name, adjusted).matcher(page);
            if (!row.find()) throw invalid("第 " + number + " 页未能完整识别三项主要会计数据，不生成部分结论");
            if (row.group(1) != null) units.add(row.group(1));
            else if (!tableUnit) throw invalid("金额行没有注明单位，无法确认是元、千元还是百万元");
            String current = amount(row.group(2));
            String previous = amount(row.group(3));
            if (adjusted) original.put(key, amount(row.group(4)));
            verifyChange(current, previous, row.group(adjusted ? 5 : 4), number, adjusted);
            rows.put(key, new Row(number, current, previous, List.of()));
            if (row.find()) throw invalid("第 " + number + " 页有多组同名数据，请人工核实");
        }
        if (units.size() != 1) throw invalid("三行金额的单位不唯一，请检查原表");
        return new UploadedStatement(code, company, year, units.iterator().next(), digest, rows, original, profit);
    }

    /** 有正基数时按原表精度复算。调整表要求增速与调整后金额严格对齐，普通表容许一个末位的展示差。 */
    private static void verifyChange(String current, String prior, String change, int page, boolean adjusted) {
        BigDecimal base = new BigDecimal(prior);
        if (base.signum() <= 0) {
            if (adjusted) throw invalid("调整后基数非正，无法核验比较列");
            return;
        }
        if (change == null) throw invalid("第 " + page + " 页缺少可用于校验列顺序的同比增幅");
        var printed = new BigDecimal(amount(change));
        var computed = FilingCalculator.percent(new BigDecimal(current).subtract(base), base);
        BigDecimal tolerance = adjusted ? BigDecimal.ZERO : printed.ulp();
        if (computed.setScale(printed.scale(), RoundingMode.HALF_UP).subtract(printed).abs().compareTo(tolerance) > 0) {
            throw invalid("第 " + page + " 页同比增幅与金额不一致，无法确定列顺序");
        }
    }

    private static String unique(Pattern pattern, String text, String label) {
        Set<String> values = new HashSet<>();
        Matcher matcher = pattern.matcher(text);
        while (matcher.find()) values.add(matcher.group(1));
        if (values.size() != 1) throw invalid("无法唯一确认" + label + "，请检查文件标题和公司信息");
        return values.iterator().next();
    }

    private static String compact(String text) {
        return text.replaceAll("\\s+", "");
    }

    private static String amount(String text) {
        return text.replace(",", "").replace('−', '-');
    }

    private static ResponseStatusException invalid(String message) {
        return new ResponseStatusException(HttpStatus.UNPROCESSABLE_ENTITY, message);
    }
}
