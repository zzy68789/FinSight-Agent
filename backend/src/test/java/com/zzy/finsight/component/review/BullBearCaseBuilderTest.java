package com.zzy.finsight.component.review;

import com.zzy.finsight.domain.stock.BullBearResearchResult;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import com.zzy.finsight.domain.stock.FinancialMetricResult;
import com.zzy.finsight.domain.stock.FinancialRiskAssessment;
import com.zzy.finsight.domain.stock.FinancialSnapshot;
import com.zzy.finsight.domain.stock.StockSubject;
import org.junit.jupiter.api.Test;

import java.math.BigDecimal;
import java.time.LocalDateTime;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

class BullBearCaseBuilderTest {
    private final BullBearCaseBuilder builder = new BullBearCaseBuilder();

    @Test
    void buildsEvidenceBoundBullAndBearCasesWithoutTradingAdvice() {
        FinancialSnapshot snapshot = new FinancialSnapshot(
                new StockSubject("600519", "SH", "600519.SH", "贵州茅台", "食品饮料"),
                "20260331",
                "hybrid",
                List.of(
                        evidence("OPERATING_REVENUE", "本期营业收入 539 亿元"),
                        evidence("OPERATING_REVENUE_PRIOR", "上年同期营业收入 506 亿元"),
                        evidence("TOTAL_LIABILITIES", "总负债 38 亿元"),
                        evidence("TOTAL_ASSETS", "总资产 50 亿元")
                ),
                LocalDateTime.of(2026, 7, 17, 10, 0)
        );
        List<FinancialMetricResult> metrics = List.of(
                metric("营收同比", "6.52%", "6.52", "OPERATING_REVENUE", "OPERATING_REVENUE_PRIOR"),
                metric("资产负债率", "76.00%", "76.00", "TOTAL_LIABILITIES", "TOTAL_ASSETS")
        );

        BullBearResearchResult result = builder.analyze(
                snapshot,
                metrics,
                new FinancialRiskAssessment(new BigDecimal("6.2"), "MEDIUM", List.of(), List.of())
        );

        assertThat(result.bullCases()).hasSize(1);
        assertThat(result.bullCases().get(0).evidenceRefs()).containsExactly("E1", "E2");
        assertThat(result.bearCases()).hasSize(1);
        assertThat(result.bearCases().get(0).evidenceRefs()).containsExactly("E3", "E4");
        assertThat(result.synthesis()).contains("不构成投资建议");
        assertThat(result.bullCases()).allMatch(claim -> !claim.statement().contains("买入"));
    }

    @Test
    void runsDebateRoundWithJavaValidatedRebuttals() {
        BullBearCaseBuilder debating = new BullBearCaseBuilder((prompt, modelType) -> """
                {"rebuttals":[
                  {"challenger":"BEAR","targetIndex":0,"statement":"正向条件仅依据同比单季数据，缺少现金流交叉验证。","evidenceRefs":["E1","E99"]},
                  {"challenger":"BULL","targetIndex":0,"statement":"资产负债率口径未剔除季节性因素，可能高估压力。","evidenceRefs":["E3","E4"]}
                ]}
                """);

        BullBearResearchResult result = debating.analyze(snapshot(), metrics(), risk());

        assertThat(result.debateStatus()).isEqualTo("COMPLETED");
        assertThat(result.debate()).hasSize(2);
        assertThat(result.debate().get(0).challengerSide()).isEqualTo("BEAR");
        assertThat(result.debate().get(0).targetTitle()).isEqualTo("正向指标");
        assertThat(result.debate().get(0).evidenceRefs()).containsExactly("E1");
        assertThat(result.debate().get(1).challengerSide()).isEqualTo("BULL");
        assertThat(result.debate().get(1).targetTitle()).isEqualTo("压力指标");
        assertThat(result.debate().get(1).evidenceRefs()).containsExactly("E3", "E4");
    }

    @Test
    void degradesToSingleRoundWhenLlmUnavailable() {
        BullBearResearchResult result = builder.analyze(snapshot(), metrics(), risk());

        assertThat(result.debate()).isEmpty();
        assertThat(result.debateStatus()).isEqualTo("DEGRADED_LLM_UNAVAILABLE");
        assertThat(result.bullCases()).isNotEmpty();
        assertThat(result.bearCases()).isNotEmpty();
        assertThat(result.status()).isEqualTo("COMPLETED");
    }

    @Test
    void filtersInvalidRebuttalsAndMarksDebateDegraded() {
        BullBearCaseBuilder invalid = new BullBearCaseBuilder((prompt, modelType) -> """
                {"rebuttals":[
                  {"challenger":"BEAR","targetIndex":9,"statement":"索引越界的反驳"},
                  {"challenger":"BULL","targetIndex":0,"statement":"建议满仓买入","evidenceRefs":["E1"]},
                  {"challenger":"BEAR","targetIndex":0,"statement":"重复方向的反驳"}
                ]}
                """);

        BullBearResearchResult result = invalid.analyze(snapshot(), metrics(), risk());

        assertThat(result.debate()).isEmpty();
        assertThat(result.debateStatus()).isEqualTo("DEGRADED_INVALID_OUTPUT");
    }

    private FinancialSnapshot snapshot() {
        return new FinancialSnapshot(
                new StockSubject("600519", "SH", "600519.SH", "贵州茅台", "食品饮料"),
                "20260331",
                "hybrid",
                List.of(
                        evidence("OPERATING_REVENUE", "本期营业收入 539 亿元"),
                        evidence("OPERATING_REVENUE_PRIOR", "上年同期营业收入 506 亿元"),
                        evidence("TOTAL_LIABILITIES", "总负债 38 亿元"),
                        evidence("TOTAL_ASSETS", "总资产 50 亿元")
                ),
                LocalDateTime.of(2026, 7, 17, 10, 0)
        );
    }

    private List<FinancialMetricResult> metrics() {
        return List.of(
                metric("营收同比", "6.52%", "6.52", "OPERATING_REVENUE", "OPERATING_REVENUE_PRIOR"),
                metric("资产负债率", "76.00%", "76.00", "TOTAL_LIABILITIES", "TOTAL_ASSETS")
        );
    }

    private FinancialRiskAssessment risk() {
        return new FinancialRiskAssessment(new BigDecimal("6.2"), "MEDIUM", List.of(), List.of());
    }

    private FinancialMetricResult metric(
            String name,
            String display,
            String value,
            String... evidenceRefs
    ) {
        return new FinancialMetricResult(
                name,
                new BigDecimal(value),
                display,
                "测试公式",
                "v1",
                "OK",
                "",
                List.of(evidenceRefs)
        );
    }

    private FinancialEvidenceItem evidence(String metricName, String excerpt) {
        return new FinancialEvidenceItem(
                "AUTHORIZED_MARKET",
                "测试数据源",
                "https://example.com",
                null,
                "20260331",
                metricName,
                BigDecimal.ONE,
                BigDecimal.ONE,
                excerpt,
                new BigDecimal("0.90"),
                LocalDateTime.of(2026, 7, 17, 9, 0),
                ""
        );
    }
}
