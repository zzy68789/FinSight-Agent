package com.zzy.finsight.component.filing;

import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;

/** 仅向本地模型提供短问题，接受枚举提议。进程一次一题，结束后释放显存，不跨用户复用上下文。 */
@Component
public final class LocalQuestionRouter {
    private final ObjectMapper json;
    private final Path directory;
    private final boolean enabled;
    private final Semaphore slot = new Semaphore(1);

    public LocalQuestionRouter(ObjectMapper json,
                               @Value("${finsight.filing-router.enabled:false}") boolean enabled,
                               @Value("${finsight.filing-router.directory:../local-model}") String directory) {
        this.json = json;
        this.enabled = enabled;
        this.directory = Path.of(directory).toAbsolutePath().normalize();
    }

    /**
     * @param intent 候选意图，不得携带金额、指令或路径
     * @param inputTokens 实际输入令牌
     * @param outputTokens 实际输出令牌
     */
    public record Prediction(FilingIntent intent, int inputTokens, int outputTokens) {}

    /**
     * @param prediction 合法的结构化候选，未产生时为空
     * @param reason 模型未启用、繁忙或本次失败的原因
     */
    public record Attempt(Prediction prediction, String reason) {}

    /** 工具入口、权重与工作目录由部署配置确定。问题通过标准输入传递，不拼接命令。 */
    public Attempt classify(String question) {
        if (!enabled) return new Attempt(null, "未启用本地模型");
        if (!slot.tryAcquire()) return new Attempt(null, "模型繁忙");
        Process process = null;
        try {
            if (!Files.isRegularFile(directory.resolve("route.mjs"))
                    || !Files.isRegularFile(directory.resolve("Qwen3-1.7B-Q4_K_M.gguf"))) {
                return new Attempt(null, "本机未安装分类器或权重");
            }
            var builder = new ProcessBuilder("node", "route.mjs", "Qwen3-1.7B-Q4_K_M.gguf")
                    .directory(directory.toFile()).redirectError(ProcessBuilder.Redirect.DISCARD);
            builder.environment().keySet().retainAll(Set.of("PATH", "HOME", "TEMP", "TMP", "TMPDIR", "SystemRoot", "LANG"));
            process = builder.start();
            try (var input = process.getOutputStream()) {
                input.write(json.writeValueAsBytes(Map.of("question", question)));
            }
            if (!process.waitFor(16, TimeUnit.SECONDS)) return new Attempt(null, "本地推理超时");
            if (process.exitValue() != 0) return new Attempt(null, "本地模型未能完成推理");
            try (var output = process.getInputStream()) {
                return decode(output.readNBytes(2049));
            }
        } catch (InterruptedException interrupted) {
            Thread.currentThread().interrupt();
            return new Attempt(null, "本次推理中止");
        } catch (IOException | RuntimeException ignored) {
            return new Attempt(null, "本地分类器不可用");
        } finally {
            if (process != null && process.isAlive()) process.destroyForcibly();
            slot.release();
        }
    }

    /** 只接受固定的三个字段，拒绝额外内容、未知意图和异常令牌计数。 */
    Attempt decode(byte[] payload) {
        if (payload == null || payload.length > 2048) return new Attempt(null, "本地分类结果长度不符");
        try {
            var node = json.reader()
                    .with(com.fasterxml.jackson.databind.DeserializationFeature.FAIL_ON_TRAILING_TOKENS)
                    .with(com.fasterxml.jackson.databind.DeserializationFeature.FAIL_ON_READING_DUP_TREE_KEY)
                    .readTree(payload);
            if (node != null && node.isObject() && node.size() == 3 && node.path("intent").isTextual()
                    && node.path("inputTokens").isInt() && node.path("outputTokens").isInt()) {
                var prediction = new Prediction(FilingIntent.valueOf(node.path("intent").textValue()),
                        node.path("inputTokens").intValue(), node.path("outputTokens").intValue());
                if (prediction.inputTokens() > 0 && prediction.inputTokens() <= 2048
                        && prediction.outputTokens() > 0 && prediction.outputTokens() <= 28) {
                    return new Attempt(prediction, "");
                }
            }
        } catch (IOException | IllegalArgumentException ignored) {
            return new Attempt(null, "本地分类结果无法识别");
        }
        return new Attempt(null, "本地分类结果格式不符");
    }

    public boolean enabled() {
        return enabled;
    }
}
