package com.zzy.finsight.agent.runtime;

import com.zzy.finsight.domain.TaskExecutionRecord;
import com.zzy.finsight.mapper.ResearchTaskMapper;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.time.LocalDateTime;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.RejectedExecutionException;

/**
 * 扫描心跳过期的 Research Agent 任务并从最近完整 turn 恢复。
 */
@Component
public class AgentRunRecoveryScheduler {
    private final ResearchTaskMapper taskMapper;
    private final DurableAgentRunner runner;
    private final ExecutorService executorService;
    private final Duration staleAfter;

    public AgentRunRecoveryScheduler(
            ResearchTaskMapper taskMapper,
            DurableAgentRunner runner,
            @Qualifier("agentExecutor") ExecutorService executorService,
            @Value("${finsight.agent.recovery-stale-after:PT5M}") Duration staleAfter
    ) {
        this.taskMapper = taskMapper;
        this.runner = runner;
        this.executorService = executorService;
        this.staleAfter = staleAfter == null || staleAfter.isZero() || staleAfter.isNegative()
                ? Duration.ofMinutes(5) : staleAfter;
    }

    /** 每次扫描最多十条停滞任务。执行器满时保留旧状态，留给下一次扫描。 */
    @Scheduled(fixedDelayString = "${finsight.agent.recovery-interval-ms:60000}")
    public void recover() {
        LocalDateTime heartbeatBefore = LocalDateTime.now().minus(staleAfter);
        for (TaskExecutionRecord task : taskMapper.findStaleAgentTasks(heartbeatBefore, 10)) {
            try {
                executorService.execute(() -> runner.recoverStale(task, heartbeatBefore));
            } catch (RejectedExecutionException exception) {
                break;
            }
        }
    }
}
