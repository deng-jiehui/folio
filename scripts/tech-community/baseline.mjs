// 适用于升级之前的本地副本。只记录普通搜索 HTTP 往返，旧版没有浏览器界面。
import {call, account, publish, waitForHits, demo, save, quantile} from './client.mjs'
if(!process.env.XNS_BASE_PASS) throw Error('请为原版隔离测试账号设置 XNS_BASE_PASS')
const {token} = await account('baseline', null, process.env.XNS_BASE_PASS)
const posts=[]
for (const post of demo.posts) posts.push(await publish(token,post))
const ids=posts.map(p=>p.id)
const ready_ms=await waitForHits(demo.question,ids)
const timings=[]
for (let i=1;i<=100;i++) {
  const start=performance.now()
  try {
    const page=await call('/search?'+new URLSearchParams({q:demo.question}))
    timings.push({i,ms:+(performance.now()-start).toFixed(2),ok:ids.every(id=>page.items.some(p=>p.id===id))})
  } catch {timings.push({i,ok:false})}
}
const times=timings.filter(m=>m.ok).map(m=>m.ms)
const info={measured_at:new Date().toISOString(),question:demo.question,posts,ready_ms,n:timings.length,failures:100-times.length,p50:quantile(times,.5),p95:quantile(times,.95)}
save(process.argv[2]||'tmp/xnsbaseline/baseline.json',{...info,timings})
console.log(info)
