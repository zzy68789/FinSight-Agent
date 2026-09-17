package com.zzy.finsight.component.marketdata;

import org.junit.jupiter.api.Test;

import java.time.LocalDate;

import static org.assertj.core.api.Assertions.assertThat;

class EvidencePublishDateParserTest {
    private final EvidencePublishDateParser parser = new EvidencePublishDateParser();

    @Test
    void parsesChineseDashedAndCompactDatesFromTitle() {
        assertThat(parser.parse("贵州茅台2024年3月15日发布年度报告", null))
                .isEqualTo(LocalDate.of(2024, 3, 15));
        assertThat(parser.parse("公司公告 2024-03-15", null))
                .isEqualTo(LocalDate.of(2024, 3, 15));
        assertThat(parser.parse("公司公告 2024/3/5", null))
                .isEqualTo(LocalDate.of(2024, 3, 5));
        assertThat(parser.parse("公告编号20240315正文", null))
                .isEqualTo(LocalDate.of(2024, 3, 15));
    }

    @Test
    void fallsBackToContentHeadWhenTitleHasNoDate() {
        String content = "本报上海讯 " + " filler".repeat(100) + " 2024年7月1日 公司披露经营数据";
        assertThat(parser.parse("公司披露经营数据", content)).isNull();
        assertThat(parser.parse("公司披露经营数据", "2024年7月1日 公司披露经营数据"))
                .isEqualTo(LocalDate.of(2024, 7, 1));
    }

    @Test
    void returnsNullForUndatedOrInvalidDates() {
        assertThat(parser.parse("公司发布经营公告", "正文不含任何日期信息")).isNull();
        assertThat(parser.parse("2024-13-40", null)).isNull();
        assertThat(parser.parse(null, null)).isNull();
    }

    @Test
    void parsesReportPeriodFormatsOnly() {
        assertThat(parser.parsePeriod("20241231")).isEqualTo(LocalDate.of(2024, 12, 31));
        assertThat(parser.parsePeriod("2026-09-17")).isEqualTo(LocalDate.of(2026, 9, 17));
        assertThat(parser.parsePeriod("latest")).isNull();
        assertThat(parser.parsePeriod(null)).isNull();
    }
}
