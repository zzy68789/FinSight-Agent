package com.zzy.finsight.agent.runtime;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.dto.agent.ResearchBudgetRequest;
import com.zzy.finsight.infrastructure.serialization.ResearchRunRequestCodec;
import com.zzy.finsight.dto.agent.ResearchRunRequest;
import org.junit.jupiter.api.Test;

import java.time.Duration;

import static org.assertj.core.api.Assertions.assertThat;

class AgentBudgetGuardTest {

    @Test
    void nestedBudgetAcceptsDocumentedNamesAndKeepsHistoricalPayloads() {
        ResearchRunRequestCodec codec = new ResearchRunRequestCodec(new ObjectMapper().findAndRegisterModules());
        ResearchRunRequest current = codec.fromJson("""
                {"budget":{"max_turns":6,"max_tool_calls":2,"timeout_seconds":30}}
                """);
        ResearchRunRequest historical = codec.fromJson("""
                {"budget":{"maxTurns":6,"maxToolCalls":2,"timeoutSeconds":30}}
                """);
        assertThat(current.getBudget()).isEqualTo(new ResearchBudgetRequest(6, 2, 30));
        assertThat(historical.getBudget()).isEqualTo(current.getBudget());
        assertThat(codec.fromJson(codec.toJson(current)).getBudget()).isEqualTo(current.getBudget());
    }

    @Test
    void clientBudgetCanOnlyReduceServerLimits() {
        AgentBudgetGuard guard = new AgentBudgetGuard(
                8, 12, 3, 2, 3, 4, 2, Duration.ofSeconds(180), Duration.ofSeconds(30)
        );
        ResearchRunRequest request = new ResearchRunRequest();
        request.setTicker("600519");
        request.setResearchQuestion("分析主要风险");
        request.setResearchDepth("standard");
        request.setBudget(new ResearchBudgetRequest(99, 5, 999));

        AgentBudget budget = guard.resolve(request);

        assertThat(budget.maxTurns()).isEqualTo(8);
        assertThat(budget.maxToolCalls()).isEqualTo(5);
        assertThat(budget.timeout()).isEqualTo(Duration.ofSeconds(180));
    }
}
