// 实验工具限定回环地址，绝不自动把用户数据发送给外部服务。
import { randomBytes } from 'node:crypto'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { dirname, relative } from 'node:path'
import { setTimeout as wait } from 'node:timers/promises'

export const demo = JSON.parse(readFileSync(new URL('demo.json', import.meta.url)))
export const base = process.env.XNS_API || 'http://127.0.0.1:18080'
if (!/^http:\/\/127\.0\.0\.1:\d{2,5}$/.test(base)) throw Error('仅支持隔离回环测试地址')
// 临时演示状态和可分享记录分开保存。复验默认保留已交付的报告。
export function evidencePath(kind, project = '', override = process.env.XNS_EVIDENCE) {
  if (project && !/^xns[a-z0-9-]{2,24}$/.test(project)) throw Error('非法测试项目名')
  if (kind === 'evaluation') return override || 'tmp/evaluation-results'
  const state = project ? 'tmp/'+project : 'tmp'
  const target = override || state+'/evidence'
  if (relative(state, target) === '') throw Error('记录目录不能与演示状态目录相同')
  return target
}

export function save(path, value) {
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, typeof value === 'string' ? value : JSON.stringify(value, null, 2) + '\n')
}
export function quantile(list, p) {
  return list.length ? list.slice().sort((a,b) => a-b)[Math.ceil(list.length*p)-1] : null
}

export async function call(path, {method='GET', data, token, headers = {}, signal, raw=false, expected} = {}) {
  const r = await fetch(base + '/api/v1' + path, {
    method, redirect: 'error', signal: signal ?? AbortSignal.timeout(16000),
    headers: {...headers, ...(token ? {authorization:'Bearer '+token} : {}), ...(data ? {'content-type':'application/json'} : {})},
    body: data ? JSON.stringify(data) : undefined,
  })
  if (!r.ok && r.status !== expected) {
    const error = await r.json().catch(()=>({}))
    throw Error([method, path.split('?')[0], r.status, error.code, String(error.message||'').split('?')[0].slice(0,120)].join(' '))
  }
  if (raw) return r
  return r.status===204 ? {} : r.json()
}

export async function account(name, nickname, password = randomBytes(18).toString('hex')) {
  const account = name+'@example.test'
  if (nickname) {
    const {dev_code} = await call('/auth/codes',{method:'POST', data:{account}})
    if (!dev_code) throw Error('仅允许使用 -LocalCodes 隔离演示环境')
    await call('/auth/register',{method:'POST', data:{account,code:dev_code,password,nickname}})
  }
  const logged = await call('/auth/login',{method:'POST', data:{account,password}})
  return {account,id:logged.user.id, token:logged.tokens.access_token, auth:logged}
}
export async function upload(token, id, kind, type, data) {
  const result = await call('/posts/'+id+'/uploads', {token,method:'POST',data:{kind,content_type:type}})
  const target = new URL(result.upload_url)
  if (target.hostname!=='127.0.0.1'||target.protocol!=='http:') throw Error('不允许向外部存储测试上传')
  const sent = await fetch(target,{method:'PUT',headers:{'content-type':type},body:data,redirect:'error'})
  if (!sent.ok) throw Error('MinIO 上传失败 '+sent.status)
  if (kind==='image') await call('/posts/'+id+'/images',{token,method:'PUT',data:{object_key:result.object_key}})
  return result
}

export async function publish(token, post, existing) {
  const draft = existing ? await call('/posts/'+existing+'/edit',{token}) : await call('/posts',{method:'POST',token})
  const path = '/posts/'+draft.id
  let body = post.body
  let cover_url = post.cover_url
  if (post.cover) {
    const uploaded = await upload(token, draft.id, 'image','image/png',readFileSync(post.cover))
    cover_url = uploaded.image_url
    body += '\n\n!['+post.title+']('+cover_url+')'
  }
  const file = await upload(token,draft.id,'content','text/markdown',Buffer.from(body))
  const saved = await call(path,{method:'PATCH',token,data:{
    title:post.title,description:post.description,tags:post.tags,cover_url,object_key:file.object_key,edit_version:draft.edit_version,
  }})
  const published = await call(path+(existing?'/edit/publish':'/publish'),{method:'POST',token,data:{
    edit_version:saved.edit_version, ...(existing?{}:{visibility:post.visibility||'public'}),
  }})
  return {key:post.key,id:published.id,revision:published.revision,title:published.title,edit_version:published.edit_version}
}
export async function waitForHits(q, ids, tag='',timeout=40000) {
  const start = performance.now()
  while (performance.now()-start < timeout) {
    const {items} = await call('/search?'+new URLSearchParams({q,tag}))
    if(ids.every(id => items?.some(p=>p.id===id))) return Math.round(performance.now()-start)
    await wait(250)
  }
  throw Error('未在 '+timeout/1000+' 秒内检索到预期帖子')
}

// 只在新建的隔离库中由演练脚本调用，不允许为普通账号提权。
export async function withLabModerator(sql,actor,action) {
  const uid=String(actor.id)
  if(!/^[1-9]\d*$/.test(uid)||!/^drill-lab[a-f0-9]{10}@example\.test$/.test(actor.account)){
    throw Error('不是本次演练创建的测试账号')
  }
  const who="SELECT id FROM users WHERE id="+uid+" AND email='"+actor.account+"'"
  if(sql("INSERT INTO community_moderators(user_id) "+who+"; SELECT ROW_COUNT()")!=='1'){
    throw Error('演练授权未生效')
  }
  try {
    return await action()
  } finally {
    if(sql("DELETE FROM community_moderators WHERE user_id IN ("+who+"); SELECT ROW_COUNT()")!=='1'){
      throw Error('演练授权未按预期撤销')
    }
  }
}
