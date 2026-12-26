// 离线复核用。排名与最终回答分开统计，数值保留原始精度，报告才四舍五入。
import assert from 'node:assert/strict'
import {quantile} from './client.mjs'

export function verifyCoverage(questions,rows) {
  const ids=list=>list.map(r=>r.id).sort()
  assert.deepEqual(ids(rows),ids(questions),'批次缺题、重复或包含未知样本')
}
function distribution(values){
  const a=values.filter(v=>Number.isFinite(v))
  return {n:a.length,p50:quantile(a,.5),p95:quantile(a,.95)}
}
export function rankStats(questions,bindings,rows){
  verifyCoverage(questions,rows)
  const ids=new Map(bindings.map(p=>[p.key,p.id]))
  const pos=questions.filter(c=>c.expected==='ok')
  let hit1=0,hit5=0,all5=0,sum=0,selectedAll=0
  for(const sample of pos){
    const row=rows.find(r=>r.id===sample.id)
    const keys=sample.claims.map(c=>ids.get(c.post))
    assert(keys.every(Boolean),'标注来源未绑定')
    const top=row.top||[]
    const first=top.findIndex(key=>keys.includes(key))
    hit1+=Number(first===0)
    hit5+=Number(first>=0&&first<5)
    all5+=Number(keys.every(k=>top.slice(0,5).includes(k)))
    selectedAll+=Number(keys.every(k=>row.selected?.includes(k)))
    if(first>=0)sum+=1/(first+1)
  }
  return {n:rows.length,answerable:pos.length,hit1,hit5,all5,selectedAll,mrr:sum/pos.length,
    candidates:distribution(rows.map(r=>r.candidateMS)),total:distribution(rows.map(r=>r.totalMS)),
    vectors:rows.filter(r=>r.vector).length,fallbacks:rows.filter(r=>r.fallback).length}
}
const ratio=(n,d)=>d>0?n/d:null
export function metrics(s,enabled) {
  const coverage=s.list.n+s.emptyList.n===s.n&&s.list.n>0
  const listOK=coverage&&!s.errors&&!s.listErrors&&s.list.p95!=null&&s.list.p95<=500
  const hit5=ratio(s.hit5,s.answerable)
  const correct=enabled?ratio(s.correct,s.answerable):null
  const support=enabled?ratio(s.supported,s.judgments):null
  const refuse=enabled?ratio(s.refused,s.negative):null
  const ok=s.n-s.refusedTotal-s.errors
  const speed=enabled?s.first.n===ok&&s.complete.n===ok&&ok>0&&s.first.p95!=null&&s.complete.p95!=null&&s.first.p95<=3000&&s.complete.p95<=10000:null
  return {hit5,correct,support,refuse,speed,listOK,pass:listOK&&hit5>=.9&&(!enabled||speed&&correct>=.85&&support>=.95&&refuse>=.95&&s.longest<=300)}
}

// 离线复算时对照发布清单。比较题集备案值，避免混入别的评测库的快照。
export function verifySeed(corpus,bindings,seed,digest){
  assert.equal(bindings.sha256,digest)
  assert.equal(seed.digest,digest)
  const n=corpus.posts.length
  assert.equal(n,90)
  assert.deepEqual([seed.indexed,seed.embedded,seed.bound],[n,n,n])
  assert.equal(bindings.posts.length,n)
  const expected=new Map(corpus.posts.map(p=>[p.key,p.title]))
  const ids=new Set()
  for(const p of bindings.posts){
    assert.ok(p.id&&!ids.has(p.id),'帖子编号缺失或重复')
    ids.add(p.id)
    assert.ok(Number.isSafeInteger(p.revision)&&p.revision>0,'无发布版本')
    assert.equal(expected.get(p.key),p.title)
    assert.ok(expected.delete(p.key),'重复或未知的帖子标记')
  }
  assert.equal(expected.size,0)
}

// 历史故障样本在跳转前结束。新增的实测批次还要求从帖子返回且没有重发。
export function verifyFaults(checks,requireReturn){
  assert.equal(checks.length,2)
  const [timeout,off]=checks
  assert.equal(timeout.timings?.fallback,'model_timeout')
  assert.equal(timeout.answerMode,'extract')
  assert.equal(timeout.timings?.model_calls,1)
  assert.equal(timeout.code,'ok')
  assert.equal(off.code,'disabled')
  assert.equal(off.timings?.model_calls,0)
  assert.equal(off.timings?.searches,0)
  assert.deepEqual(off.pagination,{first:20,second:40,requestsForSecondPage:0})
  for(const row of checks){
    assert.ok(row.visiblePosts>0)
    assert.equal(row.requests,1)
    const back=row.afterReturn
    if(!requireReturn&&!back)continue
    assert.ok(back,'缺少从原文返回后的浏览器记录')
    assert.equal(back.repeated,0)
    assert.equal(back.code,row.code)
    assert.ok(Number.isSafeInteger(back.count))
    if(row===off){
      assert.match(back.prompt,/社区解答已关闭/)
      assert.equal(back.count,0)
    }else{
      assert.match(back.prompt,/已核验原文/)
      assert.ok(back.count>0)
    }
  }
}
