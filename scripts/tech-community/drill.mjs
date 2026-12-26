// 只给本脚本刚注册的隔离演示账号授予测试管理员身份。
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { randomUUID } from 'node:crypto'
import { setTimeout as wait } from 'node:timers/promises'
import assert from 'node:assert/strict'
import { account, base, call, demo, publish, save, waitForHits, withLabModerator } from './client.mjs'
const project=process.env.XNS_BASE_PROJECT||'xnsbaseline'
assert(/^xnsbaseline\d*$/.test(project))
const mysql=project+'-mysql-1'
const folder='tmp/'+project+'/'
const stage=process.argv[2]
const original=JSON.parse(readFileSync(process.argv[3]||'tmp/xnsbaseline/baseline.json'))
assert.equal(base,'http://127.0.0.1:28080')
function docker(...args){return execFileSync('docker',args,{encoding:'utf8'}).trim()}
assert.equal(docker('inspect','-f','{{ index .Config.Labels "com.docker.compose.project" }}',mysql),project)
assert.equal(docker('port',mysql,'3306'),'127.0.0.1:23306')
function sql(text){
  return execFileSync('docker',['exec','-i',mysql,'sh','-c','MYSQL_PWD=$MYSQL_PASSWORD mysql -N -B -ufolio --default-character-set=utf8mb4 folio'],{input:text,encoding:'utf8'}).trim()
}
function record(result){
  const out={stage,at:new Date().toISOString(),...result}
  save(folder+stage+'.json',out)
  console.log(out)
}
const initial=original.posts.map(p=>p.id)
const ready=await waitForHits(demo.question,initial)
async function answer(question){
  const stream=await call('/search/answer',{method:'POST',raw:true,data:{question}})
  const lines=(await stream.text()).split('\n').filter(x=>x.startsWith('data: ')).map(x=>JSON.parse(x.slice(6)))
  return {code:lines.at(-1).code,mode:lines.at(-1).mode,citations:lines.flatMap(x=>x.sources||[]).map(s=>s.post_id)}
}
if(stage==='backfill'){
  const result=await answer(demo.question)
  assert.deepEqual(result.citations,initial)
  record({ready,...result})
}else if(stage==='enqueue'){
  assert.equal(sql('SELECT COUNT(*) FROM posts'),'2')
  const key='Lab'+randomUUID().replaceAll('-','').slice(0,10)
  const person=await account('drill-'+key.toLowerCase(),'回放实验')
  assert.match(person.account,/^drill-lab[a-f0-9]{10}@example\.test$/)
  const token=person.token
  const published=[]
  for(let i=0;i<9;i++){
    published.push(await publish(token,{key:String(i),title:key+' 排队验证 '+i,body:key+' 记录批次 '+i+'，通过消息确认核对进度。',tags:['演练'],description:'仅用于离线回放的样本'}))
  }
  const [hidden,priv,deleted,...publicPosts]=published
  await withLabModerator(sql,person,()=>call('/posts/'+hidden.id+'/moderation',{
    method:'POST',token,data:{action:'hide',reason:'隔离版回滚前模拟下架'},
  }))
  assert.equal(sql('SELECT COUNT(*) FROM community_moderators'),'0')
  await call('/posts/'+priv.id,{method:'PATCH',token,data:{visibility:'private'}})
  await call('/posts/'+deleted.id,{method:'DELETE',token})
  const {items}=await call('/search?q='+key)
  assert.equal(items.length,0)
  const pending=Number(sql('SELECT COUNT(*) FROM outbox WHERE sent_at IS NULL'))
  assert(pending>=12)
  record({key,pending,moderatorsAfter:0,visible:publicPosts.map(p=>p.id),excluded:[hidden,priv,deleted].map(p=>p.id)})
}else if(['recovered','legacy','forward'].includes(stage)){
  const {key,visible,excluded}=JSON.parse(readFileSync(folder+'enqueue.json'))
  for(const id of excluded) {
    const res=await call('/posts/'+id,{raw:true,expected:404})
    assert.equal(res.status,404)
    await res.body?.cancel()
  }
  if(stage==='legacy'){
    // 只读回退时使用已校验的原版双帖索引，不承诺显示升级后新增的帖子。
    const {items}=await call('/search?q='+key)
    assert.equal(items.length,0)
    record({ready,baselineHits:initial.length,excluded:excluded.length,oldResults:items.length})
  }else{
    const catchUp=await waitForHits(key,visible,'',120000)
    const {items}=await call('/search?q='+key)
    assert.deepEqual(items.map(i=>i.id).sort(),visible.slice().sort())
    let pending
    for(let i=0;i<50;i++){
      pending=Number(sql('SELECT COUNT(*) FROM outbox WHERE sent_at IS NULL'))
      if(!pending)break
      await wait(100)
    }
    assert.equal(pending,0)
    record({ready,catchUp,visible:items.length,excluded:excluded.length,pending})
  }
}else throw Error('选择 backfill、enqueue、recovered、legacy 或 forward')
