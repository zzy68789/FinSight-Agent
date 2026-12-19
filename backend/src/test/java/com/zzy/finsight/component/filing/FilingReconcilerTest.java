package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.domain.filing.AnnualFiling;
import com.zzy.finsight.domain.filing.UploadedStatement;
import com.zzy.finsight.dto.filing.DocumentVerification;
import com.zzy.finsight.service.impl.FilingServiceImpl;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfSystemProperty;
import org.springframework.core.io.ClassPathResource;
import org.springframework.mock.web.MockMultipartFile;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.*;

/** 校验调整前金额与跨年原披露数之间的勾稽关系。 */
class FilingReconcilerTest {
    private final ObjectMapper mapper = new ObjectMapper().findAndRegisterModules();
    private final FilingCatalog catalog = new FilingCatalog(mapper);
    private final FilingServiceImpl service = new FilingServiceImpl(catalog, new FilingQuestionEngine(
            new LocalQuestionRouter(mapper, false, ".")));

    FilingReconcilerTest() throws IOException {}

    @Test
    void onlyAlignedRestatementIsLabeledAsAnAdjustment() {
        var last = file("600001", 2024, "元", "1000000", "900000", null);
        var next = file("600001", 2025, "千元", "1200", "1100", "1000");
        var result = FilingReconciler.compare(next, last, false);
        assertThat(result.previous().url()).isEmpty();
        assertThat(result.rows()).hasSize(3).allSatisfy(r -> {
            assertThat(r.state()).isEqualTo("ADJUSTED");
            assertThat(r.deltaYuan()).isEqualTo("100000");
            assertThat(r.reportedRate()).isEqualTo("9.0909");
            assertThat(r.unadjustedRate()).isEqualTo("20.0000");
            assertThat(r.impact()).isEqualTo("-10.9091");
        });
        assertThat(FilingReconciler.compare(last, next, false)).isEqualTo(result);
        for (var noProof : List.of(file("600001", 2025, "千元", "1200", "1100", null),
                file("600001", 2025, "千元", "1200", "1100", "1010"),
                file("600001", 2025, "千元", "1200", "1000", "990"))) {
            assertThat(FilingReconciler.compare(last, noProof, false).rows()).allSatisfy(row -> {
                assertThat(row.state()).isEqualTo("REVIEW");
                assertThat(row.impact()).isNull();
                assertThat(row.unadjustedRate()).isNull();
            });
        }
        var same = file("600001", 2025, "百万元", "1.2", "1", null);
        assertThat(FilingReconciler.compare(last, same, false).rows()).allMatch(r -> r.state().equals("SAME"));
    }

    @Test
    void nonPositiveBaseNeverCreatesAnInferredGrowthRate() {
        var last = file("600001", 2024, "元", "-12", "0", null);
        var current = file("600001", 2025, "元", "15", "-12", null);
        assertThat(FilingReconciler.compare(last, current, false).rows()).allSatisfy(row -> {
            assertThat(row.impact()).isNull();
            assertThat(row.reportedRate()).isNull();
        });
    }

    @Test
    void tickerAndFiscalYearMustBeCompatible() {
        var previous = file("600001", 2024, "元", "1", "1", null);
        assertThatThrownBy(() -> FilingReconciler.compare(previous,
                file("600002", 2025, "元", "2", "1", null), false)).hasMessageContaining("证券代码不同");
        assertThatThrownBy(() -> FilingReconciler.compare(previous, previous, false)).hasMessageContaining("相邻");
        assertThatThrownBy(() -> FilingReconciler.compare(previous,
                file("600001", 2026, "元", "2", "1", null), false)).hasMessageContaining("相邻");
    }

    @Test
    void originalColumnsAndFormulaAreVisibleInPublicExample() {
        var pair = service.comparisonExample();
        assertThat(pair.previous().url()).endsWith("1222994233.PDF#page=7");
        assertThat(pair.current().url()).endsWith("1225038237.PDF#page=8");
        assertThat(pair.rows()).extracting("state").containsOnly("ADJUSTED");
        assertThat(pair.rows()).extracting("deltaYuan").containsExactly("3531377.31", "-499474.31", "-3509317.96");
        assertThat(pair.rows()).extracting("impact").containsExactly("-0.0141", "0.0087", "0.0581");
    }

