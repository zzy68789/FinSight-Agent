package com.zzy.finsight.service.impl;

import com.zzy.finsight.dto.ReportResponse;
import com.zzy.finsight.service.impl.ReportLayout.Block;
import com.zzy.finsight.service.impl.ReportLayout.Kind;
import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.pdmodel.PDPage;
import org.apache.pdfbox.pdmodel.PDPageContentStream;
import org.apache.pdfbox.pdmodel.common.PDRectangle;
import org.apache.pdfbox.pdmodel.font.PDFont;
import org.apache.pdfbox.pdmodel.font.PDType0Font;
import org.apache.pdfbox.pdmodel.font.PDType1Font;
import org.apache.pdfbox.pdmodel.font.Standard14Fonts;
import org.apache.pdfbox.pdmodel.interactive.action.PDActionURI;
import org.apache.pdfbox.pdmodel.interactive.annotation.PDAnnotationLink;
import org.apache.pdfbox.pdmodel.interactive.annotation.PDBorderStyleDictionary;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

import java.awt.Color;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.text.BreakIterator;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/** 每次导出独占一个 PDFBox 文档及字体子集；按实际字体宽度排版中文和长链接。 */
final class PdfReportRenderer implements AutoCloseable {
    private static final PDRectangle PAPER = PDRectangle.A4;
    private static final float LEFT = 44;
    private static final float WIDTH = PAPER.getWidth() - LEFT * 2;
    private static final float TOP = PAPER.getHeight() - 76;
    private static final float BOTTOM = 58;
    private static final Color INK = new Color(26, 51, 46);
    private static final Color GREEN = new Color(5, 100, 80);
    private static final Color MUTED = new Color(83, 105, 98);
    private static final Color RULE = new Color(211, 226, 219);
    private final PDDocument document;
    private final ReportResponse report;
    private final PDFont font;
    private PDPage page;
    private PDPageContentStream stream;
    private float y;
    private boolean appendix;

    private PdfReportRenderer(PDDocument document, ReportResponse report, PDFont font) {
        this.document = document;
        this.report = report;
        this.font = font;
    }

    /** 导出前验证渲染字体，禁止以问号静默替换缺失的汉字。 */
    static byte[] render(ReportResponse report, List<Block> blocks, String fontPath) throws IOException {
        try (var doc = new PDDocument(); var out = new ByteArrayOutputStream()) {
            boolean chinese = report.content().codePoints().anyMatch(c -> c > 255);
            var font = selectFont(doc, fontPath, chinese);
            try (var renderer = new PdfReportRenderer(doc, report, font)) {
                renderer.newPage();
                for (Block block : blocks) {
                    if (block.table()) renderer.tableRow(block);
                    else renderer.paragraph(block);
                }
            } catch (IllegalArgumentException e) {
                throw new ResponseStatusException(HttpStatus.UNPROCESSABLE_ENTITY,
                        "当前字体未覆盖全部报告字符，请配置完整中文字体或导出 Word", e);
            }
            doc.save(out);
            return out.toByteArray();
        }
    }

    /** 优先使用明确配置的本机 TTF，随后查找常见系统路径。 */
    private static PDFont selectFont(PDDocument document, String path, boolean chinese) throws IOException {
        if (!chinese) return new PDType1Font(Standard14Fonts.FontName.HELVETICA);
        for (String candidate : List.of(path, "/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
                "/Library/Fonts/Arial Unicode.ttf", "C:\\Windows\\Fonts\\simhei.ttf",
                "C:\\Windows\\Fonts\\msyh.ttf", "C:\\Windows\\Fonts\\arialuni.ttf",
                "/usr/share/fonts/truetype/noto/NotoSansSC-Regular.ttf",
                "/usr/local/share/fonts/NotoSansSC-Regular.ttf")) {
            if (candidate == null || candidate.isBlank() || !Files.isRegularFile(Path.of(candidate))) continue;
            try {
                var font = PDType0Font.load(document, Path.of(candidate).toFile());
                font.getStringWidth("财报核验");
                return font;
            } catch (IOException | IllegalArgumentException ignored) {
                // 字体损坏、格式不受支持或缺字时继续查找。
            }
        }
        throw new ResponseStatusException(HttpStatus.UNPROCESSABLE_ENTITY,
                "未找到中文 TTF，请设置 finsight.export.font-path 或导出 Word");
    }

    private void newPage() throws IOException {
        close();
        page = new PDPage(PAPER);
        document.addPage(page);
        stream = new PDPageContentStream(document, page);
        y = TOP;
        draw("FinSight", LEFT, TOP + 35, 15, GREEN);
        String reference = "REPORT  " + report.id() + "    /    V" + report.version();
        draw(reference, LEFT + WIDTH - width(reference, 9), TOP + 35, 9, MUTED);
        rule(TOP + 23);
        rule(43);
        String note = font instanceof PDType0Font ? "仅作研究辅助，不构成投资建议。" : "For research only.";
        draw(note, LEFT, 27, 8.5f, MUTED);
        String number = Integer.toString(document.getNumberOfPages());
        draw(number, LEFT + WIDTH - width(number, 9), 27, 9, MUTED);
    }

