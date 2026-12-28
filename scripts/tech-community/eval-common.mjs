// 所有实验只绑定本机。独立测试进程沿用 xnseval 的配置及权限，不把题目、密钥和正文打印到日志。
import {randomUUID,createHash} from 'node:crypto'
import {spawn} from 'node:child_process'
import {readFileSync,openSync,closeSync,existsSync,appendFileSync,mkdirSync} from 'node:fs'
import {resolve} from 'node:path'
import assert from 'node:assert/strict'
import {corpusFile} from './corpus.mjs'
import {once} from 'node:events'
import {setTimeout as wait} from 'node:timers/promises'
import {account,base,save,evidencePath} from './client.mjs'
import {judge,summary} from './judge.mjs'
export const endpoint='http://127.0.0.1:23081'
export const web='http://127.0.0.1:5176'
export const dataDir=evidencePath('evaluation')
const project=process.env.XNS_EVAL_PROJECT||'xnseval'
assert.match(project,/^xnseval[0-9]{0,8}$/)
export const runDir='tmp/'+project
const raw=readFileSync(corpusFile())
export const corpus=JSON.parse(raw)
const bind=JSON.parse(readFileSync(dataDir+'/bindings.json'))
assert.equal(base,'http://127.0.0.1:23080')
assert.equal(bind.sha256,createHash('sha256').update(raw).digest('hex'))
assert.equal(bind.posts.length,90)
export const bindings=bind.posts
export const digest=bind.sha256
export const fixedModel=process.env.XNS_MODEL || 'gpt-6.1-terra'
export const methods=['off','keyword','hybrid','rerank']
export function fileFor(name){
  assert.match(name,/^[\w-]+$/)
  const path=dataDir+'/'+name+'.jsonl'
  if(existsSync(path))throw Error('结果已存在，请使用新批次名 '+path)
  return path
}
export function saveResult(file,item,out){
  const row={id:item.id,expected:item.expected,...out}
  row.grade=judge(item,row,bindings)
  appendFileSync(file,JSON.stringify(row)+'\n')
  return row
}
export function finish(rows,file,metadata) {
  const stats=summary(rows)
  save(file.replace(/\.jsonl$/,'.json'),{...metadata,completed:new Date().toISOString(),digest,stats})
  console.log(file,stats.n,'题，前五',stats.hit5,'完整',stats.correct,'引用',stats.supported,'/',stats.judgments,
    '拒答',stats.refused,'故障',stats.errors,'P95',stats.list.p95,stats.first.p95,stats.complete.p95)
}
export async function readers(n){
  const auth=[]
  for(let i=0;i<n;i++){
    const reader=await account('read-'+randomUUID().slice(0,14),'阅读者'+(i+1))
    auth.push(reader.auth)
  }
  return auth
}

export async function start(program,args,url,vars,name){
  // 不复用碰巧占用端口的进程。退出时只终止本函数创建的子进程。
  try{ await fetch(url,{signal:AbortSignal.timeout(600)});throw Error('目标端口已被占用 '+url) }
  catch(e){if(e.message.startsWith('目标'))throw e}
  const logfile=runDir+'/'+name+'-'+Date.now()+'.log'
  const fd=openSync(logfile,'wx')
  const childEnv={...process.env,...vars}
  if(!name.startsWith('api-')) delete childEnv.XNS_API_KEY
  const child=spawn(program,args,{env:childEnv,windowsHide:true,stdio:['ignore',fd,fd]})
  closeSync(fd)
  const close=async()=>{
    if(child.exitCode!==null||child.signalCode!==null)return
    const exited=once(child,'exit')
    child.kill()
    await exited
  }
  for(let n=0;n<120;n++){
    if(child.exitCode!==null)throw Error('隔离进程未能启动，请检查 '+logfile)
    try{
      const res=await fetch(url,{signal:AbortSignal.timeout(2300)})
      await res.body?.cancel()
      if(res.ok)return close
    }catch{}
    await wait(160)
  }
  await close()
  throw Error('隔离进程未就绪，请检查 '+logfile)
}
export async function startServer(method, timeout=25000) {
  assert(methods.includes(method))
  const url=process.env.XNS_ANSWER_URL||''
  const origin=process.env.XNS_AUTHORIZED_ORIGIN||''
  if(method!=='off'){
    assert(/^https:\/\/[\w.-]+(:[0-9]+)?$/.test(origin) && url===origin+'/v1/chat/completions' &&
        process.env.XNS_API_KEY,'评测只接受服务端配置的授权 HTTPS API')
  }
  const conf=readFileSync(runDir+'/local.yaml','utf8')
  assert(conf.includes('addr: "127.0.0.1:23080"')&&conf.includes('127.0.0.1:18306'))
  save(runDir+'/measure.yaml',conf.replace('addr: "127.0.0.1:23080"','addr: "127.0.0.1:23081"'))
  return start(resolve(runDir,'measure-api.exe'),['-config',runDir+'/measure.yaml'],endpoint+'/healthz',{
    XNS_ANSWER_MODE:method==='off'?'off':'model',XNS_RETRIEVAL:method==='off'?'keyword':method,
    XNS_ANSWER_URL:method==='off'?'':url,XNS_MODEL:fixedModel,
    XNS_EMBED_URL:'http://127.0.0.1:18451/embed',XNS_MODEL_TIMEOUT_MS:String(timeout),
    XNS_ANSWER_CONCURRENCY:'8',XNS_ANSWER_RATE:'2',XNS_ANSWER_TIMEOUT_MS:'28000',XNS_TOKEN_BUDGET:'3500',
    XNS_RERANK_TIMEOUT_MS:'60',XNS_DAILY_BUDGET:'1000000',
    XNS_LOCAL_CODES:'0',XNS_API_KEY:method==='off'?'':process.env.XNS_API_KEY,XNS_AUTHORIZED_ORIGIN:origin,XNS_PROMPT_FILE:'',
    XNS_SMTP_PASSWORD:'',XNS_SMTP_ADDR:'',XNS_SMTP_FROM:'',
  },'api-'+method)
}
export function startPreview(){
  return start(process.execPath,['web/node_modules/vite/bin/vite.js','preview','web','--host','127.0.0.1','--port','5176','--strictPort'],web,{XNS_API:endpoint},'preview')
}
export function decode(sse){
  const events=sse.split(/\r?\n/).filter(line=>line.startsWith('data:')).map(line=>JSON.parse(line.slice(5)))
  const last=events.at(-1)
  if(!last||!last.code||new Set(events.map(e=>e.request_id)).size!==1)throw Error('SSE 消息不完整')
  return {code:last.code,mode:last.mode,status:last.text,timings:last.timings,sources:events.flatMap(e=>e.sources||[]),
    paragraphs:events.filter(e=>e.citations).map(e=>({text:e.text,citations:e.citations}))}
}
export const empty={sources:[],paragraphs:[],top:[],code:'error'}
export function prepare(){
  assert(/^[\w-]+$/.test(process.argv[2]||''),'请指定一个新的英文批次名')
  mkdirSync(dataDir,{recursive:true})
}
