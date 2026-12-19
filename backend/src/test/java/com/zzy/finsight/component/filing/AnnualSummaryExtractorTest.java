package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfSystemProperty;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.web.server.ResponseStatusException;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class AnnualSummaryExtractorTest {
    private static final String COVER = "样例科技股份有限公司 2025 年年度报告\n公司代码：600001 公司简称：样例科技";
    private static final String TABLE = """
            主要会计数据
            单位：元 币种：人民币
            主要会计数据 2025年 2024年 本年比上年增减（%） 2023年
            营业收入 120,000.00 100,000.00 20.00 80,000.00
            归属于上市公司股东的净
            利润
            2,000.00 2,500.00 −20.00 1,000.00
            归属于上市公司股东的扣除非经常性损益的净利润 1,900.00 2,000.00 -5.00 1,200.00
            经营活动产生的现金流量净额 -4,000.00 4,000.00 -200.00 3,000.00
            """;

    @Test
    void wrapsChineseLabelsAndParsesSignsWithoutConfusingAdjustedProfit() {
        var input = AnnualSummaryExtractor.fromPages(List.of(COVER, TABLE), "demo");
        assertThat(input.rows().get("profit").current()).isEqualTo("2000.00");
        assertThat(input.rows().get("cash").current()).isEqualTo("-4000.00");
        assertThat(input.rows().get("cash").page()).isEqualTo(2);
        var values = FilingCalculator.summary(input);
        assertThat(ClaimVerifier.verify("样例科技2025年归母净利润2000元，同比下降20%。", input, values))
                .hasSize(2).allMatch(c -> c.status().equals("MATCH"));
        assertThat(ClaimVerifier.verify("毛利率80%", input, values).get(0).status()).isEqualTo("UNVERIFIED");
    }

    @Test
    void rejectsAmbiguousOrUntrustedLayouts() {
        for (String bad : List.of(
                TABLE.replace("2024年", "2022年"),
                TABLE.replace("币种：人民币", "币种：港币"),
                TABLE.replace("单位：元", "单位：万元"),
                TABLE.replace("2024年", "2024年 调整前 调整后"),
                TABLE.replace("营业收入", "营业总收入"),
                TABLE.replace("120,000.00", "121,000.00"),
                TABLE.replace("120,000.00", "12,00,00.00"),
                TABLE.replace("净额", "净额（千元）"),
                TABLE.replace("归属于上市公司股东的净", "归属于少数股东的净"),
                TABLE + "\n营业收入 120000 100000 20.00 80000\n",
                TABLE + "\n股票代码：000002"
        )) {
            assertThatThrownBy(() -> AnnualSummaryExtractor.fromPages(List.of(COVER, bad),"test"))
                    .as("错误表格 %s", bad).isInstanceOf(ResponseStatusException.class);
        }
        assertThatThrownBy(() -> AnnualSummaryExtractor.fromPages(List.of(COVER, TABLE, TABLE),"test"))
                .hasMessageContaining("多张候选表");
        assertThatThrownBy(() -> AnnualSummaryExtractor.fromPages(List.of(COVER.replace("报告","报告摘要"), TABLE),"test"))
                .hasMessageContaining("全文");
    }

    @Test
    void requiresTheExactRestatementHeaderAndChecksEveryGrowthRate() {
        String adjusted = """
                主要会计数据
                单位：千元 币种：人民币
                2025 年 2024 年 本期比上年同期增减（%） 2023 年
                调整后 调整前
                营业收入 120,000 100,000 101,234 20.00 80,000
                归属于母公司股东的净利润 2,000 2,500 2,600 −20.00 1,000
                经营活动产生的现金流量净额 -4,000 4,000 4,050 -200.00 3,000
                """;
        var extracted = AnnualSummaryExtractor.fromPages(List.of(COVER, adjusted), "test");
        var revenue = FilingCalculator.summary(extracted).stream()
                .filter(f -> f.id().equals("revenue")).findFirst().orElseThrow();
        assertThat(revenue.prior()).isEqualByComparingTo("100000000");
        assertThat(revenue.sources().get(0).originalPrior()).isEqualTo("101234");
        for (String bad : List.of(
                adjusted.replace("调整后 调整前", "调整前 调整后"),
                adjusted.replace("调整后 调整前", "重述后 重述前"),
                adjusted.replace("调整后 调整前", "调整后"),
                adjusted.replace("2023 年", "2022 年"),
                adjusted.replace("20.00", "20.01"),
                adjusted.replace("−20.00", "20.00"),
                adjusted.replace("4,000 4,050", "0 4,050"),
                adjusted.replace("4,050 -200.00", "4,050 -200.01"),
                adjusted.replace("101,234 ", ""),
                adjusted.replace("2,600", "2,600 2,610"),
                adjusted.replace("1,000\n", "1,000 2,000\n"),
                adjusted + "营业收入 120000 100000 101234 20.00 80000\n")) {
            assertThatThrownBy(() -> AnnualSummaryExtractor.fromPages(List.of(COVER, bad), "test"))
                    .as("错误的调整表 %s", bad).isInstanceOf(ResponseStatusException.class);
        }
    }

    @Test
    void rejectsEmptyOrInvalidPdf() {
        assertThatThrownBy(() -> AnnualSummaryExtractor.read(new byte[0])).isInstanceOf(ResponseStatusException.class);
        assertThatThrownBy(() -> AnnualSummaryExtractor.read("%PDF-broken".getBytes())).isInstanceOf(ResponseStatusException.class);
    }

    @EnabledIfSystemProperty(named = "finsight.filings.dir", matches = ".+")
    @ParameterizedTest
    @ValueSource(strings = {"600519-2024","600519-2025","000333-2024","000333-2025","600600-2025"})
    void detectsOfficialTablesWithoutUsingTheCatalogAsInput(String name) throws Exception {
        Path dir = Path.of(System.getProperty("finsight.filings.dir"));
        var uploaded = AnnualSummaryExtractor.read(Files.readAllBytes(dir.resolve(name + ".pdf")));
        assertThat(uploaded.ticker() + "-" + uploaded.year()).isEqualTo(name);
        if ("600600-2025".equals(name)) {
            assertThat(uploaded.company()).isEqualTo("青岛啤酒");
            assertThat(uploaded.sha256()).isEqualTo("0d7e078c96df8cccaa6a4d835532e39d6ffb7ce7ccc0c8e5be72e62b25bb1a72");
            assertThat(uploaded.unit()).isEqualTo("元");
            assertThat(uploaded.rows().get("profit").page()).isEqualTo(5);
            assertThat(uploaded.rows().get("profit").current()).isEqualTo("4588101137");
            assertThat(uploaded.rows().get("cash").prior()).isEqualTo("5154661132");
            return;
        }
        var catalog = new FilingCatalog(new ObjectMapper().findAndRegisterModules());
        var published = catalog.find(uploaded.ticker(), uploaded.year(), java.time.LocalDate.MAX).orElseThrow();
        assertThat(uploaded.sha256()).isEqualTo(published.sha256());
        assertThat(uploaded.company()).isEqualTo(published.company());
        assertThat(uploaded.unit()).isEqualTo(published.unit());
        uploaded.rows().forEach((key, row) -> {
            assertThat(row.page()).isEqualTo(published.rows().get(key).page());
            assertThat(row.current()).isEqualTo(published.rows().get(key).current());
            assertThat(row.prior()).isEqualTo(published.rows().get(key).prior());
        });
    }
}
