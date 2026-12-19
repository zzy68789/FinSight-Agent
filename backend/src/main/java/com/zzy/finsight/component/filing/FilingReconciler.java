package com.zzy.finsight.component.filing;

import com.zzy.finsight.domain.filing.Statement;
import com.zzy.finsight.dto.filing.DocumentVerification;
import com.zzy.finsight.dto.filing.PeriodComparison;
import com.zzy.finsight.dto.filing.PeriodComparison.Document;
import com.zzy.finsight.dto.filing.PeriodComparison.Item;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.List;

/** 复核同一会计年度在相邻两份原件中的数字。只有明确标注且能勾稽时才报告为调整。 */
public final class FilingReconciler {
    private FilingReconciler() {}

    /** 上传顺序不影响结论。跨公司、非连续年度、缺行都不能生成完整的三项比较。 */
    public static PeriodComparison compare(DocumentVerification a, DocumentVerification b, boolean example) {
        if (!a.ticker().equals(b.ticker())) throw invalid("两份年报的证券代码不同，请选择同一家公司的文件");
        if (Math.abs(a.year() - b.year()) != 1) throw invalid("请提供相邻两个年度的年报，不能同年或跨年");
        var current = a.year() > b.year() ? a : b;
        var previous = current == a ? b : a;
        if (example && (!"603288".equals(current.ticker()) || current.year() != 2025)) {
            throw invalid("两期示例来源不符");
        }
        var rows = List.of("revenue", "profit", "cash").stream()
                .map(id -> row(get(current, id), get(previous, id))).toList();
        return new PeriodComparison(document(current, example), document(previous, example), rows);
    }

    private static FilingCalculator.Fact get(DocumentVerification data, String key) {
        return data.facts().stream().filter(f -> f.quarter() == 0 && f.id().equals(key)
                        && f.sources().size() == 1 && f.exact() != null && f.prior() != null)
                .findFirst().orElseThrow(() -> invalid("缺少可追溯的三项年度原值"));
    }

    /** 公开示例链接固定在版本内，用户上传的 PDF 只能由浏览器本地打开。 */
    private static Document document(DocumentVerification d, boolean example) {
        int page = get(d, "revenue").sources().get(0).page();
        String url = "";
        if (example) {
            url = "https://static.cninfo.com.cn/finalpage/"
                    + (d.year() == 2025 ? "2026-03-27/1225038237.PDF" : "2025-04-03/1222994233.PDF")
                    + "#page=" + page;
        }
        return new Document(d.ticker(), d.company(), d.year(), page, d.unit(), d.sha256(), url);
    }

    /** 以未舍入的元为单位判等，原披露值和调整前列不一致时不能用调整解释差额。 */
    private static Item row(FilingCalculator.Fact current, FilingCalculator.Fact previous) {
        var source = current.sources().get(0);
        var before = source.originalPrior();
        var delta = current.prior().subtract(previous.exact());
        boolean explicit = before != null;
        boolean aligned = explicit && Statement.yuan(before, source.unit()).compareTo(previous.exact()) == 0;
        String state;
        if (explicit && !aligned) state = "REVIEW";
        else if (delta.signum() == 0) state = "SAME";
        else state = aligned ? "ADJUSTED" : "REVIEW";
        var reported = FilingCalculator.percent(current.exact().subtract(current.prior()), current.prior());
        var unadjusted = "REVIEW".equals(state) ? null
                : FilingCalculator.percent(current.exact().subtract(previous.exact()), previous.exact());
        var impact = reported == null || unadjusted == null ? null : reported.subtract(unadjusted);
        return new Item(current.id(), current.name(), state, previous.sources().get(0).raw(), before,
                source.priorRaw(), source.raw(), delta.toPlainString(), display(reported), display(unadjusted), display(impact));
    }

    private static String display(BigDecimal rate) {
        return rate == null ? null : rate.setScale(4, RoundingMode.HALF_UP).toPlainString();
    }

    private static ResponseStatusException invalid(String message) {
        return new ResponseStatusException(HttpStatus.UNPROCESSABLE_ENTITY, message);
    }
}
