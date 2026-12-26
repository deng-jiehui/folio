// 只测试 go test 事件的分类和报告脱敏。验收记录由真实隔离实例另行生成。
import test from 'node:test'
import assert from 'node:assert/strict'
import {summarize, requireIntegration} from './go-report.mjs'

const event=(Action,Test,Package='folio/internal/post',other={})=>JSON.stringify({Action,Test,Package,...other})
const input=(...events)=>events.join('\r\n')+'\r\n'

test('不保存日志、文件位置和动态子用例名，区分无测试文件的包',()=>{
  const data=input(
    event('start'),event('run','TestPrivateObjects'),
    event('output','TestPrivateObjects',undefined,{Output:'本行不应出现在验收文件中'}),
    event('run','TestPrivateObjects/业务测试名'),
    event('pass','TestPrivateObjects/业务测试名'),
    event('pass','TestPrivateObjects',undefined,{Elapsed:0.27}),
    event('pass'),event('start',undefined,'folio/cmd/api'),event('skip',undefined,'folio/cmd/api'),
  )
  const res=summarize(data)
  assert.doesNotMatch(JSON.stringify(res),/业务测试名|本行不应|Output/)
  assert.equal(res.packages.length,2)
  assert.equal(res.blank,1)
  assert.equal(res.tests.pass,1)
  assert.equal(res.subtests.pass,1)
  assert.equal(res.packages.find(p=>p.name.endsWith('/post')).tests[0].seconds,0.27)
  assert.throws(()=>requireIntegration(res))
})

test('有用例跳过时不得当作全量通过',()=>{
  const data=input(
    event('start'),event('run','TestPrivateObjects'),event('skip','TestPrivateObjects'),event('pass'),
  )
  const res=summarize(data)
  assert.equal(res.tests.skip,1)
  assert.equal(res.tests.pass,0)
  assert.equal(res.blank,0)
  assert.throws(()=>requireIntegration(res))
})

test('拒绝无结果、截断、缺开始、重复执行和异常文本',()=>{
  const begin=event('start'),run=event('run','TestPrivateObjects')
  const done=event('pass','TestPrivateObjects'),end=event('pass')
  for(const text of ['',input(begin,run),input(begin,done,end),input(begin,run,end),
    input(begin,run,done,run,done,end),input(begin,run,done,end,begin),input('尚未完成的测试')]){
    assert.throws(()=>summarize(text))
  }
})
