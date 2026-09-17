package com.zzy.finsight.domain.stock;


import java.math.BigDecimal;
import java.time.LocalDate;
import java.time.LocalDateTime;

/**
 * 表示一条可追踪的金融证据。
 * @param sourceType 数据源类型。
 * @param sourceName 数据源名称。
 * @param url 数据来源地址。
 * @param pageNumber 证据所在页码。
 * @param reportPeriod 报告期。
 * @param metricName 指标名称。
 * @param rawValue 数据源原始数值。
 * @param normalizedValue 标准化后的数值。
 * @param excerpt 证据原文摘要。
 * @param confidence 证据置信度。
 * @param asOf 数据对应时间。
 * @param issueCode 数据问题编码。
 * @param subjectCode 证据所属的规范化证券代码，空值表示主证券旧证据。
 * @param comparisonSnapshotId 可比证券独立快照标识，主证券证据为空。
 * @param sourceClass 证据来源分类，见 {@link EvidenceSourceClasses}，空值表示由评分器按来源类型与域名推导。
 * @param publishedAt 证据内容发布时间，空值表示未解析到发布日期。
 */
public record FinancialEvidenceItem(
        String sourceType,
        String sourceName,
        String url,
        Integer pageNumber,
        String reportPeriod,
        String metricName,
        BigDecimal rawValue,
        BigDecimal normalizedValue,
        String excerpt,
        BigDecimal confidence,
        LocalDateTime asOf,
        String issueCode,
        String subjectCode,
        String comparisonSnapshotId,
        String sourceClass,
        LocalDate publishedAt
) {
    public FinancialEvidenceItem {
        subjectCode = subjectCode == null ? "" : subjectCode.trim().toUpperCase(java.util.Locale.ROOT);
        comparisonSnapshotId = comparisonSnapshotId == null ? "" : comparisonSnapshotId.trim();
        sourceClass = sourceClass == null ? "" : sourceClass.trim().toUpperCase(java.util.Locale.ROOT);
    }

    /** 兼容未携带来源分类和发布时间的既有证据构造方式。 */
    public FinancialEvidenceItem(
            String sourceType,
            String sourceName,
            String url,
            Integer pageNumber,
            String reportPeriod,
            String metricName,
            BigDecimal rawValue,
            BigDecimal normalizedValue,
            String excerpt,
            BigDecimal confidence,
            LocalDateTime asOf,
            String issueCode,
            String subjectCode,
            String comparisonSnapshotId
    ) {
        this(sourceType, sourceName, url, pageNumber, reportPeriod, metricName, rawValue,
                normalizedValue, excerpt, confidence, asOf, issueCode, subjectCode,
                comparisonSnapshotId, "", null);
    }

    /** 兼容未携带证券归属和可比快照标识的既有证据构造方式。 */
    public FinancialEvidenceItem(
            String sourceType,
            String sourceName,
            String url,
            Integer pageNumber,
            String reportPeriod,
            String metricName,
            BigDecimal rawValue,
            BigDecimal normalizedValue,
            String excerpt,
            BigDecimal confidence,
            LocalDateTime asOf,
            String issueCode
    ) {
        this(sourceType, sourceName, url, pageNumber, reportPeriod, metricName, rawValue,
                normalizedValue, excerpt, confidence, asOf, issueCode, "", "", "", null);
    }

    /** 只有没有任何问题编码的证据才可参与指标和审查。 */
    public boolean effective() {
        return issueCode == null || issueCode.isBlank();
    }

    /** 判断证据是否属于指定主证券，兼容历史未标证券代码的快照。 */
    public boolean belongsTo(String fullCode) {
        return subjectCode.isBlank()
                || subjectCode.equalsIgnoreCase(fullCode == null ? "" : fullCode.trim());
    }

    /** 返回保留全部元数据、仅替换问题编码的证据副本。 */
    public FinancialEvidenceItem withIssue(String newIssueCode) {
        return new FinancialEvidenceItem(
                sourceType, sourceName, url, pageNumber, reportPeriod, metricName, rawValue,
                normalizedValue, excerpt, confidence, asOf, newIssueCode, subjectCode,
                comparisonSnapshotId, sourceClass, publishedAt
        );
    }
}
