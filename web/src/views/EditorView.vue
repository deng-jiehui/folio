<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave,onBeforeRouteUpdate,useRoute,useRouter } from 'vue-router'
import { ArrowLeft, Bold, Check, CodeXml, Eye, FileText, Globe2, Heading2, ImagePlus, Link2, LoaderCircle, LockKeyhole, Send, X } from 'lucide-vue-next'
import { ApiError, api, message, readDraft, request, requireUser, toast, upload, user } from '../api'
import { imagePath } from '../content'
import { back } from '../navigation'
import { templates,tagError,summaryOf } from '../templates'
import type { Detail,Visibility } from '../types'
import MarkdownText from '../components/MarkdownText.vue'
import PromptDialog from '../components/PromptDialog.vue'
import MediaImage from '../components/MediaImage.vue'

const router=useRouter()
const route=useRoute()
const prompt=ref<InstanceType<typeof PromptDialog>>()
const bodyInput=ref<HTMLTextAreaElement>()
const picture=ref<HTMLInputElement>()
const id=ref('')
const version=ref(0)
const published=ref(false)
const visibility=ref<Visibility>('public')
const title=ref('')
const description=ref('')
const body=ref('')
const cover=ref('')
const tags=ref<string[]>([])
const tag=ref('')
const saved=ref('')
const state=ref('')
const error=ref('')
const conflict=ref(false)
const busy=ref(false)
const loading=ref(false)
const preview=ref(false)
const ready=ref(false)
let leaving=false
const snapshot=computed(()=>JSON.stringify([title.value,description.value,body.value,tags.value,cover.value,tag.value,visibility.value]))
const dirty=computed(()=>!!saved.value&&saved.value!==snapshot.value)
const wordCount=computed(()=>Array.from(body.value).length)
const saveLabel=computed(()=>dirty.value?'尚未保存':state.value)
const path=computed(()=>'/posts/'+id.value)
function tagIn(){
  const name=tag.value.trim().replace(/^#/,'')
  const problem=tagError(name,tags.value)
  if(problem){toast(problem);return false}
  tags.value.push(name);tag.value=''
  return true
}
function tagEnter(e:KeyboardEvent){if(!e.isComposing)tagIn()}
// 草稿本身始终仅作者可读。只在本窗口、本人和同一次保存版本下记住首次发布意向。
function scopeKey(target:string){return 'xns.publish.'+user.value?.id+'.'+target}
function draftScope(target:string,editVersion?:number):Visibility {
  if(!target)return 'public'
  try {
    return sessionStorage.getItem(scopeKey(target))===editVersion+':public'?'public':'private'
  }catch{return 'private'}
}
function saveScope(publishedNow=false){
  try{
    if(publishedNow) sessionStorage.removeItem(scopeKey(id.value))
    else if(!published.value)sessionStorage.setItem(scopeKey(id.value),version.value+':'+visibility.value)
  }catch{/* 存储不可用时再次打开将采用私密范围。 */}
}
async function load(target:string){
  if(!requireUser())return
  loading.value=true;ready.value=false;error.value=''
  try{
    const post=target?await api<Detail>('/posts/'+target+'/edit'):undefined
    const source=post?.content_url?await readDraft(post.id,post.edit_version):''
    title.value=post?.title||''
    description.value=post?.description||''
    tags.value=post?.tags||[]
    cover.value=post?.cover_url||''
    tag.value=''
    visibility.value=post?.visibility||draftScope(target,post?.edit_version)
    published.value=post?.status==='published'
    body.value=source
    id.value=target
    version.value=post?.edit_version||0
    state.value=target?'已读取当前稿件':''
    conflict.value=false
    saved.value=snapshot.value
    ready.value=true
  }catch(e){error.value=message(e)}
  finally{loading.value=false}
}
function openEditor(){void load(String(route.params.id||''))}
watch(()=>user.value?.id,current=>{if(current) openEditor();else ready.value=false})
onMounted(()=>{openEditor();window.addEventListener('beforeunload',leavingPage)})
onBeforeUnmount(()=>window.removeEventListener('beforeunload',leavingPage))
function leavingPage(e:BeforeUnloadEvent){
  if((dirty.value||busy.value)&&!leaving){e.preventDefault();e.returnValue=''}
}
async function confirmLeave(){
  if(leaving)return true
  if(busy.value){toast('正在保存，请稍候');return false}
  if(!dirty.value)return true
  return (await prompt.value?.ask('离开编辑页','仍有未保存的输入。返回编辑页可先保存草稿，直接离开会丢失本次修改。'))!=null
}
onBeforeRouteLeave(confirmLeave)
onBeforeRouteUpdate(async to=>{
  const toId=String(to.params.id||'')
  if(toId===id.value)return true
  if(!await confirmLeave())return false
  await load(toId)
  return true
})
function insert(left:string,right='',hint=''){
  const el=bodyInput.value
  const a=el?.selectionStart??body.value.length
  const b=el?.selectionEnd??a
  const value=body.value.slice(a,b)||hint
  body.value=body.value.slice(0,a)+left+value+right+body.value.slice(b)
  void nextTick(()=>{
    el?.focus()
    el?.setSelectionRange(a+left.length,a+left.length+value.length)
  })
}
async function fromTemplate(name:keyof typeof templates){
  if(body.value.trim()){
    if(await prompt.value?.ask('插入模板','模板将追加到已有内容末尾，保留原有输入。')==null)return
    body.value+='\n\n'
  }
  body.value+=templates[name]
  preview.value=false
  bodyInput.value?.focus()
}
async function newDraft(){
  return api<{id:string,edit_version:number}>('/posts',{method:'POST'})
}
async function ensureDraft(){
  if(id.value)return
  const result=await newDraft()
  id.value=result.id
  version.value=result.edit_version
  await router.replace('/write/'+id.value)
}
function showError(e:unknown){
  if(e instanceof ApiError&&e.status===409){
    conflict.value=true
    error.value='其他窗口已经修改了这篇帖子。当前输入已保留，可另存为新草稿。'
  }else error.value=message(e)
}
async function addImage(){
  const input=picture.value
  const file=input?.files?.[0]
  if(!file||!input)return
  input.value=''
  if(!['image/png','image/jpeg','image/webp'].includes(file.type)||file.size>8*1024*1024){toast('请选择 8 MiB 以内的 PNG、JPEG 或 WebP 图片');return}
  busy.value=true;error.value=''
  try{
    await ensureDraft()
    const result=await upload(id.value,file,true)
    if(!cover.value)cover.value=result.image_url
    insert('\n\n![配图]('+result.image_url+')\n\n')
    toast('图片已上传，请保存草稿')
  }catch(err){showError(err)}
  finally{busy.value=false}
}
// 另存时同步复制属于旧帖的图片，新稿不借用旧帖的访问权限。
async function fork(){
  const fresh=await newDraft()
  let source=body.value
  let nextCover=cover.value
  const refs=new Set([...source.matchAll(/!\[[^\]]*\]\(([^)\s]+)\)/g)].map(m=>m[1]))
  if(nextCover)refs.add(nextCover)
  for(const original of refs){
    const p=imagePath(original,id.value)
    if(!p)continue
    const res=await request(p.slice(7))
    const file=await res.blob()
    const image=await upload(fresh.id,file,true)
    source=source.replaceAll(original,image.image_url)
    if(nextCover===original)nextCover=image.image_url
  }
  body.value=source;cover.value=nextCover
  id.value=fresh.id;version.value=fresh.edit_version;published.value=false
  conflict.value=false;visibility.value='private'
  await router.replace('/write/'+id.value)
}
async function save(publish=false,asNew=false){
  if(busy.value||!ready.value)return
  if(tag.value.trim()&&!tagIn())return
  if(publish&&(!title.value.trim()||!body.value.trim())){error.value='发布前请填写标题和正文。';return}
  const file=new Blob([body.value],{type:'text/markdown'})
  if(file.size>1024*1024){error.value='正文不能超过 1 MiB';return}
  busy.value=true;error.value=''
  try{
    if(asNew)await fork()
    else await ensureDraft()
    const frozen=snapshot.value
    const content=new Blob([body.value],{type:'text/markdown'})
    const uploaded=await upload(id.value,content)
    const updated=await api<Detail>(path.value,{
      method:'PATCH',data:{
        edit_version:version.value,title:title.value.trim(),description:description.value.trim()||summaryOf(body.value),
        tags:tags.value,cover_url:cover.value,object_key:uploaded.object_key,
      },
    })
    version.value=updated.edit_version
    saveScope()
    saved.value=frozen
    state.value='草稿已保存'
    if(!publish){toast(asNew?'已另存为新草稿':'草稿已保存');return}
    if(dirty.value){toast('输入有变化，请再确认后发布');return}
    await api(path.value+(published.value?'/edit/publish':'/publish'),{
      method:'POST',data:published.value?{edit_version:version.value}:{edit_version:version.value,visibility:visibility.value},
    })
    saveScope(true)
    leaving=true
    toast('发布成功')
    await router.replace('/post/'+id.value)
  }catch(err){showError(err)}
  finally{busy.value=false}
}
</script>
<template>
  <div class="editor-page">
    <div class="utility">
      <button class="plain" @click="back(router)"><ArrowLeft/>返回</button>
      <span class="spacer"></span>
      <span v-if="saveLabel" class="muted"><Check v-if="!dirty" :size="15"/>{{saveLabel}}</span>
      <button class="secondary" @click="save()" :disabled="busy||!ready||conflict"><LoaderCircle v-if="busy" class="spin"/>保存草稿</button>
      <button class="primary" @click="save(true)" :disabled="busy||!ready||conflict"><Send/>{{published?'发布修改':'发布帖子'}}</button>
    </div>
    <div role="alert" class="inline-error" v-if="error">{{error}}
      <button v-if="conflict" class="secondary" :disabled="busy" @click="save(false,true)">另存新稿</button>
    </div>
    <div v-if="loading" class="glass empty">正在读取草稿…</div>
    <div v-else-if="!ready" class="glass empty"><button class="primary" @click="openEditor">{{user?'重新读取':'登录后发帖'}}</button></div>
    <div v-else class="editor glass" :class="{preview}">
      <fieldset :disabled="busy">
        <div class="edit-title">
          <input v-model="title" aria-label="帖子标题" maxlength="128" placeholder="写下一个清晰的标题">
          <span>{{title.length}} / 128</span>
        </div>
        <div class="edit-settings">
          <span>模板</span>
          <button v-for="(_,key) in templates" :key="key" type="button" class="choice" @click="fromTemplate(key)">{{key}}</button>
          <span class="spacer"></span>
          <span v-if="published" class="muted">{{visibility==='public'?'公开':'私密'}} · 修改稿</span>
          <label v-else class="visibility"><Globe2 v-if="visibility==='public'"/><LockKeyhole v-else/><select v-model="visibility" aria-label="发布范围"><option value="public">公开</option><option value="private">私密</option></select></label>
        </div>
        <div class="tag-editor">
          <button v-for="(t,i) in tags" :key="t" class="tag-filter" @click="tags.splice(i,1)"># {{t}}<X :size="13"/></button>
          <input v-model.trim="tag" maxlength="20" aria-label="添加标签" placeholder="+  输入标签后回车，最多 5 个" :disabled="tags.length>=5" @keydown.enter.prevent="tagEnter">
        </div>
        <input class="description" v-model="description" aria-label="帖子摘要" placeholder="一句话摘要（可选，留空时自动提取正文）" maxlength="256">
        <div class="cover-selector row" v-if="cover"><MediaImage :id="id" :src="cover"/><span>这张图会用于帖子封面</span><button class="plain" @click="cover=''">移除封面</button></div>
        <p class="muted edit-note" v-if="published">保存草稿不会改动线上版本。发布修改后，原有引用将失效。</p>
        <p class="muted edit-note" v-else-if="id">草稿仅自己可见。首次发布前请确认范围，换窗口打开时默认为私密。</p>
        <div class="workbench">
          <div class="writing">
            <div class="toolbar">
              <button class="icon" aria-label="二级标题" title="二级标题" @click="insert('\n## ','','标题')"><Heading2/></button>
              <button class="icon" aria-label="加粗" title="加粗" @click="insert('**','**','文字')"><Bold/></button>
              <button class="icon" aria-label="插入代码" title="代码块" @click="insert('\n```bash\n','\n```\n','代码')"><CodeXml/></button>
              <button class="icon" aria-label="添加链接" title="添加链接" @click="insert('[','](https://)','链接文字')"><Link2/></button>
              <button class="icon" aria-label="插入图片" title="插入图片" @click="picture?.click()"><ImagePlus/></button>
              <input ref="picture" type="file" hidden accept="image/png,image/webp,image/jpeg" @change="addImage">
              <span class="spacer"></span><small>Markdown</small>
              <button class="plain mobile-preview" @click="preview=true"><Eye/>预览</button>
            </div>
            <textarea v-model="body" ref="bodyInput" aria-label="Markdown 正文" spellcheck="false" placeholder="记录你的思路、复现步骤和验证结果…" @keydown.ctrl.s.prevent="save()"></textarea>
            <small class="length">{{wordCount}} 字</small>
          </div>
          <div class="reading">
            <div class="toolbar"><Eye :size="17"/>实时预览<span class="spacer"></span><button class="plain mobile-preview" @click="preview=false"><FileText/>编辑</button></div>
            <div class="preview-scroll">
              <h2 v-if="title">{{title}}</h2>
              <MarkdownText :id="id" :source="body"/>
              <p v-if="!body" class="muted">正文和代码效果会显示在这里。</p>
            </div>
          </div>
        </div>
      </fieldset>
    </div>
    <PromptDialog ref="prompt"/>
  </div>
</template>
