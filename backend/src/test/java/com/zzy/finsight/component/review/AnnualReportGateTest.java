package com.zzy.finsight.component.review;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.agent.tool.AnnualFilingTool;
import com.zzy.finsight.agent.tool.NoToolArguments;
import com.zzy.finsight.agent.tool.ToolContext;
import com.zzy.finsight.agent.tool.ToolPayload;
import com.zzy.finsight.agent.tool.ToolResearchRequest;
import com.zzy.finsight.component.analysis.FinancialMetricEngine;
import com.zzy.finsight.component.filing.FilingCatalog;
import com.zzy.finsight.domain.stock.FinancialMetricResult;
import com.zzy.finsight.domain.stock.FinancialSnapshot;
import com.zzy.finsight.domain.stock.StockSubject;
import org.junit.jupiter.api.BeforeAll;

import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

import java.io.IOException;
import java.time.LocalDate;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

/** 将真实合并报表的另一项有效值填到错误位置，避免误将整篇报告的数字集合当作单项证据。 */
class AnnualReportGateTest {
    private static AnnualFilingTool tool;
    private final CitationReviewer reviewer = new CitationReviewer();
    private final FinancialMetricEngine engine = new FinancialMetricEngine();

    @BeforeAll
    static void init() throws IOException {
        tool = new AnnualFilingTool(new FilingCatalog(new ObjectMapper().findAndRegisterModules()));
    }

    private static FinancialSnapshot snapshot(String ticker, int year) {
        var cutoff = LocalDate.of(year + 1, 5, 1);
        var request = new ToolResearchRequest(ticker, "复核年报", cutoff, "2Y", "standard", "filing", year);
        boolean sh = ticker.equals("600519");
        var subject = new StockSubject(ticker, sh ? "SH" : "SZ", ticker + (sh ? ".SH" : ".SZ"),
                sh ? "贵州茅台" : "美的集团", "");
        var ctx = new ToolContext(1L, 2L, request, subject, null, List.of(), null, null);
        var result = (ToolPayload.Evidence) tool.execute(ctx, NoToolArguments.INSTANCE).payload();
        return new FinancialSnapshot(subject, year + "1231", "filing", result.evidence(), List.of(), cutoff.atStartOfDay());
    }

    private String write(FinancialSnapshot snapshot, List<FinancialMetricResult> metrics) {
        return new InvestmentReportWriter(null).write(snapshot, metrics, null, null);
    }

    @ParameterizedTest
    @CsvSource({"600519,2024", "600519,2025", "000333,2024", "000333,2025"})
    void validAnnualReportPasses(String ticker, int year) {
        var snapshot = snapshot(ticker, year);
        var metrics = engine.compute(snapshot);
        var result = reviewer.review(write(snapshot, metrics), snapshot, metrics);
        assertThat(result.status()).as(result.reason()).isEqualTo("PASS");
    }

    @ParameterizedTest
    @CsvSource({"600519,2024", "600519,2025", "000333,2024", "000333,2025"})
    void profitBridgeBindsTwoPathsToTheSameSnapshot(String ticker, int year) {
        var snapshot = snapshot(ticker, year);
        var metrics = engine.computeWithProfitBridge(snapshot);
        assertThat(metrics).hasSize(13);
        String report = write(snapshot, metrics);
        var reviewed = reviewer.review(report, snapshot, metrics);
        assertThat(reviewed.status()).as(reviewed.reason()).isEqualTo("PASS");
        assertThat(AnnualReportAudit.replay(report, snapshot).issues()).isEmpty();
        assertThat(reviewer.review(report, snapshot, engine.compute(snapshot)).status()).isEqualTo("FAIL");
        String wrong = report.replace("| 先换收入 |", "| 先换利润率 |");
        assertThat(reviewer.review(wrong, snapshot, metrics).status()).isEqualTo("FAIL");
    }

    @ParameterizedTest(name = "{0}")
    @ValueSource(strings = {"错列", "错指标", "小幅改数", "上下期错引", "少引同期", "改年份", "调换分子分母", "无单位倍数",
            "同一行引错", "方向相反", "附加错误结论", "附录引用移位"})
    void rejectsMisboundFacts(String mutation) {
        var snapshot = snapshot("000333", 2025);
        var metrics = engine.compute(snapshot);
        String report = write(snapshot, metrics);
        String modified = switch (mutation) {
            case "错列" -> report.replace("4564.52 亿元 | 4071.50 亿元", "4071.50 亿元 | 4564.52 亿元");
            case "错指标" -> report.replace("| 归母净利润 | 439.45", "| 归母净利润 | 533.46");
            case "小幅改数" -> report.replace("营业收入为 4564.52", "营业收入为 4564.53");
            case "上下期错引" -> report.replace("12.11% | [E1][E2]", "12.11% | [E1][E3]");
            case "少引同期" -> report.replace("14.03%[E3][E4]", "14.03%[E3]");
            case "改年份" -> report.replace("2025 年全年", "2024 年全年");
            case "调换分子分母" -> report.replace("总负债 / 总资产", "总资产 / 总负债");
            case "无单位倍数" -> report.replace("净利润 为 1.21", "净利润 为 1.22");
            case "同一行引错" -> report.replace("14.03%[E3][E4]", "14.03%[E5][E6]")
                    .replace("-11.84%。[E5][E6]", "-11.84%。[E3][E4]");
            case "方向相反" -> report.replace("归母净利润增加，经营现金流净额却减少", "归母净利润减少，经营现金流净额却增加");
            case "附加错误结论" -> report.replace("## 引用与数据快照", "归母净利润为 4564.52 亿元。[E1]\n## 引用与数据快照");
            case "附录引用移位" -> report.replace("[E1] 2025 年营业收入", "[E3] 2025 年营业收入");
            default -> throw new AssertionError(mutation);
        };
        assertThat(modified).isNotEqualTo(report);
        assertThat(reviewer.review(modified, snapshot, metrics).status()).isEqualTo("FAIL");
    }
}
