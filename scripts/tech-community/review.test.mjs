import assert from 'node:assert/strict'
import {test} from 'node:test'
import {readFileSync} from 'node:fs'
import {reviewBatch,serializeReview} from './review.mjs'

test('复核页对照原句而非复述，展示失分和版本，剔除本机状态',()=>{
  const batch=reviewBatch('wording','h01','v2','新问题修订前')
  assert.equal(batch.rows.length,100)
  assert.equal(batch.groups.length,16)
  const partial=batch.rows.find(r=>r.id==='G09')
  assert.equal(partial.want.length,1)
  assert.equal(partial.want[0].anchor,'L3')
  assert.equal(partial.want[0].revision,1)
  assert.equal(partial.runs[4].paragraphs.length,2)
  assert.equal(partial.runs[4].complete,false)
  assert.equal(Object.keys(batch.posts).length,90)
  for(const p of partial.runs[4].paragraphs){
    const source=batch.posts[p.key]
    assert.equal(source.body.split('\n')[Number(p.anchor.slice(1))-1],p.text)
    assert.equal(source.revision,p.revision)
    assert.ok(source.title&&source.id)
  }
  assert.equal(partial.runs[4].durations.calls,1)
  assert.equal(partial.runs[0].durations.calls,0)
  assert.ok(partial.runs[4].durations.verify>=0)
  assert.equal(batch.rows.find(r=>r.id==='C20').runs[4].complete,false)
  assert.equal(batch.rows.find(r=>r.id==='L01').good,12)
  assert.doesNotMatch(JSON.stringify(batch),/access_token|password_hash|X-Amz-|private\.pem/i)
  assert.throws(()=>reviewBatch('wording','h01','v1','不符的题集'))
})

test('原文中包含结束标签也无法改变独立复核页的结构',()=>{
  const obj={quote:'</script><img src="https://example.test">',question:'<script>hello</script>'}
  assert.doesNotMatch(serializeReview(obj),/</)
  assert.deepEqual(JSON.parse(serializeReview(obj)),obj)
  const body=readFileSync(new URL('review.html',import.meta.url),'utf8')
  assert.doesNotMatch(body,/\.innerHTML|document\.write\(|\beval\(/)
})

test('方案对比沿用归档报告的分位数、样本数和实际判定',()=>{
  const batch=reviewBatch('holdout','u01','v4','第四套初次')
  const report=JSON.parse(readFileSync('docs/tech-community/evidence/holdout/u01-report.json'))
  assert.equal(batch.groups.length,16)
  for(const [i,group] of batch.groups.entries()){
    const sample=report.batches[i]
    assert.equal(group.id,sample.id)
    assert.deepEqual(group.metrics,sample.metrics)
    assert.deepEqual(group.stats,sample.stats)
  }
  assert.equal(batch.groups[0].stats.first.n,0)
  assert.equal(batch.groups[4].stats.refused,18)
  assert.equal(batch.groups[4].metrics.pass,false)
  assert.deepEqual(batch.scores,report.scores)
})

test('第五套复核提示绑定原题摘要，不进入评分与技术帖',()=>{
  const b=reviewBatch('fresh','x01','v5','新题首测')
  assert(b.rows.every(r=>typeof r.check==='string'&&r.check.length>7))
  assert.equal(new Set(b.rows.map(r=>r.check)).size,100)
  assert.match(b.rows.find(r=>r.id==='RT16').check,/Header\.Set/)
  assert.equal(b.rows.find(r=>r.id==='RT16').runs[8].complete,false)
  assert.equal(b.posts.RT16.check,undefined)
  assert.equal(reviewBatch('holdout','u01','v4','另一个题集').rows[0].check,undefined)
})

test('离线对照页保留 C20 这次检索回退和服务总耗时',()=>{
  const b=reviewBatch('evaluation3','b03','v1','复跑')
  const r=b.rows.find(row=>row.id==='C20').runs[14]
  assert.equal(r.complete,true)
  assert.equal(r.code,'insufficient')
  assert.equal(r.durations.ranking,'rerank_timeout')
  assert.equal(r.durations.rerank,67.892)
  assert.equal(r.durations.total,197.237)
  assert.equal(r.durations.calls,0)
  assert.equal(r.first,null)
})
