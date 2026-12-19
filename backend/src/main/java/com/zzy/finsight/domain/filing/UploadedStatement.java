package com.zzy.finsight.domain.filing;

import java.util.Map;

/**
 * 从本次上传件提取的内容，不得进入公开目录或自动作为研究报告数据源。
 * @param ticker PDF 正文中的证券代码
 * @param company 公司简称
 * @param year 文件标题给出的会计年度
 * @param unit 主要会计数据表的金额单位
 * @param sha256 文件原始字节的摘要
 * @param rows 仅保留可唯一定位的三项年度数字
 * @param originalPrior 有明确调整列时的上年调整前金额，计算使用调整后金额
 * @param profitLabel 归母净利润在原表中的确切名称
 */
public record UploadedStatement(String ticker, String company, int year, String unit, String sha256,
                                Map<String, AnnualFiling.Row> rows, Map<String, String> originalPrior,
                                String profitLabel) implements Statement {
    public UploadedStatement {
        rows = Map.copyOf(rows);
        originalPrior = Map.copyOf(originalPrior);
    }

    /** 上传原件没有外部地址，浏览器用本地文件加页码打开。 */
    @Override
    public String url() {
        return "";
    }

    /** 上传核验仅支持全年，不把单季表串入年度表。 */
    @Override
    public int quarterPage() {
        return 0;
    }
}
