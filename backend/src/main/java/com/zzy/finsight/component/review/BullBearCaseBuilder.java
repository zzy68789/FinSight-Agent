package com.zzy.finsight.component.review;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.domain.stock.BullBearResearchResult;
import com.zzy.finsight.domain.stock.DebateRebuttal;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import com.zzy.finsight.domain.stock.FinancialMetricResult;
import com.zzy.finsight.domain.stock.FinancialRiskAssessment;
import com.zzy.finsight.domain.stock.FinancialRiskDimension;
import com.zzy.finsight.domain.stock.FinancialSnapshot;
import com.zzy.finsight.domain.stock.ResearchClaim;
import com.zzy.finsight.llm.LlmClient;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Component;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

/**
 * 基于同一确定性指标集构建正反条件化论据，并强制绑定原始证据编号。
 */
@Component
public class BullBearCaseBuilder {
    public static final String POLICY_VERSION = "bull-bear-research-v2-llm-debate";
    private static final int MAX_CLAIMS_PER_SIDE = 3;
    private static final int MAX_REBUTTAL_STATEMENT_LENGTH = 200;
    private static final List<String> FORBIDDEN_TRADING_TERMS = List.of(
            "买入", "卖出", "加仓", "减仓", "仓位", "满仓", "清仓", "目标价", "保证收益", "止损", "止盈"
    );

    private final LlmClient llmClient;
    private final ObjectMapper objectMapper = new ObjectMapper();

    @Autowired
    public BullBearCaseBuilder(LlmClient llmClient) {
        this.llmClient = llmClient;
    }

    /** 便于单元测试在不配置模型时验证确定性单轮降级路径。 */
    public BullBearCaseBuilder() {
        this((prompt, modelType) -> {
            throw new IllegalStateException("LLM 未配置");
        });
    }

    /** 基于已计算指标和风险维度生成多空对照，不让模型重新计算金融数字。 */
    public BullBearResearchResult analyze(
            FinancialSnapshot snapshot,
            List<FinancialMetricResult> metrics,
            FinancialRiskAssessment riskAssessment
    ) {
        if (snapshot == null || metrics == null) {
            return BullBearResearchResult.empty();
        }
        List<ResearchClaim> bullCases = new ArrayList<>();
        List<ResearchClaim> bearCases = new ArrayList<>();
        for (FinancialMetricResult metric : metrics) {
            if (!"OK".equals(metric.status()) || metric.value() == null) {
                addMissingClaim(bearCases, metric);
                continue;
            }
            Signal signal = classify(metric);
            if (signal == Signal.BULL && bullCases.size() < MAX_CLAIMS_PER_SIDE) {
                bullCases.add(metricClaim("BULL", "正向指标", metric, snapshot,
                        "当前快照中“%s”为 %s，构成可继续验证的正向条件。"));
            } else if (signal == Signal.BEAR && bearCases.size() < MAX_CLAIMS_PER_SIDE) {
                bearCases.add(metricClaim("BEAR", "压力指标", metric, snapshot,
                        "当前快照中“%s”为 %s，构成需要优先复核的风险条件。"));
            }
        }
        appendRiskClaims(bearCases, riskAssessment, snapshot);
        ensureSideHasClaim(bullCases, "BULL", snapshot,
                "正向证据待补齐", "现有确定性指标尚不足以形成稳定的正向论据。", "LOW");
        ensureSideHasClaim(bearCases, "BEAR", snapshot,
                "反向证据待补齐", "现有确定性指标尚不足以形成稳定的反向论据，仍需关注数据缺口。", "LOW");
        String synthesis = "多空角色只对同一证据快照做条件化解释；应结合证据缺口和风险评分复核，不构成投资建议。";
        DebateRound debate = runDebateRound(snapshot, bullCases, bearCases);
        return new BullBearResearchResult(
                bullCases, bearCases, synthesis, "COMPLETED", debate.rebuttals(), debate.status()
        );
    }

    /** 让双方对既有论据做一轮结构化批判；任何失败都降级为仅保留确定性单轮结果。 */
    private DebateRound runDebateRound(
            FinancialSnapshot snapshot,
            List<ResearchClaim> bullCases,
            List<ResearchClaim> bearCases
    ) {
        if (bullCases.isEmpty() || bearCases.isEmpty() || snapshot.evidenceItems().isEmpty()) {
            return new DebateRound(List.of(), "NOT_RUN");
        }
        String raw;
        try {
            raw = llmClient.generate(buildDebatePrompt(bullCases, bearCases), LlmClient.ModelType.FAST);
        } catch (RuntimeException exception) {
            return new DebateRound(List.of(), "DEGRADED_LLM_UNAVAILABLE");
        }
        try {
            List<DebateRebuttal> rebuttals = parseRebuttals(raw, bullCases, bearCases, snapshot);
            return rebuttals.isEmpty()
                    ? new DebateRound(List.of(), "DEGRADED_INVALID_OUTPUT")
                    : new DebateRound(rebuttals, "COMPLETED");
        } catch (RuntimeException | com.fasterxml.jackson.core.JsonProcessingException exception) {
            return new DebateRound(List.of(), "DEGRADED_INVALID_OUTPUT");
        }
    }

