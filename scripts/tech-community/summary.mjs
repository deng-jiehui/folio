// 汇总同一应用版本的浏览器试验。逐题行与报告的一致性另由 verify-runs.mjs 校验。
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {resolve} from 'node:path'
import {fileURLToPath} from 'node:url'
import {verifyAPI} from './verify-runs.mjs'
import {metrics} from './statistics.mjs'

const root='docs/tech-community/'
const methods={off:'关闭',keyword:'关键词',hybrid:'混合',rerank:'重排'}
const speed=['list','first','complete']
const measures=[
  ['hit5','answerable',90],['correct','answerable',85],
  ['supported','judgments',95],['refused','negative',95],
]
const sum=(all,field)=>all.reduce((n,r)=>n+r[field],0)
const fraction=([n,d])=>d?n/d:0
const worst=pairs=>pairs.reduce((a,b)=>fraction(a)<=fraction(b)?a:b)
const format=([n,d])=>n+'/'+d
const percent=pair=>(fraction(pair)*100).toFixed(2)+'%'
const cell=t=>t.n?t.p50.toFixed(1)+' / '+t.p95.toFixed(1):'—'

export function verifyBuild(run,proof,app){
  assert.match(app.sha256,/^[0-9a-f]{64}$/)
  assert.equal(proof.application,app.sha256)
  for(const key of ['api','webIndex'])assert.match(proof[key],/^[0-9a-f]{64}$/)
  for(const row of run.batches){
    for(const key of ['api','webIndex','browser','viewport']){
      assert.deepEqual(row[key],proof[key],row.id+' 的 '+key+' 不相符')
    }
  }
}

export function describeRun(run){
  const {batches,totals,label}=run
  const groups=new Set()
  for(const method of Object.keys(methods)){
    for(const n of [1,5])for(const phase of ['cold','warm'])groups.add([method,n,phase].join('-'))
  }
  for(const row of batches){
    const id=[row.method,row.concurrency,row.phase].join('-')
    assert(groups.delete(id),'未知或重复的条件 '+id)
    assert.equal(row.id,label+'-'+id)
    assert.equal(row.digest,run.digest)
    assert.equal(row.stats.n,100)
    assert.equal(row.stats.answerable,80)
    assert.equal(row.stats.negative,20)
    assert.deepEqual(row.metrics,metrics(row.stats,row.method!=='off'))
  }
  assert.equal(groups.size,0)
  const all=batches.map(b=>b.stats)
  for(const [key,value] of Object.entries(totals))assert.equal(value,sum(all,key),key)
  const enabled=batches.filter(b=>b.method!=='off')
  const on=enabled.map(b=>b.stats)
  const ok=batches.filter(b=>b.metrics.pass).length
  assert.equal(run.passed,ok===batches.length)
  return {
    ok,enabled:sum(on,'n'),answered:sum(on.map(s=>s.complete),'n'),
    refused:sum(on.map(s=>s.rejected),'n'),empty:sum(all.map(s=>s.emptyList),'n'),
    peak:speed.map(k=>Math.max(...all.filter(s=>s[k].n).map(s=>s[k].p95))),
    low:measures.map(([n,d],i)=>worst((i?on:all).map(s=>[s[n],s[d]]))),
    missed:[...new Set(enabled.flatMap(b=>b.missed.map(m=>m.id)))].sort(),
  }
}

// 检索降级可能发生在正常结束的请求内，不能用 HTTP 成败或生成超时计数代替。
export function degradations(folder,run,read=readFileSync){
  const result=[]
  for(const [slot,b] of run.batches.entries()){
    const path=root+'evidence/'+folder+'/'+b.id+'.jsonl'
    const rows=read(path,'utf8').trim().split(/\r?\n/).map(s=>JSON.parse(s))
    const marked=rows.filter(r=>r.timings?.ranking_fallback)
    assert.equal(marked.length,b.stats.rankingFallbacks)
    for(const r of marked){
      result.push({
        group:b.id,slot,id:r.id,rank:r.timings.ranking_fallback,
        rerankMS:r.timings.rerank_ms,code:r.code,modelCalls:r.timings.model_calls,
        elapsed:r.completeMS,ok:r.grade.correct||r.grade.refused,
      })
    }
  }
  assert.equal(result.length,run.totals.rankingFallbacks)
  return result
}

// 不再依赖已经退役的本机生成批次。新实测统一核对 API 逐题凭据。
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))verifyAPI()
