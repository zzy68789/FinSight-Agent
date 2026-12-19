package com.zzy.finsight.mapper;

import com.zzy.finsight.domain.ResearchNotFoundException;
import com.zzy.finsight.domain.stock.FinancialEvidenceItem;
import com.zzy.finsight.domain.stock.FinancialMetricResult;
import com.zzy.finsight.domain.stock.FinancialSnapshot;
import com.zzy.finsight.domain.stock.PersistedFinancialSnapshot;
import com.zzy.finsight.domain.stock.StockSubject;
import com.zzy.finsight.dto.stock.StockBadCaseFeedbackRequest;
import com.zzy.finsight.dto.stock.StockReportReplayResponse;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;

import java.time.LocalDateTime;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;

/**
 * 定义金融快照、证据、指标和反馈的数据访问操作。
 */
@Mapper
public interface FinancialSnapshotMapper {
    default long saveSnapshot(long ownerId, long taskId, String threadId, FinancialSnapshot snapshot, String status) {
        return saveSnapshot(ownerId, taskId, threadId, snapshot, status, "");
    }

    default long saveSnapshot(
            long ownerId,
            long taskId,
            String threadId,
            FinancialSnapshot snapshot,
            String status,
            String dataSnapshotHash
    ) {
        return saveSnapshotInternal(
                ownerId, taskId, threadId, snapshot, status, dataSnapshotHash, null
        );
    }

    /** 创建首个 Agent 快照，并把已有证据绑定到产生它们的工具调用。 */
    default long saveAgentSnapshot(
            long ownerId,
            long taskId,
            String threadId,
            FinancialSnapshot snapshot,
            String status,
            String dataSnapshotHash,
            long toolCallId
    ) {
        return saveSnapshotInternal(
                ownerId, taskId, threadId, snapshot, status, dataSnapshotHash, toolCallId
        );
    }

    private long saveSnapshotInternal(
            long ownerId,
            long taskId,
            String threadId,
            FinancialSnapshot snapshot,
            String status,
            String dataSnapshotHash,
            Long toolCallId
    ) {
        StockSubject subject = snapshot.subject();
        LocalDateTime now = LocalDateTime.now();
        Map<String, Object> command = new LinkedHashMap<>();
        command.put("ownerId", ownerId);
        command.put("taskId", taskId);
        command.put("threadId", threadId);
        command.put("ticker", subject.ticker());
        command.put("exchangeCode", subject.exchange());
        command.put("companyName", subject.companyName());
        command.put("industry", subject.industry());
        command.put("reportPeriod", snapshot.reportPeriod());
        command.put("searchMode", snapshot.searchMode());
        command.put("snapshot", snapshot);
        command.put("dataSnapshotHash", dataSnapshotHash);
        command.put("status", status);
        command.put("createdAt", now);
        command.put("updatedAt", now);
        insertSnapshot(command);
        Number id = (Number) command.get("id");
        if (id == null) {
            throw new IllegalStateException("保存股票分析快照后未返回主键");
        }
        long snapshotId = id.longValue();
        for (FinancialEvidenceItem item : snapshot.evidenceItems()) {
            insertEvidence(evidenceCommand(snapshotId, taskId, toolCallId, item));
        }
        return snapshotId;
    }

    int insertSnapshot(Map<String, Object> command);

    int insertEvidence(Map<String, Object> command);

    /** 将本轮工具新增证据追加到账本，并绑定工具调用。 */
    default void appendEvidence(
            long snapshotId,
            long taskId,
            Long toolCallId,
            List<FinancialEvidenceItem> evidenceItems
    ) {
        for (FinancialEvidenceItem item : evidenceItems == null ? List.<FinancialEvidenceItem>of() : evidenceItems) {
            insertEvidence(evidenceCommand(snapshotId, taskId, toolCallId, item));
        }
    }

    /** 更新增量证据合并后的快照内容与指纹。 */
    int updateSnapshot(
            @Param("snapshotId") long snapshotId,
            @Param("snapshot") FinancialSnapshot snapshot,
            @Param("dataSnapshotHash") String dataSnapshotHash,
            @Param("status") String status,
            @Param("updatedAt") LocalDateTime updatedAt
    );

    /** 将快照重仲裁后的证据问题码同步回证据账本。 */
    default void synchronizeEvidenceIssues(
            long snapshotId,
            long taskId,
            List<FinancialEvidenceItem> evidenceItems
    ) {
        for (FinancialEvidenceItem item : evidenceItems == null ? List.<FinancialEvidenceItem>of() : evidenceItems) {
            updateEvidenceIssue(
                    snapshotId,
                    taskId,
                    evidenceKey(item),
                    item.issueCode() == null ? "" : item.issueCode()
            );
        }
    }

    /** 按稳定证据键更新单条证据的当前问题码。 */
    int updateEvidenceIssue(
            @Param("snapshotId") long snapshotId,
            @Param("taskId") long taskId,
            @Param("evidenceKey") String evidenceKey,
            @Param("issueCode") String issueCode
    );

