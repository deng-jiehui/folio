import {ref} from 'vue'
import { api, ApiError, message, request } from './api'
import type { PassagePage } from './types'
import { readEvents, restoredStatus, type Source } from './stream'

export type Excerpt={text:string,source:Source}
export type Part={paragraphs:Excerpt[],mode:string,code:string,prompt:string,status:string,prose:string,proseFirst:boolean,continuation:string}
export type Reference = Pick<Source,'number'|'post_id'|'revision'|'anchor'|'url'> & {length:number,prefix:string}
export type SavedAnswer={parts:Bookmark[],show:boolean,sourcesOpen:boolean}
export type Bookmark=Pick<Part,'prompt'|'mode'|'code'|'prose'|'proseFirst'|'continuation'> & {fallback:boolean,refs:Reference[]}
export const fresh=(prompt=''):Part=>({paragraphs:[],mode:'',code:'',prose:'',proseFirst:false,continuation:'',prompt,status:'正在查找相关帖子'})

const verifyDeadline=12000
const answerDeadline=32000
class ReferenceChanged extends Error {}

// 导航期间只在内存保留生成的 Markdown 和短期对话凭据。引用一律按版本重新读取。
export function locator(p:Part):Bookmark {
  return {prompt:p.prompt,mode:p.mode,code:p.code,prose:p.prose,proseFirst:p.proseFirst,continuation:p.continuation,fallback:p.mode==='extract'&&p.code==='ok'&&!!p.status,refs:p.paragraphs.map(({source:s,text})=>({
    number:s.number,post_id:s.post_id,anchor:s.anchor,url:s.url,revision:s.revision,
    length:s.quote.length,prefix:text.slice(0,text.length-s.quote.length),
  }))}
}
export function validReference(s:Pick<Source,'post_id'|'revision'|'anchor'|'url'>) {
  return /^[\da-f-]{36}$/i.test(s.post_id)&&/^L[1-9]\d*$/.test(s.anchor)&&s.revision>0&&
    s.url==='/post/'+s.post_id+'?revision='+s.revision+'#'+s.anchor
}
export async function revisit(bookmark:Bookmark,signal:AbortSignal) {
  const p=fresh(bookmark.prompt)
  p.mode=bookmark.mode
  p.code=bookmark.code
  p.status=restoredStatus(p.code,bookmark.fallback)
  p.prose=bookmark.prose
  p.proseFirst=bookmark.proseFirst
  p.continuation=bookmark.continuation
  p.paragraphs=await Promise.all(bookmark.refs.map(async ref=>{
    if(!validReference(ref)) throw new ReferenceChanged()
    const page=await api<PassagePage>('/posts/'+ref.post_id+'/passages?revision='+ref.revision,{signal,guest:true})
    const block=page.blocks?.find(b=>b.anchor===ref.anchor)
    if(!block||page.revision!==ref.revision) throw new ReferenceChanged()
    const raw=block.kind==='code'?block.text.split('\n').slice(1,-1).join('\n'):block.text
    const quote=raw.trim().slice(0,ref.length)
    if(!quote||quote.length!==ref.length) throw new ReferenceChanged()
    return {text:ref.prefix+quote,source:{...ref,quote,heading:block.heading,title:page.title}}
  }))
  return p
}

