package com.zzy.finsight.dto.filing;

import com.fasterxml.jackson.annotation.JsonProperty;
import com.zzy.finsight.component.filing.ProfitBridge;
import com.zzy.finsight.component.filing.ClaimVerifier.Check;
import com.zzy.finsight.component.filing.FilingCalculator.Fact;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

import java.time.LocalDate;
import java.util.List;

/**
 * 核验不写入用户报告库。没有公开依据时绝不返回数字或建议。
 * @param state READY、NOT_DISCLOSED 或 DATA_MISSING
 * @param url 年报原件
 * @param sha256 原件校验值
 * @param unit 披露单位
 * @param facts 对应年报可核验的指标
 * @param checks 每个数字的核验记录
 */
public record FilingVerification(String state, String url, String sha256, String unit,
                                 List<Fact> facts, List<Check> checks) {
    /** 未披露或比较列缺失时不返回任何拆解数据。 */
    @JsonProperty("profitBridge")
    public ProfitBridge profitBridge() {
        return "READY".equals(state) ? ProfitBridge.from(facts) : null;
    }

    /**
     * 请求只允许选择服务端内置的公告，不提供任意 URL 取数能力。
     * @param ticker 证券代码
     * @param year 选中的会计年度
     * @param asOfDate 只使用此日及以前已披露的数据
     * @param text 待核验的短文本，空字符串仅查看原表
     */
    public record Request(@NotNull @Pattern(regexp = "[0-9]{6}") String ticker, int year,
                          @NotNull LocalDate asOfDate, @NotNull @Size(max = 2000) String text) {}
}
