package com.zzy.finsight.dto.filing;

import com.zzy.finsight.component.filing.FilingCalculator;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

import java.time.LocalDate;
import java.util.List;

/**
 * 一次只读年报问答，引用均指向当次输入中的原表行。
 * @param state 答复、需澄清、未披露、缺证或范围外
 * @param title 当前核验问题的短标题
 * @param explanation 确定性解读与口径限制
 * @param values 带计算说明的单项结果
 * @param sources 用到的年度原表行
 * @param routing 实际分类过程
 */
public record FilingAnswer(String state, String title, String explanation, List<Value> values,
                           List<FilingCalculator.Source> sources, Routing routing) {
    /**
     * @param ticker 选中公司的证券代码
     * @param year 报告年度
     * @param asOfDate 只读截至当日已披露的年报
     * @param question 对所选年报的一个问题
     */
    public record Question(@NotNull @Pattern(regexp = "[0-9]{6}") String ticker, int year,
                           @NotNull LocalDate asOfDate, @NotBlank @Size(max = 180) String question) {}

    /**
     * @param label 指标与期间
     * @param display 结果及量纲
     * @param basis 对应原表列或计算口径
     */
    public record Value(String label, String display, String basis) {}

    /**
     * @param mode 规则、模型、口径校验、降级或前置拦截
     * @param selected 最终采用的计算类型
     * @param proposed 本地模型的原始提议，未调用时为空
     * @param reason 选择或停止的原因
     * @param inputTokens 模型实际输入消耗
     * @param outputTokens 模型实际输出消耗
     * @param elapsedMs 路由耗时，含模型启动
     */
    public record Routing(String mode, String selected, String proposed, String reason,
                          int inputTokens, int outputTokens, long elapsedMs) {}
}
