package com.zzy.finsight.dto.filing;

import java.util.List;

/**
 * 同一年度在两份连续年报中的列报差异。
 * @param current 本年年报
 * @param previous 上年年报
 * @param rows 三项同口径对照
 */
public record PeriodComparison(Document current, Document previous, List<Item> rows) {
    /**
     * @param ticker 证券代码
     * @param company 文件记载的公司简称
     * @param year 年报年份
     * @param page 财务数据所在的物理页
     * @param unit 原表金额单位
     * @param sha256 PDF 字节摘要
     * @param url 已核实的公开示例原件链接，上传件留空
     */
    public record Document(String ticker, String company, int year, int page, String unit,
                           String sha256, String url) {}

    /**
     * @param id 指标标识
     * @param name 统一展示名
     * @param state SAME 原值一致、ADJUSTED 有明确调整、REVIEW 仍有差异需复核
     * @param original 上年年报本期列，保留其原表单位
     * @param beforeAdjustment 本年年报上期调整前列，未列示时为空
     * @param comparative 本年年报用于计算同比的上期列
     * @param current 本年年报本期列
     * @param deltaYuan 上期比较数减原披露数，按元计算
     * @param reportedRate 本期金额按本年报上期列复算的同比百分数
     * @param unadjustedRate 用上年原披露额代入的对照同比百分数
     * @param impact 两种计算结果的差额，按百分点展示
     */
    public record Item(String id, String name, String state, String original, String beforeAdjustment,
                       String comparative, String current, String deltaYuan, String reportedRate,
                       String unadjustedRate, String impact) {}
}
