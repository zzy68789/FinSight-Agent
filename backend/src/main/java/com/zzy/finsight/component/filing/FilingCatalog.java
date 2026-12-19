package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.domain.filing.AnnualFiling;
import com.zzy.finsight.domain.filing.UploadedStatement;
import com.zzy.finsight.dto.filing.DocumentVerification;
import com.zzy.finsight.dto.filing.PeriodComparison;
import org.springframework.core.io.ClassPathResource;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.Comparator;
import java.util.HashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;

/** 只读公告目录。文件由人工选表、复核后随版本发布，客户端不能指定数据源。 */
@Component
public class FilingCatalog {
    private final List<AnnualFiling> filings;
    private final PeriodComparison example;

    public FilingCatalog(ObjectMapper mapper) throws IOException {
        try (var in = new ClassPathResource("filings/annual.json").getInputStream()) {
            filings = List.copyOf(mapper.readValue(in, new TypeReference<List<AnnualFiling>>() {}));
        }
        validate(filings);
        try (var in = new ClassPathResource("filings/reconciliation.json").getInputStream()) {
            var pair = mapper.readValue(in, UploadedStatement[].class);
            if (pair.length != 2) throw new IllegalStateException("跨期示例应有两份年报");
            this.example = FilingReconciler.compare(DocumentVerification.from(pair[0], ""),
                    DocumentVerification.from(pair[1], ""), true);
        }
    }

    /** 独立的跨期教学样例，不能进入按截止日检索的报告证据。 */
    public PeriodComparison comparisonExample() {
        return example;
    }

    /** 只有目录元数据可在披露日之前返回，财务原值需走时点筛选。 */
    public List<Notice> notices() {
        return filings.stream()
                .map(f -> new Notice(f.ticker(), f.company(), f.year(), f.published()))
                .toList();
    }

    /**
     * 一条公告索引。
     * @param ticker 证券代码
     * @param company 公司简称
     * @param year 会计年度
     * @param published 披露日
     */
    public record Notice(String ticker, String company, int year, LocalDate published) {}

    /** 按年度精确定位，不能用相邻年份填补缺口。 */
    public Optional<AnnualFiling> find(String ticker, int year, LocalDate cutoff) {
        return filings.stream()
                .filter(f -> f.ticker().equals(ticker) && f.year() == year && !f.published().isAfter(cutoff))
                .findFirst();
    }

    /** 研究任务未指定年度时，选截止日已披露的最近一期。 */
    public Optional<AnnualFiling> latest(String ticker, LocalDate cutoff) {
        return filings.stream()
                .filter(f -> f.ticker().equals(ticker) && !f.published().isAfter(cutoff))
                .max(Comparator.comparingInt(AnnualFiling::year));
    }

    /** 摘录录入错误会同时传播到核验与报告，故在启动时检查完整性、单位和单季加总。 */
    static void validate(List<AnnualFiling> filings) {
        var keys = new HashSet<String>();
        for (var f : filings) {
            if (!keys.add(f.ticker() + "-" + f.year()) || !f.ticker().matches("[0-9]{6}")
                    || f.published().getYear() <= f.year() || f.quarterPage() <= 0
                    || !f.url().matches("https://static\\.cninfo\\.com\\.cn/finalpage/"
                            + f.published() + "/[0-9]+\\.PDF")
                    || !f.sha256().matches("[a-f0-9]{64}")
                    || !f.rows().keySet().equals(Set.of("revenue", "profit", "cash", "assets",
                            "liabilities", "cost", "equity", "totalRevenue"))) {
                throw new IllegalStateException("年报目录不完整或重复 " + f.title());
            }
            f.rows().forEach((id, row) -> {
                boolean flow = Set.of("revenue", "profit", "cash").contains(id);
                if (row.page() <= 0 || row.quarters().size() != (flow ? 4 : 0)) {
                    throw new IllegalStateException("年报原值缺页或缺季度 " + f.title() + id);
                }
                BigDecimal total = f.yuan(row.current());
                f.yuan(row.prior());
                if (flow && row.quarters().stream().map(f::yuan).reduce(BigDecimal.ZERO, BigDecimal::add)
                        .compareTo(total) != 0) {
                    throw new IllegalStateException("单季合计与全年不符 " + f.title() + id);
                }
            });
        }
    }
}
