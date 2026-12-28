// 与历史模型的具体表现解耦，校验统计边界、批次来源和降级记录。
import assert from 'node:assert/strict'
import test from 'node:test'
import {describeRun, verifyBuild, degradations} from './summary.mjs'
import {fixture} from './batch.fixture.mjs'

const {report:run,read,cases}=fixture()

test('组间取最差一组，关闭组只参与列表与命中比较',()=>{
  const sample=describeRun(run)
  assert.deepEqual(sample.peak,[21,150,720])
  assert.deepEqual(sample.low,[[80,80],[80,80],[90,90],[20,20]])
  assert.equal(sample.ok,16)
  assert.equal(sample.answered,960)
  assert.equal(sample.refused,240)
  assert.equal(sample.enabled,1200)
  assert.deepEqual(sample.missed,[])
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
  const app={sha256:'d'.repeat(64)}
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

test('将检索降级与请求失败分开，保留题号与计时',()=>{
  const copy=structuredClone(run)
  const items=degradations('mock',copy,read)
  assert.deepEqual(items,[{
    group:'unit-rerank-5-warm',slot:15,id:cases[0].id,rank:'rerank_timeout',
    rerankMS:12,code:'ok',modelCalls:1,elapsed:720,ok:true,
  }])
  copy.totals.rankingFallbacks=0
  assert.throws(()=>degradations('mock',copy,read))
})
