// 使用真实留档测试汇总，不另外制作结果数据。
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import test from 'node:test'
import {describeRun, verifyBuild} from './summary.mjs'

const read=path=>JSON.parse(readFileSync('docs/tech-community/evidence/'+path,'utf8'))
const run=read('fresh/x01-report.json')

test('组间只取最差一组，关闭组参加列表和命中比较，忽略空的生成项',()=>{
  const sample=describeRun(run)
  assert.deepEqual(sample.peak,[203,479.8,479.8])
  assert.deepEqual(sample.low,[[80,80],[76,80],[86,87],[20,20]])
  assert.equal(sample.ok,16)
  assert.equal(sample.answered,960)
  assert.equal(sample.refused,240)
  assert.equal(sample.enabled,1200)
  assert.deepEqual(sample.missed,['RT10','RT16','SC05','UX05'])
  assert.equal(describeRun(read('holdout/u01-report.json')).ok,4)
})

test('汇总拒绝漏组、重组、题集错配及不一致的计数',()=>{
  for(const change of [
    r=>r.batches.pop(),
    r=>r.batches[1]=r.batches[0],
    r=>r.batches[0].digest='bad',
    r=>r.totals.n++,
    r=>r.batches[4].stats.correct++,
  ]){
    const copy=structuredClone(run)
    change(copy)
    assert.throws(()=>describeRun(copy))
  }
})

test('核对每组应用、浏览器、API 和前端摘要',()=>{
  const app=read('checks/fresh-x01-version.json')
  const {api,webIndex,browser,viewport}=run.batches[0]
  const proof={application:app.sha256,api,webIndex,browser,viewport}
  verifyBuild(run,proof,app)
  assert.throws(()=>verifyBuild(run,{...proof,application:'bad'},app))
  for(const attr of ['api','webIndex','browser','viewport']){
    const copy=structuredClone(run)
    copy.batches.at(-1)[attr]=null
    assert.throws(()=>verifyBuild(copy,proof,app))
  }
})

test('将真实重排超时和请求失败分开，保留题号、口径和原始耗时',async()=>{
  const {degradations}=await import('./summary.mjs')
  const run=read('evaluation3/b03-report.json')
  const items=degradations('evaluation3',run)
  assert.deepEqual(items,[{
    group:'b03-rerank-5-cold',slot:14,id:'C20',rank:'rerank_timeout',
    rerankMS:67.892,code:'insufficient',modelCalls:0,elapsed:219.2,ok:true,
  }])
  assert.equal(run.totals.errors,0)
  assert.equal(degradations('fresh2',read('fresh2/x02-report.json')).length,0)
  run.totals.rankingFallbacks=0
  assert.throws(()=>degradations('evaluation3',run))
})
