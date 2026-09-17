package com.zzy.finsight.component.marketdata;

import com.zzy.finsight.domain.stock.EvidenceSourceClasses;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import org.springframework.stereotype.Component;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.net.URI;
import java.time.LocalDate;
import java.util.List;
import java.util.Locale;

/**
 * 依据来源分类、发布时间和时效信号为金融证据计算确定性可信度，不允许模型自评。
 */
@Component
public class EvidenceCredibilityScorer {
    public static final String POLICY_VERSION = "evidence-credibility-v1";
    /** 发布时间缺失的质量标记。 */
    public static final String FLAG_UNDATED = "UNDATED";
    /** 已解析到发布时间的质量标记。 */
    public static final String FLAG_DATED = "DATED";
    /** 发布时间相对研究截止日期明显过旧的质量标记。 */
    public static final String FLAG_STALE = "STALE";
    /** 发布时间晚于研究截止日期的质量标记。 */
    public static final String FLAG_AFTER_AS_OF = "AFTER_AS_OF";

    private static final BigDecimal UNDATED_PENALTY = new BigDecimal("0.10");
    private static final BigDecimal STALE_PENALTY = new BigDecimal("0.15");
    private static final long STALE_MONTHS = 18L;

    private static final List<String> COMMUNITY_DOMAINS = List.of(
            "xueqiu.com", "guba.eastmoney.com", "zhihu.com", "weibo.com", "tieba.baidu.com"
    );
    private static final List<String> JOURNALISM_DOMAINS = List.of(
            "cls.cn", "stcn.com", "cs.com.cn", "cnstock.com", "yicai.com", "eastmoney.com",
            "10jqka.com.cn", "sina.com.cn", "qq.com", "163.com", "sohu.com", "hexun.com",
            "jrj.com.cn", "nbd.com.cn", "21jingji.com", "eeo.com.cn", "caixin.com",
            "thepaper.cn", "jiemian.com", "gelonghui.com", "zhitongcaijing.com", "wind.com.cn"
    );

    private final FinancialEvidenceSourcePriorityPolicy priorityPolicy;

    public EvidenceCredibilityScorer(FinancialEvidenceSourcePriorityPolicy priorityPolicy) {
        this.priorityPolicy = priorityPolicy;
    }

    /** 推导证据来源分类，证据上显式标注的分类优先。 */
    public String classify(FinancialEvidenceItem item) {
        if (item == null) {
            return EvidenceSourceClasses.UNKNOWN;
        }
        if (!item.sourceClass().isBlank()) {
            return item.sourceClass();
        }
        if (priorityPolicy.isOfficialDisclosure(item)) {
            return EvidenceSourceClasses.OFFICIAL;
        }
        return switch (safe(item.sourceType())) {
            case "AUTHORIZED_MARKET" -> EvidenceSourceClasses.AUTHORIZED;
            case "FINANCIAL_REPORT" -> EvidenceSourceClasses.STRUCTURED_REPORT;
            case "UPLOADED_REPORT" -> EvidenceSourceClasses.UPLOADED_REPORT;
            case "PUBLIC_MARKET", "PUBLIC_RESEARCH" -> classifyPublicHost(item.url());
            default -> EvidenceSourceClasses.UNKNOWN;
        };
    }

    /** 计算证据可信度与质量标记；研究截止日期为空时跳过时效相关调整。 */
    public Credibility score(FinancialEvidenceItem item, LocalDate asOfDate) {
        String sourceClass = classify(item);
        BigDecimal score = baseScore(sourceClass);
        List<String> flags = new java.util.ArrayList<>();
        if (isPublicWeb(item)) {
            LocalDate publishedAt = item == null ? null : item.publishedAt();
            if (publishedAt == null) {
                score = score.subtract(UNDATED_PENALTY);
                flags.add(FLAG_UNDATED);
            } else if (asOfDate != null && publishedAt.isAfter(asOfDate)) {
                flags.add(FLAG_AFTER_AS_OF);
            } else {
                flags.add(FLAG_DATED);
                if (asOfDate != null && publishedAt.isBefore(asOfDate.minusMonths(STALE_MONTHS))) {
                    score = score.subtract(STALE_PENALTY);
                    flags.add(FLAG_STALE);
                }
            }
        }
        BigDecimal clamped = score.max(BigDecimal.ZERO).min(BigDecimal.ONE)
                .setScale(2, RoundingMode.HALF_UP);
        return new Credibility(clamped, List.copyOf(flags), sourceClass);
    }

    private BigDecimal baseScore(String sourceClass) {
        return switch (sourceClass) {
            case EvidenceSourceClasses.OFFICIAL -> new BigDecimal("1.00");
            case EvidenceSourceClasses.AUTHORIZED -> new BigDecimal("0.95");
            case EvidenceSourceClasses.STRUCTURED_REPORT -> new BigDecimal("0.90");
            case EvidenceSourceClasses.UPLOADED_REPORT -> new BigDecimal("0.85");
            case EvidenceSourceClasses.JOURNALISM -> new BigDecimal("0.70");
            case EvidenceSourceClasses.CORPORATE -> new BigDecimal("0.55");
            case EvidenceSourceClasses.COMMUNITY -> new BigDecimal("0.40");
            default -> new BigDecimal("0.30");
        };
    }

    private boolean isPublicWeb(FinancialEvidenceItem item) {
        String type = safe(item == null ? null : item.sourceType());
        return "PUBLIC_MARKET".equals(type) || "PUBLIC_RESEARCH".equals(type);
    }

    private String classifyPublicHost(String url) {
        String host = host(url);
        if (host.isBlank()) {
            return EvidenceSourceClasses.UNKNOWN;
        }
        if (matches(host, COMMUNITY_DOMAINS)) {
            return EvidenceSourceClasses.COMMUNITY;
        }
        if (matches(host, JOURNALISM_DOMAINS)) {
            return EvidenceSourceClasses.JOURNALISM;
        }
        return EvidenceSourceClasses.UNKNOWN;
    }

    private boolean matches(String host, List<String> domains) {
        return domains.stream().anyMatch(domain -> host.equals(domain) || host.endsWith("." + domain));
    }

    private String host(String url) {
        if (url == null || url.isBlank()) {
            return "";
        }
        try {
            String host = URI.create(url.trim()).getHost();
            return host == null ? "" : host.toLowerCase(Locale.ROOT);
        } catch (IllegalArgumentException ignored) {
            return "";
        }
    }

    private String safe(String value) {
        return value == null ? "" : value.trim().toUpperCase(Locale.ROOT);
    }

    /**
     * 表示一次确定性可信度评估结果。
     * @param score 0 到 1 之间的可信度分数。
     * @param flags 质量标记，如 UNDATED、STALE、AFTER_AS_OF。
     * @param sourceClass 最终采用的来源分类。
     */
    public record Credibility(BigDecimal score, List<String> flags, String sourceClass) {
    }
}