    default void saveMetrics(long snapshotId, long taskId, List<FinancialMetricResult> metrics) {
        if (countMetrics(taskId) > 0) {
            return;
        }
        for (FinancialMetricResult metric : metrics) {
            Map<String, Object> command = new LinkedHashMap<>();
            command.put("snapshotId", snapshotId);
            command.put("taskId", taskId);
            command.put("metricName", metric.metricName());
            command.put("formula", metric.formula());
            command.put("formulaVersion", metric.formulaVersion());
            command.put("metricValue", metric.value());
            command.put("displayValue", metric.displayValue());
            command.put("status", metric.status());
            command.put("reason", metric.reason());
            command.put("evidenceRefs", metric.evidenceRefs());
            command.put("createdAt", LocalDateTime.now());
            insertMetric(command);
        }
    }

    /** 用当前证据对应的最新指标替换旧派生结果。 */
    default void replaceMetrics(long snapshotId, long taskId, List<FinancialMetricResult> metrics) {
        deleteMetrics(taskId);
        saveMetrics(snapshotId, taskId, metrics);
    }

    int deleteMetrics(@Param("taskId") long taskId);

    int countMetrics(@Param("taskId") long taskId);

    int insertMetric(Map<String, Object> command);

    Optional<PersistedFinancialSnapshot> findSnapshot(
            @Param("ownerId") long ownerId,
            @Param("taskId") long taskId
    );

    /** 仅允许使用当前用户拥有且未删除的正式报告对应的冻结年报。 */
    Optional<PersistedFinancialSnapshot> findFrozenFiling(
            @Param("ownerId") long ownerId,
            @Param("taskId") long taskId
    );

    List<FinancialMetricResult> findMetrics(@Param("taskId") long taskId);

    /** 写入时再次校验任务归属。自己的失败任务即使尚未形成快照也可以反馈。 */
    default void saveFeedback(long ownerId, long taskId, StockBadCaseFeedbackRequest request) {
        String replaySnapshot = findReplay(ownerId, taskId)
                .map(StockReportReplayResponse::snapshotJson)
                .orElse("{}");
        if (insertFeedback(ownerId, taskId, request.getFeedbackType(), request.getDetail(),
                replaySnapshot, LocalDateTime.now()) != 1) {
            throw new ResearchNotFoundException("未找到可反馈的研究任务");
        }
    }

    int insertFeedback(
            @Param("ownerId") long ownerId,
            @Param("taskId") long taskId,
            @Param("feedbackType") String feedbackType,
            @Param("detail") String detail,
            @Param("replaySnapshotJson") String replaySnapshotJson,
            @Param("createdAt") LocalDateTime createdAt
    );

    default Optional<StockReportReplayResponse> findReplay(long ownerId, long taskId) {
        Optional<String> snapshot = findLatestSnapshotJson(ownerId, taskId);
        if (snapshot.isEmpty()) {
            return Optional.empty();
        }
        return Optional.of(new StockReportReplayResponse(
                taskId,
                snapshot.orElseThrow(),
                findEvidenceJson(taskId),
                findMetricJson(taskId)
        ));
    }

    Optional<String> findLatestSnapshotJson(@Param("ownerId") long ownerId, @Param("taskId") long taskId);

    List<String> findEvidenceJson(@Param("taskId") long taskId);

    List<String> findMetricJson(@Param("taskId") long taskId);

    private static Map<String, Object> evidenceCommand(
            long snapshotId,
            long taskId,
            Long toolCallId,
            FinancialEvidenceItem item
    ) {
        Map<String, Object> command = new LinkedHashMap<>();
        command.put("snapshotId", snapshotId);
        command.put("taskId", taskId);
        command.put("toolCallId", toolCallId);
        command.put("evidenceKey", evidenceKey(item));
        command.put("sourceType", item.sourceType());
        command.put("sourceName", item.sourceName());
        command.put("url", item.url());
        command.put("pageNumber", item.pageNumber());
        command.put("reportPeriod", item.reportPeriod());
        command.put("metricName", item.metricName());
        command.put("rawValue", item.rawValue());
        command.put("normalizedValue", item.normalizedValue());
        command.put("excerpt", item.excerpt());
        command.put("confidence", item.confidence());
        command.put("asOfTime", item.asOf());
        command.put("issueCode", item.issueCode());
        command.put("createdAt", LocalDateTime.now());
        return command;
    }

    private static String evidenceKey(FinancialEvidenceItem item) {
        String canonical = String.join("|",
                safe(item.sourceType()), safe(item.sourceName()), safe(item.url()),
                item.pageNumber() == null ? "" : item.pageNumber().toString(),
                safe(item.reportPeriod()), safe(item.metricName()),
                item.rawValue() == null ? "" : item.rawValue().stripTrailingZeros().toPlainString(),
                safe(item.excerpt())
        );
        try {
            byte[] digest = java.security.MessageDigest.getInstance("SHA-256")
                    .digest(canonical.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            return java.util.HexFormat.of().formatHex(digest);
        } catch (java.security.NoSuchAlgorithmException exception) {
            throw new IllegalStateException("当前 JDK 不支持 SHA-256", exception);
        }
    }

    private static String safe(String value) {
        return value == null ? "" : value.trim();
    }
}
