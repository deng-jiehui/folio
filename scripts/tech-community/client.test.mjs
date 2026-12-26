import { test } from 'node:test'
import assert from 'node:assert/strict'
import {account} from './client.mjs'

test('本地演练账号显式返回注册标识，避免误授权',async t=>{
  t.mock.method(globalThis,'fetch',async (_url,init)=>{
    const {account:address}=JSON.parse(init.body)
    assert.equal(address,'drill-lab0000000001@example.test')
    return Response.json({user:{id:17},tokens:{}})
  })
  const actor=await account('drill-lab0000000001',null,'仅测试')
  assert.equal(actor.account,'drill-lab0000000001@example.test')
  assert.equal(actor.id,17)
})

test('演示和评测输出默认在临时目录，交付证据须显式指定',async()=>{
  const {evidencePath}=await import('./client.mjs')
  assert.equal(evidencePath('demo','xnsfinal',''),'tmp/xnsfinal/evidence')
  assert.equal(evidencePath('demo','',''),'tmp/evidence')
  assert.equal(evidencePath('evaluation','xnseval2',''),'tmp/evaluation-results')
  assert.equal(evidencePath('demo','xnsdemo','tmp/trial'),'tmp/trial')
  assert.throws(()=>evidencePath('demo','../docs',''))
})

test('演示记录不能覆盖下次启动所需的帖子编号',async()=>{
  const {evidencePath}=await import('./client.mjs')
  assert.throws(()=>evidencePath('demo','xnsfinal','tmp/xnsfinal'))
  assert.throws(()=>evidencePath('demo','xnsfinal','tmp/xnsfinal/./'))
})

test('演练账号只在下架时获权，审核失败也立即撤销', async()=>{
  const {withLabModerator}=await import('./client.mjs')
  const statements=[]
  const sql=text=>{statements.push(text.split(' ')[0]); return '1'}
  const actor={id:42,account:'drill-lab0000000001@example.test'}
  await assert.rejects(withLabModerator(sql,actor,async()=>{throw Error('测试异常')}),/测试异常/)
  assert.deepEqual(statements,['INSERT','DELETE'])
  await assert.rejects(withLabModerator(sql,{...actor,account:'member@example.test'},async()=>{}))
  assert.equal(statements.length,2)
})
