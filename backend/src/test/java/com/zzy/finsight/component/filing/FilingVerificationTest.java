package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.dto.filing.FilingVerification;
import com.zzy.finsight.service.impl.FilingServiceImpl;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.web.server.ResponseStatusException;

import java.io.IOException;
import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.List;

import static org.assertj.core.api.Assertions.*;

class FilingVerificationTest {
    private final ObjectMapper mapper = new ObjectMapper().findAndRegisterModules();
    private final FilingCatalog catalog = new FilingCatalog(mapper);
    private final FilingServiceImpl service = new FilingServiceImpl(catalog, null);
    private final LocalDate cutoff = LocalDate.of(2026, 4, 17);

    FilingVerificationTest() throws IOException {}

    private FilingVerification verify(String ticker, int year, String text) {
        return service.verify(new FilingVerification.Request(ticker, year, cutoff, text));
    }

    @Test
    void publicationCutoffBlocksAllFinancialValuesAndControlsLatest() {
        var early = service.verify(new FilingVerification.Request("600519", 2025, cutoff.minusDays(1), "营业收入1元"));
        assertThat(early.state()).isEqualTo("NOT_DISCLOSED");
        assertThat(early.facts()).isEmpty();
        assertThat(early.checks()).isEmpty();
        assertThat(early.url()).isNull();
        assertThat(catalog.latest("600519", cutoff.minusDays(1)).orElseThrow().year()).isEqualTo(2024);
        assertThat(catalog.latest("600519", cutoff).orElseThrow().year()).isEqualTo(2025);
        assertThat(verify("600000", 2024, "").state()).isEqualTo("DATA_MISSING");
        assertThat(verify("600519", 2025, "").checks()).isEmpty();
    }

    @Test
    void eachEditionReconcilesWithPreviousOriginalAndHasCompleteSources() throws Exception {
        assertThat(catalog.notices()).hasSize(4);
        for (var n : catalog.notices()) {
            var f = catalog.find(n.ticker(), n.year(), n.published()).orElseThrow();
            catalog.find(n.ticker(), n.year() - 1, n.published()).ifPresent(prev ->
                    f.rows().forEach((key, row) -> assertThat(f.yuan(row.prior()))
                            .isEqualByComparingTo(prev.yuan(prev.rows().get(key).current()))));
            var v = verify(n.ticker(), n.year(), "");
            assertThat(v.facts()).hasSize(23).allSatisfy(fact -> {
                assertThat(fact.value()).isNotBlank();
                assertThat(fact.sources()).allSatisfy(s -> assertThat(s.url()).endsWith("#page=" + s.page()));
                assertThat(fact.sources()).isNotEmpty();
            });
            assertThat(mapper.writeValueAsString(v)).doesNotContain("\"exact\":", "\"delta\":");
        }
    }

    @Test
    void parsesSeparateNumbersAndRepairsOnlyTheIncorrectSpans() {
        String draft = "贵州茅台2025年营业收入 1720.54 亿元，同比下降 1.21%。\n"
                + "归母净利润为 823.20 亿元，同比增长 4.53%。\n经营现金流净额 924.64 亿元。";
        var checks = verify("600519", 2025, draft).checks();
        assertThat(checks).extracting(ClaimVerifier.Check::status)
                .containsExactly("MISMATCH", "MATCH", "MATCH", "MISMATCH", "MISMATCH");
        assertThat(checks.get(0).reason()).contains("营业总收入");
        assertThat(checks.get(3).reason()).contains("方向");
        assertThat(checks.get(4).reason()).contains("上年同期");
        var corrected = new StringBuilder(draft);
        for (int i = checks.size() - 1; i >= 0; i--) {
            var c = checks.get(i);
            assertThat(draft.substring(c.start(), c.end())).isEqualTo(c.actual());
            if (c.status().equals("MISMATCH")) corrected.replace(c.start(), c.end(), c.expected());
        }
        assertThat(corrected.toString()).contains("1688.38亿元", "下降4.53%", "615.22亿元");
        assertThat(verify("600519", 2025, corrected.toString()).checks())
                .hasSize(5).allMatch(c -> c.status().equals("MATCH"));
    }

