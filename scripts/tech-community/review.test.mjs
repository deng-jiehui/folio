import assert from 'node:assert/strict'
import {test} from 'node:test'
import {readFileSync} from 'node:fs'
import {reviewBatch,serializeReview} from './review.mjs'

import {fixture} from './batch.fixture.mjs'
const {report,read}=fixture()
const batch=reviewBatch('mock','unit','v5','内存样本',read)

test('复核页逐条对照带版本原句，不输出本机状态',()=>{
  assert.equal(batch.rows.length,100)
  assert.equal(batch.groups.length,16)
  assert.equal(Object.keys(batch.posts).length,90)
  for(const item of batch.rows){
    assert.equal(item.good,12)
    const run=item.runs[4]
    assert.equal(run.paragraphs.length,item.want.length)
    assert.equal(run.complete,true)
    for(const p of run.paragraphs){
      const source=batch.posts[p.key]
      assert.equal(source.body.split('\n')[Number(p.anchor.slice(1))-1],p.text)
      assert.equal(source.revision,p.revision)
      assert.ok(source.title&&source.id)
    }
    assert.equal(run.durations.calls,+!!item.want.length)
    assert.equal(item.runs[0].durations.calls,0)
    assert.ok(run.durations.verify>=0)
  }
  assert.doesNotMatch(JSON.stringify(batch),/access_token|password_hash|X-Amz-|private\.pem/i)
  assert.throws(()=>reviewBatch('mock','unit','v1','不符的题集',read))
})

test('原文中包含结束标签也无法改变独立复核页的结构',()=>{
  const obj={quote:'</script><img src="https://example.test">',question:'<script>hello</script>'}
  assert.doesNotMatch(serializeReview(obj),/</)
  assert.deepEqual(JSON.parse(serializeReview(obj)),obj)
  const body=readFileSync(new URL('review.html',import.meta.url),'utf8')
  assert.doesNotMatch(body,/\.innerHTML|document\.write\(|\beval\(/)
})

test('方案对比沿用报告的分位数、样本数和判定',()=>{
  for(const [i,group] of batch.groups.entries()){
    const sample=report.batches[i]
    assert.equal(group.id,sample.id)
    assert.deepEqual(group.metrics,sample.metrics)
    assert.deepEqual(group.stats,sample.stats)
  }
  assert.equal(batch.groups[0].stats.first.n,0)
  assert.equal(batch.groups[4].stats.refused,20)
  assert.equal(batch.groups[4].metrics.pass,true)
  assert.deepEqual(batch.scores,report.scores)
})

test('复核提示绑定题库摘要，不进入技术帖与评分',()=>{
  assert(batch.rows.every(r=>typeof r.check==='string'&&r.check.length>7))
  assert.equal(new Set(batch.rows.map(r=>r.check)).size,100)
  assert.ok(Object.values(batch.posts).every(p=>p.check===undefined))
  assert.equal(reviewBatch('mock','unit','v4','另一题集',fixture('v4').read).rows[0].check,undefined)
})

test('离线页保留检索回退和服务总耗时',()=>{
  const r=batch.rows[0].runs[15]
  assert.equal(r.complete,true)
  assert.equal(r.durations.ranking,'rerank_timeout')
  assert.equal(r.durations.rerank,12)
  assert.equal(r.durations.total,700)
})
