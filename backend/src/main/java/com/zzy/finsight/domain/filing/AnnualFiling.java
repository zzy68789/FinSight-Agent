package com.zzy.finsight.domain.filing;

import java.time.LocalDate;
import java.util.List;
import java.util.Map;

/**
 * 披露时点冻结的合并报表摘录。页码从 PDF 文件第一页开始计数。
 * @param ticker 六位证券代码
 * @param company 公司简称
 * @param year 会计年度
 * @param published 公告日期
 * @param url 原始年报链接
 * @param sha256 原文件校验值
 * @param unit 原表金额单位
 * @param quarterPage 分季度数据页
 * @param rows 以指标标识为键的摘录
 */
public record AnnualFiling(String ticker, String company, int year, LocalDate published, String url,
                           String sha256, String unit, int quarterPage, Map<String, Row> rows) implements Statement {
    public AnnualFiling {
        rows = Map.copyOf(rows);
    }

    /**
     * 保留原表小数位。成本按减项的绝对金额记录，现金流保留正负号。
     * @param page 本期及比较期数据所在页
     * @param current 本期列
     * @param prior 上期列
     * @param quarters 当年各单季值，不适用时为空列表
     */
    public record Row(int page, String current, String prior, List<String> quarters) {
        public Row {
            quarters = quarters == null ? List.of() : List.copyOf(quarters);
        }
    }

    public String title() {
        return company + " " + year + " 年年度报告";
    }

    public String period() {
        return year + "1231";
    }
}
