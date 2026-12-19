package com.zzy.finsight.service.impl;

import com.zzy.finsight.service.impl.ReportLayout.Block;
import com.zzy.finsight.service.impl.ReportLayout.Kind;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;

/** 生成可编辑的 Word 段落和表格，原件链接以独立关系存储。 */
final class WordReportRenderer {
    private static final String RELATIONS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
    private static final String OPEN_RELS = """
            <?xml version="1.0" encoding="UTF-8" standalone="yes"?>
            <Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
            """;

    private WordReportRenderer() {}

    /** 输出最小的 WordprocessingML 包，不携带外部模板或宏。 */
    static byte[] render(List<Block> blocks) throws IOException {
        try (var out = new ByteArrayOutputStream(); var zip = new ZipOutputStream(out)) {
            entry(zip, "[Content_Types].xml", """
                    <?xml version="1.0" encoding="UTF-8" standalone="yes"?>
                    <Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
                      <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
                      <Default Extension="xml" ContentType="application/xml"/>
                      <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
                    </Types>
                    """);
            entry(zip, "_rels/.rels", OPEN_RELS + "<Relationship Id=\"rId1\" Type=\"" + RELATIONS
                    + "/officeDocument\" Target=\"word/document.xml\"/></Relationships>");
            StringBuilder links = new StringBuilder(OPEN_RELS);
            StringBuilder body = new StringBuilder();
            boolean table = false;
            int index = 0;
            for (Block block : blocks) {
                if (block.table()) {
                    if (!table) body.append("<w:tbl><w:tblPr><w:tblW w:w=\"5000\" w:type=\"pct\"/>"
                            + "<w:tblBorders><w:insideH w:val=\"single\" w:sz=\"4\" w:color=\"D1E1DA\"/></w:tblBorders>"
                            + "</w:tblPr>");
                    table = true;
                    body.append(row(block));
                    continue;
                }
                if (table) body.append("</w:tbl>");
                table = false;
                String relation = "";
                if (!block.link().isEmpty()) {
                    relation = "ref" + (++index);
                    links.append("<Relationship Id=\"").append(relation).append("\" Type=\"")
                            .append(RELATIONS).append("/hyperlink\" Target=\"").append(xml(block.link()))
                            .append("\" TargetMode=\"External\"/>");
                }
                body.append(paragraph(block.kind(), block.text(), relation));
            }
            if (table) body.append("</w:tbl><w:p/>");
            entry(zip, "word/_rels/document.xml.rels", links + "</Relationships>");
            entry(zip, "word/document.xml", """
                    <?xml version="1.0" encoding="UTF-8" standalone="yes"?>
                    <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
                      xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
                      <w:body>
                        %s
                        <w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1100" w:right="1100" w:bottom="1100" w:left="1100"/></w:sectPr>
                      </w:body>
                    </w:document>
                    """.formatted(body));
            zip.finish();
            return out.toByteArray();
        }
    }

    private static String row(Block block) {
        boolean heading = block.kind() == Kind.HEADER;
        var text = new StringBuilder("<w:tr><w:trPr><w:cantSplit/>");
        if (heading) text.append("<w:tblHeader/>");
        text.append("</w:trPr>");
        for (String cell : block.cells()) {
            text.append("<w:tc><w:tcPr><w:tcW w:type=\"dxa\" w:w=\"")
                    .append(9700 / block.cells().size()).append("\"/>");
            if (heading) text.append("<w:shd w:fill=\"E6F3ED\"/>");
            text.append("</w:tcPr>").append(paragraph(block.kind(), cell, "")).append("</w:tc>");
        }
        return text.append("</w:tr>").toString();
    }

    /** 使用半磅字号和段落大纲级别，标题不单独落在页尾。 */
    private static String paragraph(Kind kind, String text, String rel) {
        int level = switch (kind) {
            case TITLE -> 0;
            case SECTION -> 1;
            case SUBSECTION -> 2;
            default -> -1;
        };
        int size = switch (kind) {
            case TITLE -> 38;
            case SECTION -> 29;
            case SUBSECTION -> 24;
            case QUOTE, HEADER, ROW -> 19;
            default -> 21;
        };
        boolean emphasis = level >= 0 || kind == Kind.HEADER;
        var p = new StringBuilder("<w:p><w:pPr>");
        if (level >= 0) p.append("<w:keepNext/>");
        p.append("<w:spacing w:before=\"").append(level >= 0 ? "200" : "70")
                .append("\" w:after=\"90\" w:line=\"316\" w:lineRule=\"auto\"/>");
        if (level >= 0) p.append("<w:outlineLvl w:val=\"").append(level).append("\"/>");
        p.append("</w:pPr>");
        if (!rel.isEmpty()) p.append("<w:hyperlink r:id=\"").append(rel).append("\">");
        p.append("<w:r><w:rPr><w:rFonts w:ascii=\"Arial\" w:eastAsia=\"Microsoft YaHei\"/>");
        if (emphasis) p.append("<w:b/>");
        p.append("<w:color w:val=\"").append(emphasis || !rel.isEmpty() ? "096954" : "213933")
                .append("\"/><w:sz w:val=\"").append(size)
                .append("\"/></w:rPr><w:t xml:space=\"preserve\">").append(xml(text)).append("</w:t></w:r>");
        if (!rel.isEmpty()) p.append("</w:hyperlink>");
        return p.append("</w:p>").toString();
    }

    private static String xml(String text) {
        return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
                .replace("\"", "&quot;").replace("'", "&apos;");
    }

    private static void entry(ZipOutputStream zip, String name, String contents) throws IOException {
        zip.putNextEntry(new ZipEntry(name));
        zip.write(contents.getBytes(StandardCharsets.UTF_8));
        zip.closeEntry();
    }
}