    private String buildDebatePrompt(List<ResearchClaim> bullCases, List<ResearchClaim> bearCases) {
        return """
                你是受约束的多空辩论 Agent。对下面已经确定的正反论据做一轮结构化批判，只指出对方论据的证据或逻辑缺口。
                强制规则：
                1. 不得引入新数字、新事实或新证据；不得输出买卖、仓位、目标价或收益保证措辞。
                2. 只返回严格 JSON，不要 Markdown：
                {"rebuttals":[{"challenger":"BEAR","targetIndex":0,"statement":"...","evidenceRefs":["E1"]},{"challenger":"BULL","targetIndex":0,"statement":"...","evidenceRefs":["E2"]}]}
                3. challenger=BEAR 时 targetIndex 指向多头论据序号（从 0 开始）；challenger=BULL 时指向空头论据序号；每个方向至多 1 条。
                4. statement 不超过 120 字，必须说明被反驳论据的证据缺口、时效性或单边性；evidenceRefs 只能引用论据中出现的编号。

                多头论据：
                %s

                空头论据：
                %s
                """.formatted(claimsText(bullCases), claimsText(bearCases));
    }

    private String claimsText(List<ResearchClaim> claims) {
        StringBuilder text = new StringBuilder();
        for (int index = 0; index < claims.size(); index++) {
            ResearchClaim claim = claims.get(index);
            text.append(index).append(". 【").append(claim.title()).append("】")
                    .append(claim.statement())
                    .append(" 证据：").append(String.join(",", claim.evidenceRefs()))
                    .append("\n");
        }
        return text.toString();
    }

    /** 校验并收敛模型辩论输出，目标标题与证据编号范围由 Java 侧确定。 */
    private List<DebateRebuttal> parseRebuttals(
            String raw,
            List<ResearchClaim> bullCases,
            List<ResearchClaim> bearCases,
            FinancialSnapshot snapshot
    ) throws com.fasterxml.jackson.core.JsonProcessingException {
        JsonNode root = objectMapper.readTree(cleanJson(raw));
        JsonNode rebuttalsNode = root.path("rebuttals");
        if (!rebuttalsNode.isArray()) {
            return List.of();
        }
        int maxEvidenceIndex = snapshot.evidenceItems().size();
        List<DebateRebuttal> rebuttals = new ArrayList<>();
        Set<String> seenChallengers = new LinkedHashSet<>();
        for (JsonNode node : rebuttalsNode) {
            if (rebuttals.size() >= 2) {
                break;
            }
            String challenger = node.path("challenger").asText("").trim().toUpperCase(Locale.ROOT);
            if (!"BULL".equals(challenger) && !"BEAR".equals(challenger) || !seenChallengers.add(challenger)) {
                continue;
            }
            List<ResearchClaim> targets = "BEAR".equals(challenger) ? bullCases : bearCases;
            int targetIndex = node.path("targetIndex").isInt() ? node.path("targetIndex").asInt() : -1;
            if (targetIndex < 0 || targetIndex >= targets.size()) {
                continue;
            }
            String statement = node.path("statement").asText("").replaceAll("\\s+", " ").trim();
            if (statement.isBlank()
                    || statement.length() > MAX_REBUTTAL_STATEMENT_LENGTH
                    || containsForbiddenTerms(statement)) {
                continue;
            }
            List<String> refs = validRefs(node.path("evidenceRefs"), maxEvidenceIndex);
            rebuttals.add(new DebateRebuttal(
                    challenger, targets.get(targetIndex).title(), statement, refs
            ));
        }
        return List.copyOf(rebuttals);
    }

    private List<String> validRefs(JsonNode refsNode, int maxEvidenceIndex) {
        if (!refsNode.isArray()) {
            return List.of();
        }
        List<String> refs = new ArrayList<>();
        for (JsonNode refNode : refsNode) {
            String ref = refNode.asText("").trim().toUpperCase(Locale.ROOT);
            if (!ref.matches("E\\d+")) {
                continue;
            }
            int index = Integer.parseInt(ref.substring(1));
            if (index >= 1 && index <= maxEvidenceIndex && !refs.contains(ref)) {
                refs.add(ref);
            }
        }
        return List.copyOf(refs);
    }

    private boolean containsForbiddenTerms(String statement) {
        String normalized = statement.toLowerCase(Locale.ROOT);
        return FORBIDDEN_TRADING_TERMS.stream().anyMatch(normalized::contains);
    }

