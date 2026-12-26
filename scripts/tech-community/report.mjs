// 离线复算全部分组和逐题结果，无需启动依赖或任何模型。
import {readFileSync} from 'node:fs'
import {createHash} from 'node:crypto'
import assert from 'node:assert/strict'
import {corpusFile} from './corpus.mjs'
import {judge,summary} from './judge.mjs'
import {verifyCoverage,metrics,rankStats} from './statistics.mjs'
import {reportFile} from './report-file.mjs'

const dir=process.env.XNS_EVIDENCE||'docs/tech-community/evidence/evaluation'
const label=process.argv[2]||'b01'
const verify=process.argv[3]==='--check'
assert.ok(!process.argv[3]||verify,'只接受 --check 选项')
const save=(path,data)=>reportFile(path,data,verify)
assert.match(label,/^[a-zA-Z0-9_-]+$/)
const raw=readFileSync(corpusFile())
const digest=createHash('sha256').update(raw).digest('hex')
const {cases}=JSON.parse(raw)
const read=path=>readFileSync(dir+'/'+path,'utf8')
const lines=path=>read(path).split(/\r?\n/).filter(Boolean).map(l=>JSON.parse(l))
const bindings=JSON.parse(read('bindings.json'))
assert.equal(digest,bindings.sha256)
const csv=(path,rows)=>{
  // 列中不放任意原文，避免电子表格解释命令或混淆数据类型。
  const cell=v=>'"'+String(v??'').replaceAll('"','""')+'"'
  save(dir+'/'+label+'-'+path+'.csv','\uFEFF'+rows.map(r=>r.map(cell).join(',')).join('\r\n')+'\r\n')
}
const batches=[],scores=[],versions=new Set()
const itemRows=[['方案','并发','页面','题号','应答','实际','前五命中','结论完整','有据判断','判断数','正确拒答','回答字数','列表可见毫秒','首段可见毫秒','结束毫秒','服务端检索','重排','主库与原文核验','模型阶段','传输与排队差额','输入令牌','输出令牌','复用候选','补检','向量','检索回退','模型回退','错误']]
const statsRows=[['方案','并发','页面','总数','有列表','空列表','首段样本','前五命中','完整正确','有据判断','判断总数','正确拒答','失败','列表失败','超时','模型回退','检索回退','最长字数','输入令牌','输出令牌','检测通过',
  ...['列表','首段','完整','拒答','空列表','检索','核验','模型','传输差额','重排','服务端总计'].flatMap(k=>[k+'P50',k+'P95'])]]
const methods=['off','keyword','hybrid','rerank']
for(const method of methods)for(const concurrency of [1,5])for(const phase of ['cold','warm']){
  const id=[label,method,concurrency,phase].join('-')
  const rows=lines(id+'.jsonl')
  const meta=JSON.parse(read(id+'.json'))
  verifyCoverage(cases,rows)
  assert.equal(meta.digest,digest)
  assert.equal(meta.method,method)
  assert.equal(meta.concurrency,concurrency)
  assert.equal(meta.phase,phase)
  versions.add([meta.webIndex,meta.api,meta.browser].join('/'))
  const missed=[]
  for(const r of rows){
    const sample=cases.find(c=>c.id===r.id)
    assert.equal(r.expected,sample.expected)
    const g=judge(sample,r,bindings.posts)
    assert.deepEqual(g,r.grade,'原记录与离线复评不一致 '+r.id)
    if(method!=='off'&&(!g.correct&&!g.refused||r.error||r.listError))missed.push({id:r.id,code:r.code,reason:g.reasons})
    const t=r.timings||{}
    const enabled=method!=='off'
    itemRows.push([method,concurrency,phase,r.id,r.expected,r.code,g.hit5,enabled?g.correct:'',g.supported,g.claims,enabled?g.refused:'',g.length,r.listMS,r.firstMS,r.completeMS,t.retrieval_ms,t.rerank_ms,t.verification_ms,t.model_ms,r.transportMS,t.prompt_tokens,t.completion_tokens,t.shared_candidates,t.searches>1,t.vector,t.ranking_fallback,t.fallback,r.error])
  }
  const s=summary(rows)
  assert.deepEqual(s,meta.stats,'逐题重算与原始汇总不一致 '+id)
  const m=metrics(s,method!=='off')
  statsRows.push([method,concurrency,phase,s.n,s.list.n,s.emptyList.n,s.first.n,s.hit5,method==='off'?'':s.correct,s.supported,s.judgments,method==='off'?'':s.refused,s.errors,s.listErrors,s.timeouts,s.fallbacks,s.rankingFallbacks,s.longest,s.inputTokens,s.outputTokens,m.pass,
    ...[s.list,s.first,s.complete,s.rejected,s.emptyList,s.retrieve,s.verify,s.inference,s.transport,s.rerank,s.total].flatMap(d=>[d.p50,d.p95])])
  batches.push({id,...meta,metrics:m,missed})
  console.log(id,[s.list.p95,s.first.p95,s.complete.p95].join('/'),m.pass?'通过':'需复查',missed.map(i=>i.id).join(' '))
}
assert.equal(versions.size,1,'各批次浏览器或程序版本不一致')
const ranks=lines(label+'-rank.jsonl')
assert.equal(ranks.length,cases.length*3)
for(const method of methods.slice(1)){
  const values=rankStats(cases,bindings.posts,ranks.filter(r=>r.method===method))
  scores.push({method,...values})
  console.log(method,'首篇/前五/全证据',values.hit1,values.hit5,values.all5,'MRR',values.mrr.toFixed(4))
}
csv('items',itemRows)
csv('groups',statsRows)
const sum=key=>batches.reduce((a,b)=>a+b.stats[key],0)
const totals=Object.fromEntries(['n','errors','listErrors','modelCalls','timeouts','fallbacks','vectors','shared','supplements','inputTokens','outputTokens','rankingFallbacks'].map(k=>[k,sum(k)]))
const passed=batches.every(b=>b.metrics.pass)
save(dir+'/'+label+'-report.json',{label,digest,totals,passed,batches,scores})
console.log('共',totals.n,'次，浏览器各组目标达标',passed,'。质量仅为程序初评。')
if(!passed)process.exitCode=2
