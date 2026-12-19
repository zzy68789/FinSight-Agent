// 仅针对隔离的本机测试库。创建两个随机账号，覆盖真实 HTTP、SSE 断开续传和租户隔离。
import assert from 'node:assert/strict'
import { mkdir, writeFile, readFile } from 'node:fs/promises'
import { randomUUID } from 'node:crypto'
import { consumeSseChunk } from '../frontend/src/modules/sseEventStream.js'
import { replayAgentEvents } from '../frontend/src/modules/agentEventProjection.js'

const port = Number(process.env.FINSIGHT_LOCAL_PORT || 8000)
const base = 'http://127.0.0.1:' + port + '/api'
const out = process.argv[2]
const signal = () => AbortSignal.timeout(30000)

function call(path, token, data, extra = {}) {
  const headers = {...extra}
  if (token) headers.Authorization = 'Bearer ' + token
  if (data !== undefined) headers['Content-Type'] = 'application/json'
  return fetch(base + path, {signal: signal(), headers,
    method: data === undefined ? 'GET' : 'POST', body: JSON.stringify(data)})
}
async function json(path, token, data) {
  const res = await call(path, token, data)
  assert.equal(res.status, 200, path+' '+res.status)
  const result = await res.json()
  assert.equal(result.code, 0, result.message)
  return result.data
}
async function account() {
  const username = 'check_' + randomUUID().slice(0,12)
  const password = randomUUID()
  const user = await json('/auth/register', null, {username, password,email:username+'@example.invalid'})
  const session = await json('/auth/login',null,{username,password})
  assert.equal(user.userId,session.userId)
  return session.token
}
const request = (ticker, filingYear, cutoff) => ({
  ticker, filing_year:filingYear, search_mode:'filing', as_of_date:cutoff, thread_id:randomUUID(),
  research_question:'对照年报复核营业收入、归母净利润与经营现金流，利润和经营现金流是否同向变化？'
})
async function run(token, payload, interrupt) {
  const res = await call('/research-runs',token,payload)
  assert.equal(res.status,200)
  assert.match(res.headers.get('content-type'),/text\/event-stream/)
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let pending = ''
  const events = []
  let done = false
  while (!done) {
    const part = await reader.read()
    const decoded = consumeSseChunk(pending,part.value || '',part.done)
    pending=decoded.buffer
    for(const msg of decoded.messages) {
      if(msg.data==='[DONE]') {done=true;break}
      const event = JSON.parse(msg.data)
      assert.equal(Number(msg.id),event.data.sequence)
      events.push(event)
      if(interrupt && events.length===3) {
        await reader.cancel()
        const path = '/research-runs/'+event.data.taskId+'/events'
        const resumed = await call(path,token,undefined,{'Last-Event-ID':msg.id})
        assert.equal(resumed.status,200)
        const {messages} = consumeSseChunk('',await resumed.text(),true)
        assert.equal(messages[0].id,'4','续传没有从断点之后开始')
        assert.equal(messages.at(-1).data,'[DONE]')
        for (const next of messages.slice(0,-1)) events.push(JSON.parse(next.data))
        done=true
        break
      }
    }
    if (part.done) break
  }
  assert.ok(done,'没有结束标记')
  assert.deepEqual(events.map(e=>e.data.sequence),Array.from({length:events.length},(_,i)=>i+1))
  const task = events[0].data.taskId
  const trace = await json('/research-runs/'+task+'/trace',token)
  assert.deepEqual(trace.events.map(e=>e.sequence),events.map(e=>e.data.sequence))
  const live = replayAgentEvents(events)
  const stored = replayAgentEvents(trace.events)
  assert.equal(live.finalReport,stored.finalReport)
  assert.equal(live.reportId,stored.reportId)
  const calculation = payload.research_question.includes('拆解') ? 'decompose_profit_change':'calculate_financial_metrics'
  assert.ok(trace.toolCalls.every(c=>['resolve_security','get_annual_filing',calculation,
    'assess_financial_risk','check_evidence_coverage'].includes(c.toolName)))
  return {live,task,trace}
}
const notices = await json('/filings')
assert.equal(notices.length,4)
assert.equal((await call('/reports')).status,401)
const owner = await account()
const other = await account()

