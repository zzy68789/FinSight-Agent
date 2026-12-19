package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.databind.ObjectMapper;
import org.apache.pdfbox.Loader;
import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.text.PDFTextStripper;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfSystemProperty;

import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.util.HashMap;
import java.util.HexFormat;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

/** 按需核对下载到本地的年报原件，无需在仓库中分发整份 PDF。 */
@EnabledIfSystemProperty(named = "finsight.filings.dir", matches = ".+")
class FilingOriginalsTest {
    @Test
    void checksFileHashesAndNumbersOnTheirAttributedPages() throws Exception {
        var catalog = new FilingCatalog(new ObjectMapper().findAndRegisterModules());
        for (var n : catalog.notices()) {
            var f = catalog.find(n.ticker(), n.year(), n.published()).orElseThrow();
            Path file = Path.of(System.getProperty("finsight.filings.dir"), n.ticker() + "-" + n.year() + ".pdf");
            byte[] bytes = Files.readAllBytes(file);
            assertThat(HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(bytes))).isEqualTo(f.sha256());
            try (var doc = Loader.loadPDF(bytes)) {
                var pages = new HashMap<Integer, String>();
                for (var r : f.rows().values()) {
                    assertThat(page(doc, pages, r.page())).as("%s 第 %d 页", f.title(), r.page())
                            .containsSubsequence(r.current(), r.prior());
                    if (!r.quarters().isEmpty()) {
                        assertThat(page(doc, pages, f.quarterPage())).as("%s 单季", f.title())
                                .containsSubsequence(r.quarters().toArray(String[]::new));
                    }
                }
            }
        }
    }

    private String page(PDDocument doc, Map<Integer, String> pages, int index) throws Exception {
        if (pages.containsKey(index)) return pages.get(index);
        var strip = new PDFTextStripper();
        strip.setStartPage(index);
        strip.setEndPage(index);
        String plain = strip.getText(doc).replace(",", "");
        pages.put(index, plain);
        return plain;
    }
}