    private String cleanJson(String raw) {
        String text = raw == null ? "" : raw.trim();
        if (text.startsWith("```")) {
            int firstLine = text.indexOf('\n');
            int lastFence = text.lastIndexOf("```");
            if (firstLine >= 0 && lastFence > firstLine) {
                text = text.substring(firstLine + 1, lastFence).trim();
            }
        }
        int objectStart = text.indexOf('{');
        int objectEnd = text.lastIndexOf('}');
        return objectStart >= 0 && objectEnd >= objectStart
                ? text.substring(objectStart, objectEnd + 1) : text;
    }

    private Signal classify(FinancialMetricResult metric) {
        BigDecimal value = metric.value();
        return switch (metric.metricName()) {
            case "营收同比", "毛利率", "净利率", "ROE", "ETF涨跌幅" -> value.signum() > 0
                    ? Signal.BULL : value.signum() < 0 ? Signal.BEAR : Signal.NEUTRAL;
            case "经营现金流 / 净利润" -> value.compareTo(BigDecimal.ONE) >= 0 ? Signal.BULL : Signal.BEAR;
            case "资产负债率" -> value.compareTo(new BigDecimal("60")) >= 0 ? Signal.BEAR : Signal.NEUTRAL;
            case "ETF折溢价率" -> value.abs().compareTo(BigDecimal.ONE) > 0 ? Signal.BEAR : Signal.NEUTRAL;
            default -> Signal.NEUTRAL;
        };
    }

    private ResearchClaim metricClaim(
            String side,
            String title,
            FinancialMetricResult metric,
            FinancialSnapshot snapshot,
            String template
    ) {
        List<String> refs = evidenceRefs(snapshot, metric.evidenceRefs());
        String strength = refs.size() >= 2 ? "HIGH" : refs.isEmpty() ? "LOW" : "MEDIUM";
        return new ResearchClaim(side, title,
                template.formatted(metric.metricName(), metric.displayValue()), refs, strength);
    }

    private void addMissingClaim(List<ResearchClaim> bearCases, FinancialMetricResult metric) {
        if (bearCases.size() >= MAX_CLAIMS_PER_SIDE || "OK".equals(metric.status())) {
            return;
        }
        bearCases.add(new ResearchClaim(
                "BEAR",
                "数据缺口",
                "“%s”未能计算：%s。".formatted(metric.metricName(), metric.reason()),
                List.of(),
                "LOW"
        ));
    }

    private void appendRiskClaims(
            List<ResearchClaim> bearCases,
            FinancialRiskAssessment riskAssessment,
            FinancialSnapshot snapshot
    ) {
        if (riskAssessment == null) {
            return;
        }
        for (FinancialRiskDimension dimension : riskAssessment.dimensions()) {
            if (bearCases.size() >= MAX_CLAIMS_PER_SIDE || dimension.score() < 6) {
                continue;
            }
            List<String> metricRefs = dimension.evidenceRef() == null
                    ? List.of()
                    : java.util.Arrays.stream(dimension.evidenceRef().split("[,，]"))
                            .map(String::trim)
                            .filter(value -> !value.isBlank())
                            .toList();
            bearCases.add(new ResearchClaim(
                    "BEAR",
                    dimension.name(),
                    dimension.reason(),
                    evidenceRefs(snapshot, metricRefs),
                    dimension.score() >= 8 ? "HIGH" : "MEDIUM"
            ));
        }
    }

    private List<String> evidenceRefs(FinancialSnapshot snapshot, List<String> metricNames) {
        Set<String> names = new LinkedHashSet<>(metricNames == null ? List.of() : metricNames);
        List<String> refs = new ArrayList<>();
        for (int index = 0; index < snapshot.evidenceItems().size(); index++) {
            FinancialEvidenceItem item = snapshot.evidenceItems().get(index);
            if (item.effective() && names.contains(item.metricName())) {
                refs.add("E" + (index + 1));
            }
        }
        return List.copyOf(refs);
    }

    private void ensureSideHasClaim(
            List<ResearchClaim> claims,
            String side,
            FinancialSnapshot snapshot,
            String title,
            String statement,
            String strength
    ) {
        if (!claims.isEmpty()) {
            return;
        }
        List<String> refs = new ArrayList<>();
        for (int index = 0; index < snapshot.evidenceItems().size(); index++) {
            if (snapshot.evidenceItems().get(index).effective()) {
                refs.add("E" + (index + 1));
                break;
            }
        }
        claims.add(new ResearchClaim(side, title, statement, refs, strength));
    }

    private enum Signal {
        BULL,
        BEAR,
        NEUTRAL
    }

    /**
     * 表示一轮辩论的结构化结果。
     * @param rebuttals 通过校验的反驳列表。
     * @param status 辩论轮次状态。
     */
    private record DebateRound(List<DebateRebuttal> rebuttals, String status) {
    }
}