// 上传件的解析与知识库上传完全分开，未登录者不能调用。选配目录可使用未入库的第五份原件。
async function documentCheck(token, file, text, count = 1) {
  const body = new FormData()
  for (let i=0; i<count; i++) body.append('file', new Blob([file],{type:'application/pdf'}),'annual.pdf')
  body.set('text',text)
  return fetch(base + '/filings/document/verify',{
    method:'POST',signal:signal(),body,headers: token ? {Authorization:'Bearer ' + token} : {}
  })
}
const broken=Buffer.from('not pdf')
assert.equal((await documentCheck(null,broken,'')).status,401)
assert.equal((await documentCheck(owner,broken,'')).status,422)
assert.equal((await documentCheck(owner,broken,'',2)).status,400)
assert.equal((await documentCheck(owner,broken,'太'.repeat(2001))).status,400)
if (process.env.FILINGS_DIR) {
  const pdf = await readFile(process.env.FILINGS_DIR + '/600600-2025.pdf')
  const draft = '青岛啤酒2025年营业收入324.73亿元。\n归母净利润1亿元。\n第一季度营业收入1亿元。'
  const res = await documentCheck(owner,pdf,draft)
  const data = await res.json()
  assert.equal(res.status,200,data.message)
  assert.equal(data.data.company,'青岛啤酒')
  assert.equal(data.data.facts[0].sources[0].page,5)
  assert.deepEqual(data.data.checks.map(c=>c.status),['MATCH','MISMATCH','UNVERIFIED'])
  assert.equal(data.data.checks[1].expected,'46亿元')
  for (const check of data.data.checks) assert.equal(draft.slice(check.start,check.end),check.actual,'浏览器草稿偏移不匹配')
  assert.equal(JSON.stringify(data).includes('annual.pdf'),false)
  console.log('上传核验通过，匿名、损坏、多件、超长文本、目录外原件与单季拒判均已验证。')
}
// 不依赖文件名或前端筛选。直接对上传接口尝试缺件、同年和不同证券，再比对公开摘录。
async function pairCheck(token, ...buffers) {
  const body=new FormData()
  for(const pdf of buffers) body.append('files',new Blob([pdf],{type:'application/pdf'}),'同名年报.pdf')
  return fetch(base+'/filings/document/compare',{
    method:'POST',signal:signal(),body,headers:token?{Authorization:'Bearer '+token}:{}
  })
}
const example=await json('/filings/reconciliation/example')
assert.deepEqual(example.rows.map(r=>r.impact),['-0.0141','0.0087','0.0581'])
assert.equal((await pairCheck(null,broken,broken)).status,401)
assert.equal((await pairCheck(owner,broken,broken,broken)).status,400)
assert.equal((await pairCheck(owner,broken)).status,400)
assert.equal((await pairCheck(owner,broken,broken)).status,422)
if(process.env.FILINGS_EXTRA){
  const original=name=>readFile(process.env.FILINGS_EXTRA+'/'+name+'.pdf')
  const [previous,current,foreign]=await Promise.all(['603288-2024','603288-2025','600887-2025'].map(original))
  assert.equal((await pairCheck(owner,previous,foreign)).status,422)
  assert.equal((await pairCheck(owner,current,current)).status,422)
  for(const order of [[current,previous],[previous,current]]) {
    const res=await pairCheck(owner,...order)
    assert.equal(res.status,200)
    const {data}=await res.json()
    assert.deepEqual(data.rows,example.rows)
    for(const period of ['current','previous']) {
      assert.deepEqual(data[period],{...example[period],url:''})
    }
  }
  console.log('两期对照通过，原件正反顺序与公开摘录相符，匿名、缺件、同年和跨公司均已拒绝。')
}
for(const n of notices) {
  const {live,task,trace} = await run(owner,request(n.ticker,n.year,n.published),n.year===2025)
  assert.equal(trace.status,'COMPLETED')
  assert.equal(live.reviewStatus,'PASS')
  assert.equal(live.compliance.status,'PASS')
  assert.equal(live.evaluation.status,'PASS')
  assert.ok(live.reportId)
  assert.equal(live.evidence.length,12)
  assert.equal(live.metrics.length,8)
  assert.match(live.finalReport,/仅作研究辅助，不构成投资建议/)
  assert.ok(live.finalReport.includes(n.company + ' · '+n.year+' 年报对照'))
  const replay = await json('/stock-reports/'+task+'/replay',owner)
  assert.equal(replay.evidenceJson.length,12)
  // 独立页使用关系表回放，证据顺序、期间与页码要和实时投影逐项一致。
  replay.evidenceJson.map(row => JSON.parse(row)).forEach((item,index) => {
    const source = live.evidence[index]
    for(const field of ['metricName','reportPeriod','sourceName','pageNumber','url','excerpt']) {
      assert.equal(item[field],source[field], 'E'+(index+1)+' '+field)
    }
    assert.ok(Number.isInteger(item.pageNumber) && item.url.endsWith('#page='+item.pageNumber))
    assert.equal(item.asOf,n.published+'T00:00:00')
  })
  assert.equal(JSON.parse(replay.snapshotJson).reportPeriod,n.year+'1231')
  const reviewPath = '/research-runs/'+task+'/check-draft'
  const copy = {markdown:live.finalReport}
  const valid = await json(reviewPath,owner,copy)
  assert.ok(valid.checked>=30)
  assert.deepEqual(valid.issues,[])
  const swapped = live.finalReport.replace(/(\| 营业收入 \| )([^|]+) \| ([^|]+) \|/, '$1$3 | $2 |')
  assert.notEqual(swapped,live.finalReport)
  const invalid = await json(reviewPath,owner,{markdown:swapped})
  assert.equal(invalid.issues.length,1)
  assert.equal(invalid.issues[0].code,'FILING_VALUE')
  assert.equal(invalid.issues[0].expected,live.finalReport.split('\n')[invalid.issues[0].line-1])
  const wrongRef = await json(reviewPath,owner,{markdown:live.finalReport.replace('[E3][E4]','[E3][E6]')})
  assert.equal(wrongRef.issues[0].code,'FILING_CITATION')
  assert.equal((await call(reviewPath,other,copy)).status,404)
  assert.equal((await call(reviewPath,null,copy)).status,401)
  assert.equal((await call(reviewPath,owner,{markdown:'a\n'.repeat(502)})).status,400)
  const report = '/reports/'+live.reportId
  assert.equal((await json(report,owner)).content,live.finalReport)
  for (const path of [report,'/stock-reports/'+task+'/replay','/research-runs/'+task+'/trace',report+'/export?format=pdf']) {
    const blocked = await call(path,other)
    assert.ok([403,404].includes(blocked.status),path+' 租户隔离：'+blocked.status)
  }
  if (n.ticker==='000333' && n.year===2025) {
    for (const format of ['md','pdf','docx']) {
      const res = await call(report+'/export?format='+format,owner)
      assert.equal(res.status,200,format+' 导出失败')
      const content = Buffer.from(await res.arrayBuffer())
      assert.ok(content.length>1000)
      if (format==='md') assert.equal(content.toString(),live.finalReport)
      if (format==='pdf') assert.equal(content.subarray(0,4).toString(),'%PDF')
      if (format==='docx') assert.equal(content.subarray(0,2).toString(),'PK')
      if (out) {
        await mkdir(out,{recursive:true})
        await writeFile(out+'/annual-review.'+format, content)
      }
    }
    const feedbackPath='/stock-reports/'+task+'/feedback'
    const feedback={feedback_type:'引用错',detail:'自动化回放测试样本'}
    assert.equal((await call(feedbackPath,other,feedback)).status,404)
    await json(feedbackPath,owner,feedback)
    const favorite=await json(report+'/favorite?favorite=true',owner,{})
    assert.equal(favorite.favorite,true)
  }
  console.log(n.ticker,n.year,trace.status,trace.events.length+' 个事件',live.evidence.length+' 条证据',live.metrics.length+' 项指标')
}
for (const n of notices) {
  const payload=request(n.ticker,n.year,n.published)
  payload.research_question='拆解归母净利润的变动，分别计算收入与净利率的贡献。改变替换顺序，结果有何差异？'
  const {live,task,trace}=await run(owner,payload,false)
  assert.equal(trace.status,'COMPLETED',live.stopReason)
  assert.equal(live.reviewStatus,'PASS')
  assert.equal(live.compliance.status,'PASS')
  assert.equal(live.evaluation.status,'PASS')
  assert.ok(live.reportId)
  assert.equal(live.metrics.length,13)
  assert.ok(JSON.stringify(trace.toolCalls).includes('decompose_profit_change'))
  assert.ok(!JSON.stringify(trace.toolCalls).includes('calculate_financial_metrics'))
  const {profitBridge:b}=await json('/filings/verify',null,{ticker:n.ticker,year:n.year,asOfDate:n.published,text:''})
  assert.ok(live.finalReport.includes('| 先换收入 | '+b.incomeFirst.incomeEffect+' 亿元 | '+b.incomeFirst.marginEffect+' 亿元'))
  assert.ok(live.finalReport.includes('| 先换利润率 | '+b.marginFirst.incomeEffect+' 亿元 | '+b.marginFirst.marginEffect+' 亿元'))
  assert.ok(live.finalReport.includes('归母净利润变动额为 '+b.difference+' 亿元'))
  const review='/research-runs/'+task+'/check-draft'
  assert.deepEqual((await json(review,owner,{markdown:live.finalReport})).issues,[])
  assert.ok((await json(review,owner,{markdown:live.finalReport.replace('| 先换收入 |','| 先换利润率 |')})).issues.length>0)
  console.log(n.ticker,n.year,'拆解报告',live.metrics.length+' 项指标',b.difference+' 亿元')
}
const early = await run(owner,request('600519',2025,'2026-04-16'),false)
assert.equal(early.trace.status,'INSUFFICIENT_EVIDENCE')
assert.equal(early.live.reportId,null)
assert.equal(early.live.finalReport,'')
assert.equal((await call('/research-runs/'+early.task+'/check-draft',owner,{markdown:'未出具报告'})).status,404)
await json('/stock-reports/'+early.task+'/feedback',owner,{feedback_type:'证据不足'})
assert.equal((await json('/reports',other)).length,0)
console.log('通过披露日拦截、断线续传、事件重放、报告归属、三种导出、收藏和反馈检查。')
