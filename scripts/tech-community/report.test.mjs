import test from 'node:test'
import {fixture} from './batch.fixture.mjs'
import assert from 'node:assert/strict'
import {rankStats,verifyCoverage,metrics} from './statistics.mjs'
import {readFileSync} from 'node:fs'

const bindings=[{key:'first',id:'x'},{key:'second',id:'y'}]
const questions=[
  {id:'a',expected:'ok',claims:[{post:'first'},{post:'second'}]},
  {id:'b',expected:'ok',claims:[{post:'first'}]},
  {id:'c',expected:'insufficient',claims:[]},
]
test('前五至少命中一篇、所需全命中和平均倒数排名分别统计',()=>{
  const result=rankStats(questions,bindings,[{id:'a',top:['z','y']},{id:'b',top:['x']},{id:'c',top:[]}])
  assert.equal(result.hit1,1)
  assert.equal(result.hit5,2)
  assert.equal(result.all5,1)
  assert.equal(result.mrr,.75)
  assert.equal(result.answerable,2)
})
test('汇总不能跳过丢题或使用重复题补足样本',()=>{
  assert.throws(()=>verifyCoverage(questions,[{id:'a'},{id:'b'}]))
  assert.throws(()=>verifyCoverage(questions,[{id:'a'},{id:'b'},{id:'a'}]))
  verifyCoverage(questions,[{id:'b'},{id:'a'},{id:'c'}])
})
test('达标判定包含失败与缺失计时，禁止仅报告幸存样本',()=>{
  const sample=fixture().report.batches.at(-1).stats
  assert.equal(metrics(sample,true).pass,true)
  assert.equal(metrics({...sample,errors:1},true).pass,false)
  assert.equal(metrics({...sample,first:{n:2,p95:1}},true).pass,false)
  assert.equal(metrics({...sample,first:{n:0,p95:null}},true).pass,false)
  assert.equal(metrics({...sample,supported:4},true).pass,false)
  assert.equal(metrics({...sample,supported:0,judgments:0},false).support,null)
})

test('不同问法使用独立题集，不接受任意文件路径',async()=>{
  const {corpusFile}=await import('./corpus.mjs')
  assert.equal(corpusFile('v1'),'bench/community/corpus-v1.json')
  assert.equal(corpusFile('v2'),'bench/community/corpus-v2.json')
  assert.equal(corpusFile('v3'),'bench/community/corpus-v3.json')
  assert.equal(corpusFile('v4'),'bench/community/corpus-v4.json')
  assert.equal(corpusFile('v5'),'bench/community/corpus-v5.json')
  assert.throws(()=>corpusFile('v6'))
  assert.throws(()=>corpusFile('../unexpected'))
  const v1=JSON.parse(readFileSync(corpusFile('v1')))
  const v2=JSON.parse(readFileSync(corpusFile('v2')))
  assert.deepEqual(v1.posts,v2.posts)
  assert.equal(new Set([...v1.cases,...v2.cases].map(x=>x.question.trim())).size,200)
  for (const [i,c] of v2.cases.entries()){
    const previous=v1.cases[i]
    assert.equal(c.id,previous.id)
    assert.equal(c.expected,previous.expected)
    assert.deepEqual(c.claims,previous.claims)
    if (!c.claims.length)assert.ok(c.reason)
  }
})

test('复核停用和超时的返回路径时拒绝遗失提示、额外请求和错误段落',async()=>{
  const {verifyFaults}=await import('./statistics.mjs')
  const previous=[
    {code:'ok',answerMode:'extract',timings:{fallback:'model_timeout',model_calls:1},visiblePosts:20,requests:1},
    {code:'disabled',timings:{model_calls:0,searches:0},visiblePosts:20,requests:1,
      pagination:{first:20,second:40,requestsForSecondPage:0}},
  ]
  verifyFaults(previous,false)
  assert.throws(()=>verifyFaults(previous,true))
  const [timeout,off]=previous
  timeout.afterReturn={code:'ok',count:1,repeated:0,prompt:'已核验原文'}
  off.afterReturn={code:'disabled',count:0,repeated:0,prompt:'社区解答已关闭'}
  verifyFaults(previous,true)
  for(const [row,key,wrong] of [
    [off,'repeated',1],[timeout,'prompt',''],[off,'count',1],[timeout,'count',0],[off,'code','ok'],
  ]){
    const saved=row.afterReturn[key]
    row.afterReturn[key]=wrong
    assert.throws(()=>verifyFaults(previous,true))
    row.afterReturn[key]=saved
  }
})

