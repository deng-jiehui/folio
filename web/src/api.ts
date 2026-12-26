import { ref, shallowRef } from 'vue'
import type { User, Upload } from './types'

type Tokens = {access_token:string,refresh_token:string,access_expires_at:string}
type Session = {user:User,tokens:Tokens}
const storageKey='xns.session.v1'
function initialSession(): Session|undefined {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') || undefined }
  catch { return undefined }
}
const session = shallowRef<Session|undefined>(initialSession())
export const user = shallowRef<User|undefined>(session.value?.user)
export const moderator = ref(false)
export const loginOpen = ref(false)
export const notice = ref('')
let dismiss = 0
export function toast(text:string) {
  notice.value=text
  clearTimeout(dismiss)
  dismiss=window.setTimeout(()=>notice.value='',3200)
}
export function requireUser() {
  if(user.value) return true
  loginOpen.value=true
  return false
}
export class ApiError extends Error {
  constructor(status:number, code:string, message:string) {
    super(message)
    this.status=status
    this.code=code
  }
  readonly status:number
  readonly code:string
}
export function message(error:unknown) {
  if(error instanceof ApiError) return error.message
  if(error instanceof DOMException && error.name==='TimeoutError') return '请求超时，请重试'
  return '连接暂时中断，请检查网络后重试'
}
const hints:Record<string,string>={
  invalid_argument:'请检查填写的内容',
  unauthenticated:'请重新登录',
  permission_denied:'没有操作权限',
  not_found:'内容已删除、已下架或不可见',
  too_many_requests:'操作过于频繁，请稍后再试',
  conflict:'内容已有变化，请刷新后重试',
  internal:'服务暂时不可用',
  unavailable:'服务暂时不可用',
}
function remember(value?:Session) {
  session.value=value
  user.value=value?.user
  if(value) sessionStorage.setItem(storageKey, JSON.stringify(value))
  else {sessionStorage.removeItem(storageKey);moderator.value=false}
}
// 同一会话的并发请求共用一次刷新。切换账户后不能复用旧会话的等待任务。
const rotating=new WeakMap<Session,Promise<void>>()
async function renew(current:Session) {
  let pending=rotating.get(current)
  if(!pending) {
    pending=(async()=>{
      try {
        const tokens=await api<Tokens>('/auth/refresh',{method:'POST',data:{refresh_token:current.tokens.refresh_token},guest:true})
        if(session.value===current) remember({...current,tokens})
      } catch(err) {
        if(session.value===current && err instanceof ApiError && err.status===401) remember()
        throw err
      } finally { rotating.delete(current) }
    })()
    rotating.set(current,pending)
  }
  return pending
}

type Options = {method?:string,data?:unknown,signal?:AbortSignal,headers?:Record<string,string>,guest?:boolean}
export async function request(path:string, opts:Options={}, retry=true):Promise<Response> {
  if(!/^\/[a-z]/.test(path)) throw new Error('无效的站内路径')
  const current=opts.guest ? undefined:session.value
  if(current && retry && Date.parse(current.tokens.access_expires_at)-Date.now()<15000) {
    await renew(current)
    if(session.value?.user.id!==current.user.id){
      throw new ApiError(401,'unauthenticated','登录状态已变化，请确认当前账号后重试')
    }
    return request(path,opts,false)
  }
  const headers = new Headers(opts.headers)
  if(current) headers.set('Authorization','Bearer '+current.tokens.access_token)
  if(opts.data!==undefined) headers.set('Content-Type','application/json')
  const response = await fetch('/api/v1'+path,{
    method:opts.method, headers, credentials:'omit',cache:'no-store',
    body:opts.data!==undefined ? JSON.stringify(opts.data):undefined,
    signal:opts.signal||AbortSignal.timeout(15000),
    redirect:'error',
    referrerPolicy:'no-referrer',
  })
  if(response.status===401 && current && retry) {
    if(session.value===current) await renew(current)
    if(session.value?.user.id===current.user.id) return request(path,opts,false)
  }
  if(!response.ok) {
    const data=await response.json().catch(()=>({}))
    const msg=String(data?.message||'')
    let text=/[\u4e00-\u9fff]/.test(msg) && msg.length<110 ? msg : hints[data?.code]||'暂时无法完成操作'
    if(path==='/auth/login' && response.status===401) text='邮箱或密码不正确'
    if(path==='/auth/register') text=response.status===409?'这个邮箱已注册，请登录':'请检查邮箱和验证码，密码需为 8 至 72 字节'
    if(path==='/auth/codes'&&response.status===400) text='请输入正确的邮箱'
    throw new ApiError(response.status,String(data?.code||''),text)
  }
  return response
}
export async function api<T=void>(path:string,opts:Options={}):Promise<T> {
  const result=await request(path,opts)
  if(result.status===204||result.headers.get('content-length')==='0') return undefined as T
  return result.json()
}
export async function login(account:string,password:string) {
  remember(await api<Session>('/auth/login',{method:'POST',data:{account,password},guest:true}))
  await checkModerator()
  loginOpen.value=false
}
export async function checkModerator(){
  const active=user.value?.id
  if(!active) return
  const result=await api<{moderator:boolean}>('/users/me/moderator').catch(()=>({moderator:false}))
  if(active===user.value?.id) moderator.value=result.moderator
}
export async function logout() {
  const refresh_token=session.value?.tokens.refresh_token
  remember()
  if(refresh_token) await api('/auth/logout',{method:'POST',data:{refresh_token},guest:true}).catch(()=>toast('已退出本页，服务端会话注销失败'))
}
export function relative(date?:string|null) {
  if(!date) return '草稿'
  const delta=(Date.now()-Date.parse(date))/1000
  if(delta<60) return '刚刚'
  if(delta<3600) return Math.floor(delta/60)+' 分钟前'
  if(delta<86400) return Math.floor(delta/3600)+' 小时前'
  return new Date(date).toLocaleDateString('zh-CN',{month:'long',day:'numeric'})
}

// 签名地址仅用于短时上传，不持久化、不带授权头。
function storageAddress(address:string) {
  const target=new URL(address)
  const local=target.protocol==='http:'&&['127.0.0.1','localhost'].includes(target.hostname)
  if((!local&&target.protocol!=='https:')||target.username||target.password) throw new ApiError(400,'storage','存储地址不合法')
  return target
}
// 只从同源接口取回作者当前版本的正文，绝不向外部地址发送身份凭据。
export async function readDraft(id:string, version:number) {
  const res=await request('/posts/'+id+'/content?edit_version='+version)
  return res.text()
}
export async function upload(id:string, file:Blob, image=false) {
  const path='/posts/'+id
  const type=image?file.type:'text/markdown'
  const signed=await api<Upload>(path+'/uploads',{method:'POST',data:{kind:image?'image':'content',content_type:type}})
  const sent=await fetch(storageAddress(signed.upload_url),{
    method:'PUT',body:file,headers:{'Content-Type':type},credentials:'omit',redirect:'error',referrerPolicy:'no-referrer',signal:AbortSignal.timeout(30000),
  })
  if(!sent.ok) throw new ApiError(sent.status,'storage','上传失败，请稍后再试')
  if(image) await api(path+'/images',{method:'PUT',data:{object_key:signed.object_key}})
  return signed
}
