package com.zzy.finsight.service.impl;

import com.zzy.finsight.dto.ReportResponse;
import com.zzy.finsight.dto.report.ExportedReport;
import com.zzy.finsight.service.ReportExportService;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ResponseStatusException;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Locale;

/** 将同一份已归档报告导出为 Markdown 源文件或适于阅读的 PDF、Word 文档。 */
@Service
public class ReportExportServiceImpl implements ReportExportService {
    /** PDF 优先字体路径，未指定时查找本机字体。 */
    @Value("${finsight.export.font-path:}")
    private String fontPath = "";

    /** Markdown 保留原始生成标记，排版版式使用清洗后的内容块。 */
    public ExportedReport export(ReportResponse report, String format) {
        String normalized = format == null || format.isBlank() ? "pdf" : format.toLowerCase(Locale.ROOT).trim();
        if ("markdown".equals(normalized)) normalized = "md";
        String thread = report.threadId() == null || report.threadId().isBlank() ? "unknown"
                : report.threadId().replaceAll("[^a-zA-Z0-9._-]", "-");
        String filename = "report-%s-v%d.%s".formatted(thread, report.version(), normalized);
        try {
            return switch (normalized) {
                case "pdf" -> new ExportedReport(filename, "application/pdf",
                        PdfReportRenderer.render(report, ReportLayout.parse(report.content()), fontPath));
                case "docx" -> new ExportedReport(filename,
                        "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
                        WordReportRenderer.render(ReportLayout.parse(report.content())));
                case "md" -> new ExportedReport(filename, "text/markdown;charset=UTF-8",
                        report.content().getBytes(StandardCharsets.UTF_8));
                default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "不支持的报告格式");
            };
        } catch (IOException e) {
            throw new ResponseStatusException(HttpStatus.INTERNAL_SERVER_ERROR, "报告导出失败", e);
        }
    }
}