    /** 标题与下段预留在同页；短段落整体换页，超长段落可跨页。 */
    private void paragraph(Block block) throws IOException {
        Kind kind = block.kind();
        if (kind == Kind.SECTION && block.text().equals("引用与数据快照")) {
            appendix = true;
            if (y < TOP - 100) newPage();
        }
        boolean heading = kind == Kind.TITLE || kind == Kind.SECTION || kind == Kind.SUBSECTION;
        float size = switch (kind) {
            case TITLE -> 21;
            case SECTION -> 14;
            case SUBSECTION -> 12;
            case QUOTE -> 9.6f;
            default -> appendix ? 9.2f : 10.5f;
        };
        Color color = heading || !block.link().isEmpty() ? GREEN : kind == Kind.QUOTE ? MUTED : INK;
        float leading = size * (heading ? 1.45f : 1.6f);
        float before = heading && y < TOP ? 9 : 0;
        var lines = wrap(block.text(), size, WIDTH);
        float need = before + lines.size() * leading + (heading ? 42 : 3);
        if (need < TOP - BOTTOM && y - need < BOTTOM) newPage();
        if (y < TOP) y -= before;
        for (String line : lines) {
            if (y - leading < BOTTOM) newPage();
            draw(line, LEFT, y - size, size, color);
            if (!block.link().isEmpty()) link(block.link(), y - leading, width(line, size), leading);
            y -= leading;
        }
        y -= appendix ? 3 : 5;
    }

    /** 分配真实列宽，按最深单元格确定行高。过大的非标准表格退回可换页的段落。 */
    private void tableRow(Block block) throws IOException {
        int count = block.cells().size();
        if (count < 1 || count > 8) {
            paragraph(new Block(Kind.TEXT, String.join(" | ", block.cells()), List.of(), ""));
            return;
        }
        boolean heading = block.kind() == Kind.HEADER;
        float cellWidth = WIDTH / count;
        List<List<String>> cells = new ArrayList<>();
        int rows = 1;
        for (String cell : block.cells()) {
            var parts = wrap(cell, 9.5f, cellWidth - 12);
            cells.add(parts);
            rows = Math.max(rows, parts.size());
        }
        float height = rows * 14 + 10;
        if (height > TOP - BOTTOM) {
            paragraph(new Block(Kind.TEXT, String.join(" | ", block.cells()), List.of(), ""));
            return;
        }
        if (y - height - (heading ? 26 : 0) < BOTTOM) newPage();
        if (heading) {
            stream.setNonStrokingColor(new Color(226, 241, 234));
            stream.addRect(LEFT, y - height, WIDTH, height);
            stream.fill();
        }
        for (int i = 0; i < count; i++) {
            float top = y - 16;
            for (String line : cells.get(i)) {
                float x = LEFT + cellWidth * i;
                draw(line, x + (i == 0 ? 6 : cellWidth - 6 - width(line, 9.5f)), top, 9.5f, heading ? GREEN : INK);
                top -= 14;
            }
        }
        y -= height;
        rule(y);
    }

    /** 中文按行边界换行，无法整体容纳的链接再按 Unicode 码点拆开。 */
    private List<String> wrap(String text, float size, float max) throws IOException {
        var lines = new ArrayList<String>();
        var breaks = BreakIterator.getLineInstance(Locale.CHINA);
        breaks.setText(text);
        var line = new StringBuilder();
        float used = 0;
        for (int a = breaks.first(), b = breaks.next(); b != BreakIterator.DONE; a = b, b = breaks.next()) {
            String part = text.substring(a, b);
            float partWidth = width(part, size);
            if (used + partWidth > max && !line.isEmpty()) {
                lines.add(line.toString().stripTrailing());
                line.setLength(0);
                used = 0;
            }
            if (partWidth <= max) {
                line.append(part);
                used += partWidth;
                continue;
            }
            for (int cp : part.codePoints().toArray()) {
                String glyph = Character.toString(cp);
                float w = width(glyph, size);
                if (used + w > max) {
                    lines.add(line.toString());
                    line.setLength(0);
                    used = 0;
                }
                line.append(glyph);
                used += w;
            }
        }
        if (!line.isEmpty()) lines.add(line.toString().stripTrailing());
        return lines;
    }

    private void rule(float yPos) throws IOException {
        stream.setStrokingColor(RULE);
        stream.setLineWidth(.6f);
        stream.moveTo(LEFT, yPos);
        stream.lineTo(LEFT + WIDTH, yPos);
        stream.stroke();
    }

    private void draw(String text, float x, float baseline, float size, Color color) throws IOException {
        stream.beginText();
        stream.setFont(font, size);
        stream.setNonStrokingColor(color);
        stream.newLineAtOffset(x, baseline);
        stream.showText(text);
        stream.endText();
    }

    private float width(String text, float size) throws IOException {
        return font.getStringWidth(text) * size / 1000;
    }

    private void link(String url, float bottom, float width, float height) throws IOException {
        var link = new PDAnnotationLink();
        link.setRectangle(new PDRectangle(LEFT, bottom, width, height));
        var border = new PDBorderStyleDictionary();
        border.setWidth(0);
        link.setBorderStyle(border);
        var action = new PDActionURI();
        action.setURI(url);
        link.setAction(action);
        page.getAnnotations().add(link);
    }

    @Override
    public void close() throws IOException {
        if (stream != null) stream.close();
        stream = null;
    }
}
