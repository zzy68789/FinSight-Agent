package com.zzy.finsight.agent.tool;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.component.analysis.FinancialMetricEngine;
import com.zzy.finsight.dto.agent.ResearchRunRequest;
import org.springframework.stereotype.Component;

import java.util.Map;
import java.util.regex.Pattern;

/** 当用户问及利润变动拆解时，基于相同快照一次性产出常规指标与两种替换顺序。 */
@Component
public final class ProfitBridgeTool implements ResearchTool<NoToolArguments> {
    public static final String NAME = "decompose_profit_change";
    private static final Pattern DECOMPOSE = Pattern.compile("拆解|分解|拆分|贡献|替换顺序|连环替代");
    private final FinancialMetricEngine engine;

    public ProfitBridgeTool(FinancialMetricEngine engine) {
        this.engine = engine;
    }

    /** 普通证券研究仍使用常规指标工具。分解必须有上下两期营业收入与归母净利润。 */
    public static boolean required(ResearchRunRequest request) {
        return request != null && required(request.getSearchMode(), request.getResearchQuestion());
    }

    private static boolean required(String mode, String question) {
        return "filing".equals(mode) && question != null && (question.contains("利润") || question.contains("盈利"))
                && DECOMPOSE.matcher(question).find();
    }

    /** 在模型规划、规则回退和质量门禁重算中保持相同选择。 */
    public static String metricTool(ResearchRunRequest request) {
        return required(request) ? NAME : "calculate_financial_metrics";
    }

    @Override
    public String name() {
        return NAME;
    }

    @Override
    public String description() {
        return "仅用于公开年报的利润拆解，返回常规指标及先换收入、先换归母净利率的两条算术路径。";
    }

    @Override
    public ToolDefinition definition() {
        return ToolDefinition.readOnly(NAME, description(), Map.of("metrics", "FinancialMetricResult[]"));
    }

    @Override
    public NoToolArguments decode(Map<String, Object> arguments, ObjectMapper mapper) {
        return ToolDecoders.noArguments(arguments);
    }

    /** 输入来自冻结快照，工具参数不能替换任一金额或调整报告期。 */
    @Override
    public ToolResult execute(ToolContext context, NoToolArguments arguments) {
        var request = context.request();
        if (!required(request.searchMode(), request.researchQuestion()) || context.snapshot() == null
                || !"filing".equals(context.snapshot().searchMode())) {
            return ToolResult.failure("须先选择公开年报与利润拆解问题", "FILING_CONTEXT_REQUIRED", false);
        }
        var metrics = engine.computeWithProfitBridge(context.snapshot());
        if (metrics.stream().anyMatch(metric -> !"OK".equals(metric.status()))) {
            return ToolResult.failure("缺少有效的年报比较列或收入分母，无法拆解", "MISSING_INPUT", false);
        }
        return ToolResult.success("已计算 " + metrics.size() + " 项指标，按两种顺序复核了归母净利润变动",
                new ToolPayload.Metrics(metrics));
    }
}