test('检查题集、发布记录和索引数量一致性，拒绝复用帖子编号或漏向量',async()=>{
  const {verifySeed}=await import('./statistics.mjs')
  const read=file=>JSON.parse(readFileSync('docs/tech-community/evidence/holdout/'+file+'.json'))
  const seed=read('seed-check'),bindings=read('bindings')
  const corpus=JSON.parse(readFileSync('bench/community/corpus-v4.json'))
  verifySeed(corpus,bindings,seed,seed.digest)
  assert.throws(()=>verifySeed(corpus,bindings,{...seed,embedded:89},seed.digest))
  assert.throws(()=>verifySeed(corpus,bindings,seed,'wrong'))
  bindings.posts[1].id=bindings.posts[0].id
  assert.throws(()=>verifySeed(corpus,bindings,seed,seed.digest))
})
test('离线复核逐字节比对，任何模式都不覆盖旧报告',async()=>{
  const {reportFile}=await import('./report-file.mjs')
  const {mkdtempSync,existsSync}=await import('node:fs')
  const {tmpdir}=await import('node:os')
  const {join}=await import('node:path')
  const dir=mkdtempSync(join(tmpdir(),'xns-report-'))
  const file=join(dir,'sample.csv')
  assert.throws(()=>reportFile(file,'第一行\r\n',true))
  assert.equal(existsSync(file),false)
  reportFile(file,'第一行\r\n',false)
  reportFile(file,'第一行\r\n',true)
  reportFile(file,'第一行\r\n',false)
  assert.throws(()=>reportFile(file,'第一行\n',true))
  assert.throws(()=>reportFile(file,'改写',false))
  assert.equal(readFileSync(file,'utf8'),'第一行\r\n')
  const json=join(dir,'sample.json')
  reportFile(json,{a:1},false)
  assert.equal(readFileSync(json,'utf8'),'{\n  "a": 1\n}\n')
})

for (const version of [3,4,5]) test('第 '+version+' 套合成问题与此前题集和演示不重合，逐条核对行号和必需原文',async()=>{
  const {corpusFile}=await import('./corpus.mjs')
  const earlier=['v1','v2','v3','v4'].slice(0,version-1).map(v=>JSON.parse(readFileSync(corpusFile(v))))
  const demo=JSON.parse(readFileSync('scripts/tech-community/demo.json'))
  const {posts,cases}=JSON.parse(readFileSync(corpusFile('v'+version)))
  const seenQ=new Set([demo.question,...earlier.flatMap(d=>d.cases).map(c=>c.question)])
  const previous=[...demo.posts,...earlier.flatMap(d=>d.posts)]
  const byKey=new Map(posts.map(p=>[p.key,p]))
  assert.equal(byKey.size,90)
  assert.equal(posts.length,90)
  assert.equal(cases.length,100)
  assert.equal(new Set(cases.map(c=>c.id)).size,100)
  assert.equal(cases.filter(c=>c.claims.length===2).length,10)
  const seenAnswers=new Set(earlier.flatMap(d=>d.cases).flatMap(c=>c.claims.map(x=>x.answer)))
  for (const p of posts){
    assert.ok(!previous.some(x=>x.body===p.body||x.title===p.title))
    assert.equal(new URL(p.reference).protocol,'https:')
  }
  for (const topic of ['Linux','Git','Go','容器','数据库']){
    const part=cases.filter(c=>c.topic===topic)
    assert.equal(part.filter(c=>c.expected==='ok'&&c.claims.length).length,16)
    assert.equal(part.filter(c=>c.expected==='insufficient'&&c.reason&&!c.claims.length).length,4)
    assert.equal(part.filter(c=>c.claims.length===2).length,2)
  }
  for (const c of cases){
    assert.ok(!seenQ.has(c.question),c.id)
    seenQ.add(c.question)
    const used=new Set()
    for (const claim of c.claims){
      const post=byKey.get(claim.post)
      assert.ok(post&&!used.has(post.key),c.id)
      used.add(post.key)
      assert.match(claim.anchor,/^L[1-9][0-9]*$/)
      assert.equal(post.body.split('\n')[Number(claim.anchor.slice(1))-1],claim.answer)
      assert.ok(claim.must.length&&claim.must.every(w=>w&&claim.answer.includes(w)))
      assert.ok(!seenAnswers.has(claim.answer))
      seenAnswers.add(claim.answer)
    }
  }
})
