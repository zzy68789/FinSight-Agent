package com.zzy.finsight.domain.stock;

import java.util.List;

/**
 * 表示多空辩论轮次中一方对另一方既有论据的结构化反驳。
 * @param challengerSide 发起反驳的立场，取值为 BULL 或 BEAR。
 * @param targetTitle 被反驳论据的标题，由 Java 侧按索引确定，不采用模型回显。
 * @param statement 反驳陈述，只指出对方证据或逻辑缺口，不包含交易建议。
 * @param evidenceRefs 反驳引用的证据编号，例如 E1。
 */
public record DebateRebuttal(
        String challengerSide,
        String targetTitle,
        String statement,
        List<String> evidenceRefs
) {
    public DebateRebuttal {
        evidenceRefs = evidenceRefs == null ? List.of() : List.copyOf(evidenceRefs);
    }
}
