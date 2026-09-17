package com.zzy.finsight.component.marketdata;

import com.zzy.finsight.domain.stock.EvidenceSourceClasses;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import org.junit.jupiter.api.Test;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.time.LocalDateTime;

import static org.assertj.core.api.Assertions.assertThat;

class EvidenceCredibilityScorerTest {
    private static final LocalDate AS_OF = LocalDate.of(2026, 9, 1);
    private final EvidenceCredibilityScorer scorer = new EvidenceCredibilityScorer(
            new FinancialEvidenceSourcePriorityPolicy()
    );

    @Test
    void classifiesOfficialAuthorizedAndPublicHosts() {
        assertThat(scorer.classify(publicItem("https://www.sse.com.cn/disclosure/a", null, "")))
                .isEqualTo(EvidenceSourceClasses.OFFICIAL);
        assertThat(scorer.classify(publicItem("https://xueqiu.com/S/SH600519", null, "")))
                .isEqualTo(EvidenceSourceClasses.COMMUNITY);
        assertThat(scorer.classify(publicItem("https://www.cls.cn/detail/1", null, "")))
                .isEqualTo(EvidenceSourceClasses.JOURNALISM);
        assertThat(scorer.classify(publicItem("https://unknown-blog.example.com/post", null, "")))
                .isEqualTo(EvidenceSourceClasses.UNKNOWN);
        assertThat(scorer.classify(structuredItem("AUTHORIZED_MARKET")))
                .isEqualTo(EvidenceSourceClasses.AUTHORIZED);
        assertThat(scorer.classify(structuredItem("UPLOADED_REPORT")))
                .isEqualTo(EvidenceSourceClasses.UPLOADED_REPORT);
    }

    @Test
    void explicitSourceClassWinsOverDerivation() {
        FinancialEvidenceItem item = publicItem("https://xueqiu.com/S/SH600519", null, "JOURNALISM");
        assertThat(scorer.classify(item)).isEqualTo(EvidenceSourceClasses.JOURNALISM);
    }

    @Test
    void scoresDatedUndatedStaleAndAfterAsOfPublicEvidence() {
        EvidenceCredibilityScorer.Credibility dated = scorer.score(
                publicItem("https://www.cls.cn/detail/1", LocalDate.of(2026, 8, 20), ""), AS_OF);
        assertThat(dated.score()).isEqualByComparingTo("0.70");
        assertThat(dated.flags()).containsExactly(EvidenceCredibilityScorer.FLAG_DATED);

        EvidenceCredibilityScorer.Credibility undated = scorer.score(
                publicItem("https://www.cls.cn/detail/1", null, ""), AS_OF);
        assertThat(undated.score()).isEqualByComparingTo("0.60");
        assertThat(undated.flags()).containsExactly(EvidenceCredibilityScorer.FLAG_UNDATED);

        EvidenceCredibilityScorer.Credibility stale = scorer.score(
                publicItem("https://www.cls.cn/detail/1", LocalDate.of(2024, 1, 1), ""), AS_OF);
        assertThat(stale.score()).isEqualByComparingTo("0.55");
        assertThat(stale.flags()).containsExactly(
                EvidenceCredibilityScorer.FLAG_DATED, EvidenceCredibilityScorer.FLAG_STALE);

        EvidenceCredibilityScorer.Credibility afterAsOf = scorer.score(
                publicItem("https://www.cls.cn/detail/1", LocalDate.of(2026, 9, 15), ""), AS_OF);
        assertThat(afterAsOf.score()).isEqualByComparingTo("0.70");
        assertThat(afterAsOf.flags()).containsExactly(EvidenceCredibilityScorer.FLAG_AFTER_AS_OF);
    }

    @Test
    void structuredSourcesKeepBaseScoreWithoutFlags() {
        EvidenceCredibilityScorer.Credibility authorized = scorer.score(
                structuredItem("AUTHORIZED_MARKET"), AS_OF);
        assertThat(authorized.score()).isEqualByComparingTo("0.95");
        assertThat(authorized.flags()).isEmpty();
        assertThat(authorized.sourceClass()).isEqualTo(EvidenceSourceClasses.AUTHORIZED);
    }

    private FinancialEvidenceItem publicItem(String url, LocalDate publishedAt, String sourceClass) {
        return new FinancialEvidenceItem(
                "PUBLIC_RESEARCH", "公开网页", url, null, "latest", "RESEARCH_QUESTION_EVIDENCE",
                null, null, "正文内容", null, LocalDateTime.of(2026, 9, 1, 12, 0), "",
                "", "", sourceClass, publishedAt
        );
    }

    private FinancialEvidenceItem structuredItem(String sourceType) {
        return new FinancialEvidenceItem(
                sourceType, "数据源", "https://tushare.pro", null, "20260331", "OPERATING_REVENUE",
                BigDecimal.ONE, BigDecimal.ONE, "营业收入", new BigDecimal("0.90"),
                LocalDateTime.of(2026, 9, 1, 12, 0), ""
        );
    }
}