    private static DocumentVerification file(String ticker, int year, String unit, String current, String prior, String before) {
        var row = new AnnualFiling.Row(6, current, prior, List.of());
        var statement = new UploadedStatement(ticker, "样例公司", year, unit, "test",
                Map.of("revenue", row, "profit", row, "cash", row),
                before == null ? Map.of() : Map.of("revenue", before, "profit", before, "cash", before),
                "归属于上市公司股东的净利润");
        return DocumentVerification.from(statement, "");
    }

    @Test
    @EnabledIfSystemProperty(named = "finsight.filings.extra", matches = ".+")
    void verifyIndependentFilesAndCompareFrozenExampleAgainstBothOriginals() throws Exception {
        var folder = Path.of(System.getProperty("finsight.filings.extra"));
        var files = new LinkedHashMap<String, MockMultipartFile>();
        var entries = mapper.readTree(new ClassPathResource("filings/extra.json").getInputStream());
        assertThat(entries.size()).isEqualTo(11);
        int count = 0;
        for (var entry : entries) {
            var name = entry.get("ticker").textValue() + "-" + entry.get("year").intValue() + ".pdf";
            var pdf = Files.readAllBytes(folder.resolve(name));
            var file = new MockMultipartFile("files", name, "application/pdf", pdf);
            String digest = java.util.HexFormat.of().formatHex(java.security.MessageDigest.getInstance("SHA-256").digest(pdf));
            assertThat(digest).as(name).isEqualTo(entry.get("sha256").textValue());
            if (entry.path("blocked").asBoolean()) {
                assertThatThrownBy(() -> service.document(file, "")).as(name).hasMessageContaining("无法唯一确认");
                continue;
            }
            var parsed = service.document(file, "");
            assertThat(parsed.company()).isEqualTo(entry.get("company").textValue());
            assertThat(parsed.ticker()).isEqualTo(entry.get("ticker").textValue());
            assertThat(parsed.year()).isEqualTo(entry.get("year").intValue());
            assertThat(parsed.unit()).isEqualTo(entry.get("unit").textValue());
            assertThat(parsed.sha256()).isEqualTo(digest);
            assertThat(parsed.facts()).hasSize(3);
            for (int i = 0; i < 3; i++) {
                var source = parsed.facts().get(i).sources().get(0);
                var values = entry.get("values").get(i);
                assertThat(source.page()).isEqualTo(entry.get("page").intValue());
                assertThat(source.raw()).isEqualTo(values.get(0).textValue());
                assertThat(source.priorRaw()).isEqualTo(values.get(1).textValue());
                assertThat(source.originalPrior()).isEqualTo(values.size() == 3 ? values.get(2).textValue() : null);
                count += values.size();
            }
            files.put(name, file);
        }
        assertThat(count).isEqualTo(66);
        var newer = files.get("603288-2025.pdf");
        var older = files.get("603288-2024.pdf");
        var pair = service.compareDocuments(older, newer);
        assertThat(pair.rows()).isEqualTo(service.comparisonExample().rows());
        assertThat(pair.current().url()).isEmpty();
        assertThat(pair.current().sha256()).isEqualTo(service.comparisonExample().current().sha256());
        assertThat(service.compareDocuments(newer, older)).isEqualTo(pair);
        assertThat(service.document(files.get("600941-2025.pdf"), "营业收入为1050187百万元。")
                .checks().get(0).status()).isEqualTo("MATCH");
        assertThat(service.askDocument(newer, "营业收入同比").sources().get(0).originalPrior()).isEqualTo("26900977516.70");
        assertThat(service.askDocument(newer, "调整前营业收入").state()).isEqualTo("OUT_OF_SCOPE");
    }
}
