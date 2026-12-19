import { shallowRef } from 'vue'
import { createAgentEventProjection, reduceAgentEvent, replayAgentEvents } from '../modules/agentEventProjection'

// 只在收到完成事件后呈现整份报告，不用定时器模拟逐字输出。
export function useAgentRunProjection() {
  const run = shallowRef(createAgentEventProjection())
  function reset() { run.value = createAgentEventProjection() }
  function accept(event) { run.value = reduceAgentEvent(run.value, event) }
  function replay(events) { run.value = replayAgentEvents(events) }
  return {run, reset, accept, replay}
}
