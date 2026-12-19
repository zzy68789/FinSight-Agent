package com.zzy.finsight.domain.filing;

import java.math.BigDecimal;
import java.util.Map;

/** 公开公告和用户上传摘录的公共计算输入。上传件不拥有公告截止日语义。 */
public interface Statement {
    String ticker();
    String company();
    int year();
    String unit();
    String url();
    int quarterPage();
    Map<String, AnnualFiling.Row> rows();

    /** 复算前统一金额单位，不对无法确定的单位作默认推断。 */
    default BigDecimal yuan(String amount) {
        return yuan(amount, unit());
    }

    /** 同一规则用于单份年报和跨文件比较。 */
    static BigDecimal yuan(String amount, String unit) {
        return switch (unit) {
            case "元" -> new BigDecimal(amount);
            case "千元" -> new BigDecimal(amount).movePointRight(3);
            case "百万元" -> new BigDecimal(amount).movePointRight(6);
            default -> throw new IllegalStateException("未识别的报表单位 " + unit);
        };
    }
}
