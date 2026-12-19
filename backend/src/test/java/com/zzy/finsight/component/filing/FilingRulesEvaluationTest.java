package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zzy.finsight.dto.filing.FilingAnswer;
import com.zzy.finsight.service.impl.FilingServiceImpl;
import org.junit.jupiter.api.Test;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

/** 可复跑的无模型基线，采用与真实服务相同的公司、截止日、范围与冲突判断。 */
class FilingRulesEvaluationTest {
    @Test
    void evaluateOfflineWithoutModel() throws IOException {
        var mapper = new ObjectMapper().findAndRegisterModules();
        var service = new FilingServiceImpl(new FilingCatalog(mapper), new FilingQuestionEngine(
                new LocalQuestionRouter(mapper, false, ".")));
        var output = Path.of("target", "filing-rules");
        Files.createDirectories(output);
        for (var name : List.of("cases", "extra")) {
            var cases = mapper.readTree(Path.of("..", "local-model", name + ".json").toFile());
            var stats = new ArrayList<Map<String, String>>();
            int correct = 0;
            for (var item : cases) {
                var question = item.get(0).textValue();
                var expected = item.get(1).textValue();
                var data = service.ask(new FilingAnswer.Question("600519", 2025,
                        LocalDate.of(2026, 4, 17), question));
                String actual = data.routing().selected();
                if (actual.equals(expected)) correct++;
                assertThat(data.routing().inputTokens()).isZero();
                if (actual.equals("NO_ANSWER")) {
                    assertThat(data.values()).isEmpty();
                    assertThat(data.sources()).isEmpty();
                } else {
                    assertThat(data.state()).as(question).isEqualTo("ANSWERED");
                    assertThat(actual).as(question).isEqualTo(expected);
                }
                stats.add(Map.of("question", question, "expected", expected, "intent", actual));
            }
            assertThat(stats).isNotEmpty();
            mapper.writerWithDefaultPrettyPrinter().writeValue(output.resolve(name + ".json").toFile(),
                    Map.of("correct", correct, "total", stats.size(), "stats", stats));
        }
    }
}
