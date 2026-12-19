package com.zzy.finsight.agent.event;

import com.zzy.finsight.mapper.AgentEventOutboxMapper;
import com.zzy.finsight.service.SseService;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;

import java.io.IOException;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;

/**
 * 统一 Agent 事件的历史重放、实时订阅、序号去重与 SSE 连接清理。
 */
@Component
public class AgentEventStreamModule {
    private final AgentEventOutboxMapper mapper;
    private final SseService sseService;
    private final Map<Long, CopyOnWriteArrayList<Subscription>> subscriptions = new ConcurrentHashMap<>();

    public AgentEventStreamModule(AgentEventOutboxMapper mapper, SseService sseService) {
        this.mapper = mapper;
        this.sseService = sseService;
    }

    /**
     * 先注册实时订阅再重放缺失事件，通过内部缓冲消除查询历史期间的竞态窗口。
     */
    public SseEmitter subscribe(long taskId, long afterSequence, boolean terminal) {
        SseEmitter emitter = new SseEmitter(0L);
        Subscription subscription = new Subscription(taskId, Math.max(0L, afterSequence), emitter);
        subscriptions.compute(taskId, (id, current) -> {
            var group = current == null ? new CopyOnWriteArrayList<Subscription>() : current;
            group.add(subscription);
            return group;
        });
        emitter.onCompletion(subscription::remove);
        emitter.onTimeout(subscription::remove);
        emitter.onError(ignored -> subscription.remove());
        try {
            subscription.replay(mapper.findAfterSequence(taskId, Math.max(0L, afterSequence)), terminal);
        } catch (RuntimeException exception) {
            subscription.fail(exception);
            throw exception;
        }
        return emitter;
    }

    /** 把事务提交后的事件广播给当前实例内的所有订阅者。 */
    public void publish(AgentEvent event) {
        if (event == null) {
            return;
        }
        List<Subscription> current = subscriptions.get(event.taskId());
        if (current != null) current.forEach(subscription -> subscription.offer(event));
    }

    /**
     * 从共享数据库补取其他实例提交或投递的事件，避免 SSE 依赖粘性会话。
     */
    @Scheduled(fixedDelayString = "${finsight.agent.event-stream-poll-interval-ms:1000}")
    public void pollCommittedEvents() {
        subscriptions.forEach((taskId, current) -> {
            if (current.isEmpty()) {
                return;
            }
            long afterSequence = current.stream()
                    .mapToLong(Subscription::lastSequence)
                    .min()
                    .orElse(0L);
            mapper.findAfterSequence(taskId, afterSequence).forEach(this::publish);
        });
    }

    private boolean isTerminal(AgentEvent event) {
        return "run_completed".equals(event.type()) || "run_stopped".equals(event.type());
    }

    private final class Subscription {
        private final long taskId;
        private final SseEmitter emitter;
        private final TreeMap<Long, AgentEvent> buffered = new TreeMap<>();
        private long lastSequence;
        private boolean replaying = true;
        private boolean closed;

        private Subscription(long taskId, long afterSequence, SseEmitter emitter) {
            this.taskId = taskId;
            this.lastSequence = afterSequence;
            this.emitter = emitter;
        }

        /** 历史查询与实时投递共用序号缓冲，优先采用已提交的历史事件。 */
        private synchronized void replay(List<AgentEvent> history, boolean terminal) {
            if (closed) return;
            if (history != null) {
                for (AgentEvent event : history) {
                    if (event.sequence() > lastSequence) buffered.put(event.sequence(), event);
                }
            }
            replaying = false;
            flushContiguous(terminal);
        }

        /** 只接受游标之后的事件，重复或提前到达的消息不影响游标。 */
        private synchronized void offer(AgentEvent event) {
            if (closed || event.sequence() <= lastSequence) return;
            buffered.putIfAbsent(event.sequence(), event);
            if (!replaying) flushContiguous(false);
        }

        /** 仅发送连续前缀。缺口由定时查询补回，结束信号不能越过缺口或后续重试。 */
        private void flushContiguous(boolean terminal) {
            AgentEvent latest = null;
            while (!closed && buffered.containsKey(lastSequence + 1)) {
                latest = buffered.remove(lastSequence + 1);
                deliver(latest);
            }
            if (closed || !buffered.isEmpty()) return;
            if (!terminal && (latest == null || !isTerminal(latest))) return;
            try {
                if (latest != null && "run_stopped".equals(latest.type())
                        && mapper.hasLaterAttempt(taskId, lastSequence)) return;
                finish();
            } catch (RuntimeException exception) {
                // 不确定是否为最后一次停止时关闭本次订阅，由客户端按序号重连。
                fail(exception);
            }
        }

        private void deliver(AgentEvent event) {
            if (closed || event.sequence() <= lastSequence) {
                return;
            }
            try {
                sseService.sendAgentEvent(emitter, event);
                lastSequence = event.sequence();
            } catch (IOException | RuntimeException exception) {
                fail(exception);
            }
        }

        private void finish() {
            if (closed) {
                return;
            }
            closed = true;
            remove();
            try {
                sseService.done(emitter);
            } catch (IOException | RuntimeException exception) {
                emitter.completeWithError(exception);
            }
        }

        private void fail(Throwable throwable) {
            if (closed) {
                return;
            }
            closed = true;
            remove();
            emitter.completeWithError(throwable);
        }

        /** 同一任务的订阅增删按键串行，避免移除旧连接时丢掉并发的新连接。 */
        private synchronized void remove() {
            closed = true;
            buffered.clear();
            subscriptions.computeIfPresent(taskId, (id, current) -> {
                current.remove(this);
                return current.isEmpty() ? null : current;
            });
        }

        private synchronized long lastSequence() {
            return lastSequence;
        }
    }
}