export function useAnswer(removed:()=>void) {
  const parts=ref<Part[]>([fresh()])
  const busy=ref(true)
  let active:AbortController|undefined
  function clearUnverified(code:'withdrawn'|'timeout'|'unavailable'){
    parts.value=[{...fresh(),status:restoredStatus(code,false),code}]
    if(code==='withdrawn') removed()
  }
  // 源帖失效时刷新列表。网络失败仅收起未核实的回答，不能据此认定帖子被撤回。
  function checkFailed(control:AbortController,error:unknown){
    if(control!==active) return
    if(control.signal.aborted){
      if(control.signal.reason==='timeout') clearUnverified('timeout')
      return
    }
    const changed=error instanceof ReferenceChanged||
      (error instanceof ApiError&&[403,404,409,410].includes(error.status))
    clearUnverified(changed?'withdrawn':'unavailable')
  }
  function stop() {
    active?.abort()
    if(busy.value) {
      const p=parts.value.at(-1)!
      p.status='已停止解答，可继续浏览帖子。'
      p.code='stopped'
      busy.value=false
    }
  }
  async function reload(saved:Bookmark[]){
    active?.abort()
    const control=new AbortController()
    active=control
    busy.value=true
    const timer=window.setTimeout(()=>control.abort('timeout'),verifyDeadline)
    try{
      const data=await Promise.all(saved.map(i=>revisit(i,control.signal)))
      if(!control.signal.aborted) parts.value=data
    }catch(error){
      checkFailed(control,error)
    }finally{
      clearTimeout(timer)
      if(active===control)busy.value=false
    }
  }
  async function run(question:string,tag:string,request_id:string,prompt='',retry=false) {
    active?.abort()
    const control=new AbortController()
    active=control
    const {signal}=control
    let timer=window.setTimeout(()=>control.abort('timeout'),verifyDeadline)
    busy.value=true
    const sources=new Map<number,Source>()
    if(!prompt) parts.value=[]
    else if(retry) parts.value.pop()
    const history=parts.value.slice()
    const previous=history.reverse().find(p=>p.continuation)
    parts.value.push(fresh(prompt))
    const part=parts.value.at(-1)!
    try{
      // 先复查所有历史来源。服务端独立核验凭据、发布修订以及当前可见权限。
      if(prompt){
        try{await Promise.all(history.filter(p=>p.paragraphs.length).map(p=>revisit(locator(p),signal)))}
        catch(error){checkFailed(control,error);return}
      }
      if(signal.aborted||control!==active)return
      clearTimeout(timer)
      timer=window.setTimeout(()=>control.abort('timeout'),answerDeadline)
      const response=await request('/search/answer',{method:'POST',signal,data:{question,tag,request_id,follow_up:prompt,continuation:previous?.continuation}})
      if(!response.body) throw Error('空响应')
      await readEvents(response.body,request_id,(event,payload)=>{
        if(signal.aborted||control!==active) return
        if(event==='sources') {
          for(const source of payload.sources||[]) if(validReference(source)) sources.set(source.number,source)
        }else if(event==='paragraph'){
          const source=sources.get(payload.citations?.[0]||0)
          if(!source||!payload.text?.endsWith(source.quote)||!source.quote) throw Error('引用无效')
          part.paragraphs.push({text:payload.text,source})
          if(part.status==='正在查找相关帖子'||payload.mode==='chat')part.status=''
          part.mode=payload.mode||''
        }else if(event==='prose'){
          if(payload.mode!=='chat'||typeof payload.text!=='string'||payload.citations?.length||part.prose.length+payload.text.length>16000)throw Error('正文无效')
          if(!part.prose)part.proseFirst=part.paragraphs.length===0
          part.mode='chat'
          part.prose+=payload.text
          part.status=''
        }else if(event==='status') part.status=payload.text||''
        else if(event==='done'||event==='error'){
          part.mode=payload.mode||''
          part.code=payload.code||event
          if(event==='done'&&part.code==='ok'&&typeof payload.continuation==='string')part.continuation=payload.continuation
          if(part.code==='ok'&&part.mode==='chat')part.status=''
          if(event==='error'&&['withdrawn','unavailable','expired'].includes(part.code)){
            if(part.code==='withdrawn')clearUnverified('withdrawn')
            else {parts.value=[{...fresh(),code:part.code,status:payload.text||'无法核验，请重试。'}]}
          }else if(payload.text) part.status=payload.text
        }
      })
    }catch(error){
      if(control!==active) return
      if(!signal.aborted||signal.reason==='timeout') {
        part.status=signal.reason==='timeout'?'社区解答超时，仍可浏览帖子。':message(error)
        part.code=signal.reason==='timeout'?'timeout':'failed'
      }
    }finally{
      clearTimeout(timer)
      if(control===active)busy.value=false
    }
  }
  return {parts,busy,stop,run,reload}
}
