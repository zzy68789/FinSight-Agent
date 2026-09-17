package com.zzy.finsight.domain.stock;

/**
 * 集中定义金融证据的来源分类编码，供可信度评分和报告附录使用。
 */
public final class EvidenceSourceClasses {
    /** 交易所、法定披露平台或监管机构原文。 */
    public static final String OFFICIAL = "OFFICIAL";
    /** 授权结构化行情与财务数据。 */
    public static final String AUTHORIZED = "AUTHORIZED";
    /** 结构化财务报告解析结果。 */
    public static final String STRUCTURED_REPORT = "STRUCTURED_REPORT";
    /** 用户上传报告解析结果。 */
    public static final String UPLOADED_REPORT = "UPLOADED_REPORT";
    /** 财经新闻媒体正文。 */
    public static final String JOURNALISM = "JOURNALISM";
    /** 企业官网、营销推广类页面。 */
    public static final String CORPORATE = "CORPORATE";
    /** 社区、论坛、自媒体讨论内容。 */
    public static final String COMMUNITY = "COMMUNITY";
    /** 无法归类的公开来源。 */
    public static final String UNKNOWN = "UNKNOWN";

    private EvidenceSourceClasses() {
    }
}
