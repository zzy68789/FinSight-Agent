package com.zzy.finsight.agent.tool;

/** 为规划、补证和最终工具执行提供相同的取数范围，模型输出无法扩大用户选择。 */
public final class EvidenceSourcePolicy {
    private EvidenceSourcePolicy() {}

    /** 年报工具只在明确选择年报时可用，文档模式不得访问联网数据。 */
    public static boolean allows(String name, String mode) {
        if ("filing".equals(mode)) return AnnualFilingTool.NAME.equals(name);
        if (AnnualFilingTool.NAME.equals(name)) return false;
        if ("get_company_profile".equals(name)) return true;
        if ("document".equals(mode)) return "retrieve_uploaded_reports".equals(name);
        if ("web".equals(mode)) return !"retrieve_uploaded_reports".equals(name);
        return true;
    }

    /** 纯计算和主体解析工具不受数据源切换影响。 */
    public static boolean allows(ResearchTool<?> tool, String mode) {
        if (ProfitBridgeTool.NAME.equals(tool.name())) return "filing".equals(mode);
        return !tool.producesEvidence() || allows(tool.name(), mode);
    }
}
