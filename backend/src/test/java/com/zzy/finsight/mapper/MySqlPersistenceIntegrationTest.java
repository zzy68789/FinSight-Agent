package com.zzy.finsight.mapper;

import com.zzy.finsight.agent.event.AgentEvent;
import com.zzy.finsight.agent.memory.AgentState;
import com.zzy.finsight.agent.planning.PlannerOutput;
import com.zzy.finsight.agent.runtime.DurableTurnCommitModule;
import com.zzy.finsight.agent.runtime.LeaseToken;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIf;
import org.springframework.transaction.support.TransactionTemplate;
import org.testcontainers.DockerClientFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.MySQLContainer;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Properties;

import java.time.LocalDateTime;
import java.util.Map;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * 在真实 MySQL 上验证 Agent 迁移、任务租约、轮次工具轨迹、检查点和报告租户隔离。
 */
@SpringBootTest(properties = {
        "spring.task.scheduling.enabled=false",
        "spring.datasource.hikari.maximum-pool-size=4",
        "spring.datasource.hikari.minimum-idle=1",
        "finsight.agent.event-outbox-immediate-grace=PT1H",
        "finsight.market.tushare.enabled=false"
})
@EnabledIf(value = "mysqlAvailable", disabledReason = "Docker 不可用，且未提供本地一次性 MySQL 测试库")
class MySqlPersistenceIntegrationTest {

    private static final String FIXTURE = System.getProperty("finsight.mysql.fixture");
    private static MySQLContainer<?> container;

    /** 默认仍使用一次性容器。本地脚本显式提供临时库时，配置错误必须让测试失败。 */
    static boolean mysqlAvailable() {
        return FIXTURE != null || DockerClientFactory.instance().isDockerAvailable();
    }

    @AfterAll
    static void stopMysql() {
        if (container != null) container.close();
    }

    @DynamicPropertySource
    static void mysqlProperties(DynamicPropertyRegistry registry) throws IOException {
        if (FIXTURE == null) {
            container = new MySQLContainer<>("mysql:8.4")
                    .withDatabaseName("finsight").withUsername("finsight").withPassword("finsight");
            container.start();
            registry.add("spring.datasource.url", container::getJdbcUrl);
            registry.add("spring.datasource.username", container::getUsername);
            registry.add("spring.datasource.password", container::getPassword);
            return;
        }

        // 只允许脚本生成的本机临时名称，不接收任意数据源地址或应用库账号。
        var p = new Properties();
        try (var stream = Files.newInputStream(Path.of(FIXTURE))) {
            p.load(stream);
        }
        String name = p.getProperty("database", "");
        int port = Integer.parseInt(p.getProperty("port"));
        assertThat(name).matches("finsight_it_[a-f0-9]{12}");
        assertThat(port).isBetween(1, 65535);
        assertThat(p.getProperty("password")).isNotBlank();
        registry.add("spring.datasource.url", () -> "jdbc:mysql://127.0.0.1:" + port + "/" + name
                + "?serverTimezone=Asia/Shanghai&useSSL=false&allowPublicKeyRetrieval=true");
        registry.add("spring.datasource.username", () -> name);
        registry.add("spring.datasource.password", () -> p.getProperty("password"));
    }

    @Autowired
    private TransactionTemplate transactions;

    @Autowired
    private JdbcTemplate jdbcTemplate;
    @Autowired
    private ResearchTaskMapper taskMapper;
    @Autowired
    private CheckpointMapper checkpointMapper;
    @Autowired
    private ReportMapper reportMapper;
    @Autowired
    private AgentRuntimeMapper agentRuntimeMapper;
    @Autowired
    private AgentPlannerCallMapper plannerCallMapper;
    @Autowired
    private AgentEventOutboxMapper eventOutboxMapper;

    @Autowired
    private DurableTurnCommitModule commits;

