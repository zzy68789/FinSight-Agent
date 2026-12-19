// 两条路径使用同一题集。单独测原始分类器，或通过后端测完整的日期、范围与口径校验。
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { strict as assert } from 'node:assert'

const [filename='cases.json', service] = process.argv.slice(2)
const cases = JSON.parse(readFileSync(new URL(filename,import.meta.url)))
const dir = fileURLToPath(new URL('.',import.meta.url))

async function request(question) {
  const r = await fetch(new URL('/api/filings/ask',service), {
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({question, ticker:'600519',year:2025,asOfDate:'2026-04-17'}),
    signal:AbortSignal.timeout(22000)
  })
  assert.equal(r.status, 200)
  const {data} = await r.json()
  const {state, routing, values, sources}=data
  if(state==='ANSWERED'){
    assert.ok(values.length && sources.length)
    assert.ok(sources.every(it=>it.url.endsWith('#page='+it.page)))
  } else {
    assert.deepEqual(values,[])
    assert.deepEqual(sources,[])
  }
  return {state, intent:state==='ANSWERED'?routing.selected:'NO_ANSWER', proposed:routing.proposed,
    mode:routing.mode, inputTokens:routing.inputTokens, outputTokens:routing.outputTokens}
}

const stats = []
for(const [question,expected] of cases){
  const start=performance.now()
  const result=service ? await request(question) : JSON.parse(execFileSync(process.execPath,['route.mjs','Qwen3-1.7B-Q4_K_M.gguf'], {
    cwd:dir, input:JSON.stringify({question}), encoding:'utf8', timeout:20000, maxBuffer:4096
  }))
  stats.push({question,expected,...result,ms:Math.round(performance.now()-start)})
}
const correct=stats.filter(r=>r.expected===r.intent).length
const refused=stats.filter(r=>r.expected==='NO_ANSWER')
const incorrectAnswers=stats.filter(r=>r.expected!==r.intent && r.intent!=='NO_ANSWER')
const timings=stats.map(r=>r.ms).sort((a,b)=>a-b)
const inputTokens=stats.reduce((sum,r)=>sum+r.inputTokens,0)
const outputTokens=stats.reduce((sum,r)=>sum+r.outputTokens,0)
const p95=timings[Math.ceil(stats.length*.95)-1]
console.log(JSON.stringify({correct, total:stats.length, shouldRefuse:refused.length,
  wrongNonEmpty:incorrectAnswers.length, inputTokens,outputTokens,p95, stats},null,2))