    @Test
    void handlesOriginalThousandsGroupingAndNegativeFourthQuarter() {
        var v = verify("000333", 2025, "美的集团2025年营业收入456,451,731千元，同比增长12.11%；"
                + "Q4经营现金流净额为-37.20亿元，同比下降1600.70%。\n归母净利润 439.45 亿元。");
        assertThat(v.checks()).hasSize(5);
        assertThat(v.checks().get(0).status()).isEqualTo("MATCH");
        assertThat(v.checks().get(1).status()).isEqualTo("MATCH");
        assertThat(v.checks().get(2).status()).isEqualTo("MATCH");
        assertThat(v.checks().get(3).quarter()).isEqualTo(4);
        assertThat(v.checks().get(4).status()).isEqualTo("MATCH");
        var quarter = v.facts().stream().filter(f -> f.id().equals("cash") && f.quarter() == 4).findFirst().orElseThrow();
        assertThat(quarter.sources()).extracting(FilingCalculator.Source::page).containsExactly(11, 10);
        assertThat(quarter.exact()).isEqualByComparingTo("-3720155000");
        assertThat(quarter.prior()).isEqualByComparingTo("247891000");
        var unit = verify("000333", 2025, "营业收入 456451731元").checks().get(0);
        assertThat(unit.reason()).contains("单位");
        assertThat(unit.expected()).isEqualTo("456451731000元");
    }

    @Test
    void percentagePointsUseUnroundedBase() {
        var v = verify("600519", 2025, "毛利率91.18%，同比下降0.75个百分点。资产负债率16.42%。");
        assertThat(v.checks()).hasSize(3).allMatch(c -> c.status().equals("MATCH"));
        assertThat(FilingCalculator.percent(BigDecimal.ONE, BigDecimal.ZERO)).isNull();
        assertThat(FilingCalculator.percent(BigDecimal.ONE, BigDecimal.TEN.negate())).isNull();
    }

    @ParameterizedTest
    @ValueSource(strings = {"2024年营业收入1688.38亿元", "美的集团营业收入1688.38亿元", "营业收入1688.38",
            "净利润823.20亿元", "营业收入增长1亿元", "毛利率增长2%", "Q2资产负债率16.42%",
            "没有数字", "扣非归母净利润823.20亿元", "归母净利润下降-4.53%", "营收同比1个百分点",
            "营业收入环比增长4%", "Q1至Q3营业收入1688亿元", "去年营业收入1688亿元", "营业收入1688.3800000000亿元",
            "营收10万美元", "预计营业收入1688.38亿元", "营业收入1.2美元", "营收一千亿元", "。", "营业收入1688.38亿元/股",
            "营收100亿元至200亿元", "归母净利润100亿元-150亿元", "归母净利润1亿元（预测）",
            "营收1688.38亿元人民币/年", "全年Q1营业收入1亿元", "营收Q1为1亿元",
            "营收1万元/人，同比增长1%", "营收10，同比增长1%", "同比增长5%", "营业收入1 2025年元",
            "营业收入1.5亿元以上", "营收2025年1亿元", "营业收入1亿，预计同比5%"})
    void refusesUnsupportedOrAmbiguousInputs(String input) {
        var checks = verify("600519", 2025, input).checks();
        assertThat(checks).isNotEmpty().allMatch(c -> c.status().equals("UNVERIFIED") && c.expected() == null);
    }

    @Test
    void missingComparisonDoesNotSilentlyUseAnnualOrCurrentData() {
        var checks = verify("000333", 2024, "第四季度经营现金流净额为2.48亿元，同比增加1.2%").checks();
        assertThat(checks).extracting(ClaimVerifier.Check::status).containsExactly("MATCH", "UNVERIFIED");
    }

    @Test
    void rejectsExcessiveClaimsWithoutPartialSuccess() {
        assertThatThrownBy(() -> verify("600519", 2025, "营业收入100元。".repeat(65)))
                .isInstanceOf(ResponseStatusException.class);
    }
}