    @Test
    void onlyOneWorkerCanClaimStaleTaskAndRenewedHeartbeatWins() throws Exception {
        long task = taskMapper.createAgent(7L, "race", "核验", "agent-filing", "{}",
                "planner-v1", "toolset-v1", "policy-v1");
        LocalDateTime before = LocalDateTime.now().minusMinutes(5);
        LocalDateTime old = before.minusHours(1);
        assertThat(commits.claimStaleLease(task, "early", before)).isEmpty();
        assertThat(eventOutboxMapper.hasLaterAttempt(task, 0L)).isTrue();
        jdbcTemplate.update("UPDATE research_task SET updated_at=? WHERE id=?", old, task);
        assertThat(taskMapper.findStaleAgentTasks(before, 10)).anyMatch(row -> row.id() == task);
        var first = commits.claimStaleLease(task, "initial", before).orElseThrow();
        assertThat(first.epoch()).isOne();

        // 真实事务使用两个连接，同时接手同一个过期任务。
        jdbcTemplate.update("UPDATE research_task SET heartbeat_at=? WHERE id=?", old, task);
        var gate = new CyclicBarrier(2);
        var pool = Executors.newFixedThreadPool(2);
        try {
            var one = pool.submit(() -> {
                gate.await(5, TimeUnit.SECONDS);
                return commits.claimStaleLease(task, "worker-a", before);
            });
            var two = pool.submit(() -> {
                gate.await(5, TimeUnit.SECONDS);
                return commits.claimStaleLease(task, "worker-b", before);
            });
            var winner = one.get(10, TimeUnit.SECONDS);
            var other = two.get(10, TimeUnit.SECONDS);
            assertThat(winner.isPresent()).isNotEqualTo(other.isPresent());
            var lease = winner.or(() -> other).orElseThrow();
            assertThat(lease.epoch()).isEqualTo(2);
            assertThat(taskMapper.updateAgentProgressFenced(first, "LATE", 3, 2, old)).isFalse();
        } finally {
            pool.shutdownNow();
        }

        jdbcTemplate.update("UPDATE research_task SET heartbeat_at=? WHERE id=?", old, task);
        var last = commits.claimStaleLease(task, "last", before).orElseThrow();
        assertThat(last.epoch()).isEqualTo(3);
        jdbcTemplate.update("UPDATE research_task SET heartbeat_at=? WHERE id=?", old, task);
        var scanned = taskMapper.findStaleAgentTasks(before, 10).stream()
                .filter(row -> row.id() == task).findFirst().orElseThrow();
        assertThat(commits.claimStaleLease(task, "fourth", before)).isEmpty();
        assertThat(taskMapper.updateAgentProgressFenced(last, "RESEARCH", 1, 1,
                LocalDateTime.now().plusMinutes(5))).isTrue();
        assertThat(commits.stopExhausted(scanned, before)).isFalse();
        assertThat(taskMapper.findExecution(7L, task).orElseThrow().status()).isEqualTo("RUNNING");
        assertThat(eventOutboxMapper.findByTaskId(task)).isEmpty();
        assertThat(taskMapper.finishAgentFenced(last, "FAILED", "TEST_END", null)).isTrue();
        assertThat(eventOutboxMapper.hasLaterAttempt(task, 0L)).isFalse();
    }

