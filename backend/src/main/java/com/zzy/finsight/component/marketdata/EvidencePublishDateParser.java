package com.zzy.finsight.component.marketdata;

import org.springframework.stereotype.Component;

import java.time.LocalDate;
import java.time.format.DateTimeFormatter;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * 从公开网页标题与正文中确定性解析内容发布时间，解析失败一律返回空，不做猜测。
 */
@Component
public class EvidencePublishDateParser {
    private static final Pattern CHINESE_DATE = Pattern.compile(
            "(20\\d{2})\\s*年\\s*(\\d{1,2})\\s*月\\s*(\\d{1,2})\\s*日"
    );
    private static final Pattern DASHED_DATE = Pattern.compile(
            "(20\\d{2})[-/.](\\d{1,2})[-/.](\\d{1,2})"
    );
    private static final Pattern COMPACT_DATE = Pattern.compile(
            "(?<!\\d)(20\\d{2})(\\d{2})(\\d{2})(?!\\d)"
    );
    private static final DateTimeFormatter BASIC_DATE = DateTimeFormatter.BASIC_ISO_DATE;
    private static final int MIN_YEAR = 2000;
    private static final int CONTENT_SCAN_LIMIT = 600;

    /** 依次从标题和正文头部解析首个合法发布日期。 */
    public LocalDate parse(String title, String content) {
        LocalDate fromTitle = parseText(title);
        if (fromTitle != null) {
            return fromTitle;
        }
        if (content == null) {
            return null;
        }
        return parseText(content.length() <= CONTENT_SCAN_LIMIT
                ? content : content.substring(0, CONTENT_SCAN_LIMIT));
    }

    /** 解析形如 yyyy-MM-dd 或 yyyyMMdd 的报告期文本为日期。 */
    public LocalDate parsePeriod(String period) {
        if (period == null || period.isBlank()) {
            return null;
        }
        String trimmed = period.trim();
        try {
            if (trimmed.matches("\\d{8}")) {
                return LocalDate.parse(trimmed, BASIC_DATE);
            }
            if (trimmed.matches("\\d{4}-\\d{2}-\\d{2}")) {
                return LocalDate.parse(trimmed);
            }
        } catch (RuntimeException ignored) {
            return null;
        }
        return null;
    }

    private LocalDate parseText(String text) {
        if (text == null || text.isBlank()) {
            return null;
        }
        LocalDate chinese = match(CHINESE_DATE.matcher(text));
        if (chinese != null) {
            return chinese;
        }
        LocalDate dashed = match(DASHED_DATE.matcher(text));
        if (dashed != null) {
            return dashed;
        }
        return match(COMPACT_DATE.matcher(text));
    }

    private LocalDate match(Matcher matcher) {
        while (matcher.find()) {
            try {
                int year = Integer.parseInt(matcher.group(1));
                int month = Integer.parseInt(matcher.group(2));
                int day = Integer.parseInt(matcher.group(3));
                if (year < MIN_YEAR || month < 1 || month > 12 || day < 1 || day > 31) {
                    continue;
                }
                return LocalDate.of(year, month, day);
            } catch (RuntimeException ignored) {
                // 继续尝试下一个候选日期。
            }
        }
        return null;
    }
}
