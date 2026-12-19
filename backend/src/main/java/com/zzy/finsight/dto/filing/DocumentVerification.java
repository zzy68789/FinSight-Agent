package com.zzy.finsight.dto.filing;

import com.fasterxml.jackson.annotation.JsonProperty;
import com.zzy.finsight.component.filing.ProfitBridge;
import com.zzy.finsight.domain.filing.UploadedStatement;
import com.zzy.finsight.component.filing.ClaimVerifier;
import com.zzy.finsight.component.filing.FilingCalculator;
import com.zzy.finsight.component.filing.ClaimVerifier.Check;
import com.zzy.finsight.component.filing.FilingCalculator.Fact;

import java.util.List;

/**
 * 上传原件的核验结果，仅与本文件内容比较，不证明文件真伪或公开披露时间。
 * @param ticker 文件中识别的六位代码
 * @param company 文件中的公司简称
 * @param year 主表对应的年度
 * @param sha256 原始文件摘要
 * @param unit 识别出的人民币金额单位
 * @param facts 三项可追溯到原页的主要会计数据
 * @param checks 逐项核验结果，未提供文本时为空
 */
public record DocumentVerification(String ticker, String company, int year, String sha256, String unit,
                                   List<Fact> facts, List<Check> checks) {
    /** 多期对照与单份核验共用原件计算方式，不接受外部传入核验结果。 */
    public static DocumentVerification from(UploadedStatement statement, String text) {
        var facts = FilingCalculator.summary(statement);
        return new DocumentVerification(statement.ticker(), statement.company(), statement.year(),
                statement.sha256(), statement.unit(), facts, ClaimVerifier.verify(text, statement, facts));
    }

    /** 仅用本次上传件的年度列计算，不补入其他来源。 */
    @JsonProperty("profitBridge")
    public ProfitBridge profitBridge() {
        return ProfitBridge.from(facts);
    }
}
