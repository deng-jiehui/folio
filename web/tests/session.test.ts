import assert from 'node:assert/strict'
import test from 'node:test'

// 只在单元测试中模拟刷新期间切换账户。所有身份与返回值均为固定样例。
test('等待登录状态更新期间切换账号，不能让新账号提交旧账号的操作', async t=>{
  const oldStore=Object.getOwnPropertyDescriptor(globalThis,'sessionStorage')
  Object.defineProperty(globalThis,'sessionStorage',{
    configurable:true,
    value:{getItem:()=>null,setItem:()=>{},removeItem:()=>{}},
  })
  t.after(()=>{
    if(oldStore) Object.defineProperty(globalThis,'sessionStorage',oldStore)
    else Reflect.deleteProperty(globalThis,'sessionStorage')
  })
  const {login,request,user,ApiError}=await import('../src/api.ts')
  let account=1,refreshes=0
  const sent:string[]=[]
  let notify!:()=>void,release!:()=>void
  const began=new Promise<void>(resolve=>{notify=resolve})
  const interrupted=new Promise<void>(resolve=>{release=resolve})
  const tokens=(n:number,valid:boolean)=>({
    access_token:'test-'+n, refresh_token:'test-renew-'+n,
    access_expires_at:new Date(Date.now()+(valid?120000:-1000)).toISOString(),
  })
  const savedTime=Date.now()
  t.mock.method(globalThis,'fetch',async(path:string,options:RequestInit)=>{
    if(path.endsWith('/auth/login'))return Response.json({user:{id:account},tokens:tokens(account,true)})
    if(path.endsWith('/moderator'))return Response.json({moderator:false})
    if(path.endsWith('/auth/refresh')){
      const owner=account
      refreshes++
      notify()
      await interrupted
      return Response.json(tokens(owner,true))
    }
    sent.push(new Headers(options.headers).get('Authorization')||'')
    return Response.json({})
  })
  await login('first','fake')
  // 缩短本地测试时钟下令牌的剩余时间，不通过真实网络。
  const clock=t.mock.method(Date,'now',()=>savedTime+125000)
  const pending=request('/posts',{method:'POST'})
  await began
  clock.mock.restore()
  account=2
  await login('second','fake')
  release()
  await assert.rejects(pending,(e:unknown)=>e instanceof ApiError&&e.status===401)
  assert.equal(user.value?.id,2)
  assert.deepEqual(sent,[])
  await request('/posts',{method:'POST'})
  assert.deepEqual(sent,['Bearer test-2'])
  const later=t.mock.method(Date,'now',()=>savedTime+130000)
  await Promise.all([request('/feed/latest'),request('/feed/hot')])
  later.mock.restore()
  assert.equal(refreshes,2)
  assert.deepEqual(sent,['Bearer test-2','Bearer test-2','Bearer test-2'])
})
