package com.zzy.finsight.component.review;

import org.springframework.stereotype.Component;

/**
 * 从历史已通过报告中确定性提取结论摘要，供同一标的再次研究时注入撰写上下文。
 */
@Component
public class PreviousConclusionExtractor {
    private static final String CONCLUSION_HEADING = "## 8.";
    private static final int MAX_SUMMARY_LENGTH = 500;
    private static final int FALLBACK_SUMMARY_LENGTH = 400;

    /** 提取报告第 8 节的结论要点；缺少固定章节时退化为开头摘要，均截断为纯文本。 */
    public String extract(String reportContent) {
        if (reportContent == null || reportContent.isBlank()) {
            return "";
        }
        int headingIndex = reportContent.indexOf(CONCLUSION_HEADING);
        if (headingIndex >= 0) {
            int contentStart = reportContent.indexOf('\n', headingIndex);
            if (contentStart < 0) {
                return "";
            }
            String rest = reportContent.substring(contentStart + 1);
            int nextHeading = rest.indexOf("\n#");
            String section = nextHeading < 0 ? rest : rest.substring(0, nextHeading);
            return truncate(collapse(section));
        }
        return truncate(collapse(reportContent), FALLBACK_SUMMARY_LENGTH);
    }

    private String collapse(String text) {
        return text == null ? "" : text.replaceAll("\\s+", " ").trim();
    }

    private String truncate(String text) {
        return truncate(text, MAX_SUMMARY_LENGTH);
    }

    private String truncate(String text, int limit) {
        if (text == null || text.isBlank()) {
            return "";
        }
        return text.length() <= limit ? text : text.substring(0, limit);
    }
}
