package com.zzy.finsight.component.review;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class PreviousConclusionExtractorTest {
    private final PreviousConclusionExtractor extractor = new PreviousConclusionExtractor();

    @Test
    void extractsSectionEightUntilNextHeading() {
        String report = """
                # 600519.SH A股投研报告

                ## 8. 结论与后续观察点

                - 结论：营收同比为正，数据缺口集中在估值证据。
                - 后续观察：复核公告与结构化行情。

                ### 多空研究 Agent
                **多头角色**：冗长内容不应进入摘要。

                ## 引用与数据快照
                - [E1] 附录内容不应进入摘要。
                """;

        String summary = extractor.extract(report);

        assertThat(summary).contains("结论：营收同比为正");
        assertThat(summary).doesNotContain("多头角色", "[E1]", "附录内容");
    }

    @Test
    void fallsBackToReportHeadWhenConclusionSectionMissing() {
        String report = "# 600519.SH A股投研报告\n\n- 股票代码：600519.SH\n- 公司名称：贵州茅台";

        String summary = extractor.extract(report);

        assertThat(summary).contains("600519.SH", "贵州茅台");
    }

    @Test
    void truncatesOverlongConclusionAndReturnsBlankForEmptyInput() {
        String longReport = "## 8. 结论与后续观察点\n\n" + "长".repeat(800);

        assertThat(extractor.extract(longReport)).hasSize(500);
        assertThat(extractor.extract("")).isEmpty();
        assertThat(extractor.extract(null)).isEmpty();
    }
}
