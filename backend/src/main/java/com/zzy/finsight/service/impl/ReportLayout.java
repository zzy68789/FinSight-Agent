package com.zzy.finsight.service.impl;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.regex.Pattern;

/** 读取系统报告使用的 Markdown 子集，为 PDF 和 Word 提供相同的正文与表格。 */
final class ReportLayout {
    private static final Pattern LINK = Pattern.compile("\\[([^]\\n]+)]\\((https?://[^\\s)]+)\\)");
    enum Kind { TITLE, SECTION, SUBSECTION, QUOTE, BULLET, TEXT, HEADER, ROW }

    /**
     * 一个段落或一行表格。
     * @param kind 内容类型
     * @param text 纯文本段落
     * @param cells 表格单元格
     * @param link 原件地址
     */
    record Block(Kind kind, String text, List<String> cells, String link) {
        boolean table() {
            return kind == Kind.HEADER || kind == Kind.ROW;
        }
    }

    private ReportLayout() {}

    /** 保留引用编号与原文，不把内部生成标记、分隔行或强调语法打印给读者。 */
    static List<Block> parse(String markdown) {
        List<Block> blocks = new ArrayList<>();
        boolean table = false;
        for (String raw : markdown.lines().toList()) {
            String line = raw.strip();
            if (line.isBlank() || line.matches("<!--\\s*FinSight\\s+(generation-mode|fallback-reason):.*?-->")) {
                table = false;
                continue;
            }
            if (line.startsWith("|") && line.endsWith("|") && line.length() > 2) {
                if (line.matches("[|\\s:\\-]+")) continue;
                List<String> cells = Arrays.stream(line.substring(1, line.length() - 1).split("\\|", -1))
                        .map(ReportLayout::clean).toList();
                blocks.add(new Block(table ? Kind.ROW : Kind.HEADER, "", cells, ""));
                table = true;
                continue;
            }
            table = false;
            Kind kind = Kind.TEXT;
            if (line.startsWith("# ")) kind = Kind.TITLE;
            else if (line.startsWith("## ")) kind = Kind.SECTION;
            else if (line.startsWith("### ")) kind = Kind.SUBSECTION;
            else if (line.startsWith("> ")) kind = Kind.QUOTE;
            else if (line.matches("^[-*+] .+")) kind = Kind.BULLET;
            var links = LINK.matcher(line);
            var matches = links.results().toList();
            String url = "";
            if (matches.size() == 1) {
                url = matches.get(0).group(2);
                line = links.replaceAll("$1");
            }
            String plain = clean(line.replaceFirst("^(?:#{1,6}|[-*+>])\\s+", ""));
            if (kind == Kind.BULLET && !plain.startsWith("[E")) plain = "- " + plain;
            blocks.add(new Block(kind, plain, List.of(), url));
        }
        return List.copyOf(blocks);
    }

    private static String clean(String text) {
        return text.strip().replace("**", "").replace("__", "").replace('\t', ' ')
                .replaceAll("[\\x00-\\x08\\x0B\\x0C\\x0E-\\x1F]", "");
    }
}