    @Test
    void migratesAndPersistsAgentReliabilityContracts() {
        Integer migrationCount = jdbcTemplate.queryForObject(
                "SELECT COUNT(*) FROM flyway_schema_history WHERE success = 1 AND version = '7'",
                Integer.class
        );
        assertThat(migrationCount).isEqualTo(1);

        long taskId = taskMapper.createAgent(
                7L,
                "mysql-integration-thread",
                "分析 600519 的盈利质量",
                "agent-hybrid",
                "{\"ticker\":\"600519\"}",
                "planner-v1",
                "toolset-v1",
                "policy-v1"
        );
        LocalDateTime leaseUntil = LocalDateTime.now().plusMinutes(5);
        LeaseToken lease = taskMapper.startAttemptToken(taskId, "runner-a", leaseUntil).orElseThrow();
        assertThat(lease.epoch()).isEqualTo(1L);
        assertThat(taskMapper.startAttempt(taskId, "runner-b", leaseUntil)).isFalse();

        // 数据库事务回滚时不留下序号空洞或可被订阅的事件。
        transactions.executeWithoutResult(tx -> {
            long discarded = taskMapper.nextEventSequence(lease);
            assertThat(discarded).isEqualTo(1L);
            eventOutboxMapper.insert(new AgentEvent(0L, AgentEvent.CURRENT_SCHEMA_VERSION, taskId,
                    "mysql-integration-thread", discarded, "event-discarded", 0, "run_created",
                    "SUCCESS", Map.of(), "", 0L, null, LocalDateTime.now()));
            tx.setRollbackOnly();
        });
        assertThat(eventOutboxMapper.findByTaskId(taskId)).isEmpty();
        long eventSequence = taskMapper.nextEventSequence(lease);
        assertThat(eventSequence).isEqualTo(1L);
        AgentEvent event = new AgentEvent(
                0L, AgentEvent.CURRENT_SCHEMA_VERSION, taskId, "mysql-integration-thread",
                eventSequence, "event-mysql-1", 0, "run_created", "SUCCESS",
                Map.of("ticker", "600519"), "", 0L, null, LocalDateTime.now()
        );
        long eventId = eventOutboxMapper.insert(event);
        assertThat(eventId).isPositive();
        assertThat(eventOutboxMapper.findByTaskId(taskId)).singleElement()
                .satisfies(saved -> {
                    assertThat(saved.sequence()).isEqualTo(1L);
                    assertThat(saved.payload()).containsEntry("ticker", "600519");
                });

        // 模拟两位发布者争抢、租约超时移交和迟到确认，避免真实等待。
        var now = LocalDateTime.now().plusMinutes(1);
        assertThat(eventOutboxMapper.claimBatch("a", now, now, now.plusSeconds(3), 1)).isOne();
        assertThat(eventOutboxMapper.claimBatch("b", now, now, now.plusSeconds(3), 1)).isZero();
        assertThat(eventOutboxMapper.claimBatch("b", now, now.plusSeconds(4), now.plusSeconds(7), 1)).isOne();
        assertThat(eventOutboxMapper.markClaimPublished(eventId, "a", now.plusSeconds(5))).isZero();
        assertThat(eventOutboxMapper.markClaimPublished(eventId, "b", now.plusSeconds(5))).isOne();
        assertThat(eventOutboxMapper.findPublishAttempts(eventId)).isEqualTo(2);
        assertThat(eventOutboxMapper.findAfterSequence(taskId, 0)).hasSize(1);
        assertThat(eventOutboxMapper.findAfterSequence(taskId, 1)).isEmpty();

        long turnId = agentRuntimeMapper.saveTurnFenced(
                lease,
                1,
                "RESEARCH",
                "CALL_TOOLS",
                Map.of("toolCalls", 1),
                10,
                5,
                0L
        );
        plannerCallMapper.saveForTurn(taskId, turnId, new PlannerOutput<>(
                Map.of("type", "CALL_TOOL"), false, "", 12, 3, 40L,
                "NEXT_ACTION", "FAST", "qwen-fast", 1, true
        ), true);
        assertThat(plannerCallMapper.findByTaskId(taskId)).singleElement()
                .satisfies(call -> {
                    assertThat(call.turnId()).isEqualTo(turnId);
                    assertThat(call.actualModel()).isEqualTo("qwen-fast");
                    assertThat(call.routeCorrect()).isTrue();
                });
        long toolCallId = agentRuntimeMapper.startToolCallFenced(
                lease,
                turnId,
                "call-1",
                "get_financial_statements",
                "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
                Map.of("ticker", "600519"),
                1
        );
        agentRuntimeMapper.completeToolCall(
                toolCallId,
                Map.of("evidenceCount", 3),
                "SUCCESS",
                12L,
                null,
                null,
                LocalDateTime.now()
        );
        agentRuntimeMapper.completeTurn(turnId, "已补充财务报表证据", "SUCCESS", 18L);

        assertThat(agentRuntimeMapper.findTurns(taskId)).singleElement()
                .satisfies(turn -> assertThat(turn.actionType()).isEqualTo("CALL_TOOLS"));
        assertThat(agentRuntimeMapper.findToolCalls(taskId)).singleElement()
                .satisfies(call -> assertThat(call.status()).isEqualTo("SUCCESS"));

        AgentState checkpointState = new AgentState();
        checkpointState.setTaskId(taskId);
        checkpointState.setThreadId("mysql-integration-thread");
        checkpointState.setTurnNo(1);
        checkpointState.setPhase("RESEARCH");
        checkpointState.setContextHash("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb");
        checkpointMapper.saveAgent(
                "mysql-integration-thread",
                taskId,
                1,
                "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
                checkpointState
        );
        assertThat(checkpointMapper.findLatest(
                taskId,
                "AGENT_STATE",
                "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        )).hasValueSatisfying(checkpoint -> {
            assertThat(checkpoint.attemptNo()).isEqualTo(1);
            assertThat(checkpoint.stateVersion()).isEqualTo("agent-state-v4-lite");
            assertThat(checkpoint.stateJson()).contains("RESEARCH");
        });

        long reportId = reportMapper.save(
                7L,
                taskId,
                "mysql-integration-thread",
                "已过评审报告",
                "PASS",
                "",
                null,
                "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
                "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
                null
        );
        assertThat(reportMapper.findReusable(
                7L, "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
        )).hasValueSatisfying(report -> assertThat(report.id()).isEqualTo(reportId));
        assertThat(reportMapper.findReusable(
                8L, "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
        )).isEmpty();

        reportMapper.softDelete(7L, reportId);
        assertThat(reportMapper.findReusable(
                7L, "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
        )).isEmpty();

        assertThat(taskMapper.updateAgentProgressFenced(
                lease, "SYNTHESIS", 1, 1, LocalDateTime.now().plusMinutes(5)
        )).isTrue();

        // 同一实例名重新接手也不能接受旧轮次的提交，校验真正起作用的是单调代次。
        long interruptedId = agentRuntimeMapper.startToolCallFenced(
                lease, turnId, "call-lost", "get_annual_filing", "e".repeat(64), Map.of(), 1);
        jdbcTemplate.update("UPDATE research_task SET lease_until=?, heartbeat_at=? WHERE id=?",
                now.minusHours(1), now.minusHours(1), taskId);
        assertThat(taskMapper.markStaleRetrying(taskId, now.minusMinutes(10))).isTrue();
        var restored = taskMapper.startAttemptToken(taskId, lease.owner(), leaseUntil).orElseThrow();
        assertThat(restored.epoch()).isEqualTo(2L);
        assertThat(agentRuntimeMapper.interruptUnfinishedCalls(lease, now)).isZero();
        assertThat(agentRuntimeMapper.interruptUnfinishedCalls(restored, now)).isOne();
        assertThat(agentRuntimeMapper.interruptUnfinishedCalls(restored, now)).isZero();
        assertThat(agentRuntimeMapper.findToolCalls(taskId)).satisfiesExactly(
                call -> assertThat(call.status()).isEqualTo("SUCCESS"),
                call -> {
                    assertThat(call.id()).isEqualTo(interruptedId);
                    assertThat(call.status()).isEqualTo("INTERRUPTED");
                    assertThat(call.errorCode()).isEqualTo("LEASE_REPLACED");
                });
        assertThat(taskMapper.updateAgentProgressFenced(lease, "RESEARCH", 2, 2, leaseUntil)).isFalse();
        assertThatThrownBy(() -> taskMapper.nextEventSequence(lease)).hasMessageContaining("LEASE_FENCED");
        assertThat(taskMapper.nextEventSequence(restored)).isEqualTo(2L);
    }
}
