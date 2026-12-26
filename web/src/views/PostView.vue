<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, BookOpenText, Flag, Globe2, LockKeyhole, MessageCircle, PencilLine, ShieldOff, Trash2 } from 'lucide-vue-next'
import { api,ApiError, message, moderator, relative, requireUser, toast, user } from '../api'
import { back, textQuery } from '../navigation'
import type {Block,Detail,PassagePage} from '../types'
import Comments from '../components/Comments.vue'
import FollowButton from '../components/FollowButton.vue'
import MarkdownText from '../components/MarkdownText.vue'
import PromptDialog from '../components/PromptDialog.vue'
import Reactions from '../components/Reactions.vue'
import UserAvatar from '../components/UserAvatar.vue'
const route=useRoute()
const router=useRouter()
const id=String(route.params.id)
const path='/posts/'+id
const anchor=computed(()=>/^#L\d+$/.test(route.hash)?route.hash.slice(1):'')
const revision=computed(()=>textQuery(route.query.revision))
const article=ref<Detail>()
const blocks=ref<Block[]>([])
const prompt=ref<InstanceType<typeof PromptDialog>>()
const comments=ref<InstanceType<typeof Comments>>()
const mine=computed(()=>!!article.value&&article.value.author.id===user.value?.id)
const accessible=computed(()=>article.value?.visibility==='public'&&!article.value?.hidden)
const busy=ref(false)
const issue=ref('')
const outdated=ref(false)
let loadID=0
function unavailable(text='帖子已删除、已下架或不可见。'){
  issue.value=text
  article.value=undefined
  blocks.value=[]
}
async function load(){
  const current=++loadID
  issue.value='';outdated.value=false
  article.value=undefined
  blocks.value=[]
  try{
    const entry=await api<Detail>(path)
    if(current!==loadID)return
    if(entry.status==='draft'){await router.replace('/write/'+id);return}
    const published=await api<PassagePage>(path+'/passages?revision='+(revision.value||entry.revision))
    if(current!==loadID)return
    if(revision.value&&(entry.visibility!=='public'||entry.hidden||entry.revision!==published.revision)){
      unavailable('该出处已无法公开访问。');return
    }
    if(anchor.value&&!published.blocks.some(b=>b.anchor===anchor.value)){
      unavailable('原文定位已失效。');outdated.value=true;return
    }
    const [counts,state]=await Promise.all([
      api<{likes:number,favs:number}>(path+'/stats').catch(()=>({})),
      user.value?api<{liked:boolean,faved:boolean}>(path+'/interaction').catch(()=>({})):Promise.resolve({}),
    ])
    if(current!==loadID)return
    article.value={...entry,...counts,...state}
    blocks.value=published.blocks||[]
    document.title=entry.title+' · 小年书'
    await nextTick()
    if(anchor.value)document.getElementById(anchor.value)?.scrollIntoView({block:'center'})
  }catch(error){
    if(current!==loadID)return
    outdated.value=error instanceof ApiError&&error.status===409
    unavailable(message(error))
  }
}
watch(()=>[revision.value,user.value?.id],load,{immediate:true})
onBeforeUnmount(()=>{loadID++})

async function act(fn:()=>Promise<void>){
  if(busy.value)return
  busy.value=true
  try{await fn()}catch(err){toast(message(err))}
  finally{busy.value=false}
}
async function visibility(){
  const makePrivate=article.value?.visibility==='public'
  const title=makePrivate?'转为私密':'公开帖子'
  const result=await prompt.value?.ask(title,makePrivate?'只有你能继续查看，帖子将退出公开搜索与社区解答。':'社区成员和访客将可以阅读并引用这篇帖子。')
  if(result==null)return
  await act(async()=>{
    await api(path,{method:'PATCH',data:{visibility:makePrivate?'private':'public'}})
    toast(makePrivate?'已转为私密':'已公开')
    if(revision.value)await router.replace('/post/'+id)
    else await load()
  })
}
async function remove(){
  const result=await prompt.value?.ask('移入回收站','这篇帖子将不再公开，可在个人空间的回收站中恢复。')
  if(result==null)return
  await act(async()=>{
    await api(path,{method:'DELETE'})
    toast('已移入回收站')
    await router.replace('/me/trash')
  })
}
async function report(comment_id=0){
  if(!requireUser())return
  const reason=await prompt.value?.ask(comment_id?'举报评论':'举报帖子','仅管理员可以查看举报原因。请勿填写联系方式或密钥。',true)
  if(!reason)return
  await act(async()=>{
    await api(path+'/reports',{method:'POST',data:{comment_id,reason}})
    toast('已收到举报')
  })
}
async function hide(comment_id=0) {
  const reason=await prompt.value?.ask(comment_id?'下架评论':'下架帖子','操作将记录到治理日志，之后可在社区治理中恢复。',true)
  if(!reason)return
  await act(async()=>{
    await api(path+'/moderation',{method:'POST',data:{comment_id,action:'hide',reason}})
    toast('已下架')
    if(comment_id)await comments.value?.refresh()
    else await router.replace('/admin')
  })
}
</script>
<template>
  <div class="reader">
    <div class="utility"><button class="plain" @click="back(router)"><ArrowLeft/>返回</button>
      <div class="spacer"></div>
      <template v-if="mine&&article">
        <RouterLink class="plain" :to="'/write/'+id"><PencilLine/>编辑</RouterLink>
        <button class="plain" @click="visibility" :disabled="busy"><LockKeyhole v-if="accessible"/><Globe2 v-else/>{{article.visibility==='public'?'转为私密':'公开帖子'}}</button>
        <button class="icon" aria-label="删除帖子" @click="remove"><Trash2 :size="17"/></button>
      </template>
    </div>
    <div class="glass empty" v-if="issue">
      <BookOpenText/><h2>{{issue}}</h2>
      <RouterLink class="primary" v-if="outdated&&revision" :to="'/post/'+id">查看最新发布版</RouterLink>
      <button v-else class="secondary" @click="load">重新加载</button>
    </div>
    <div v-else-if="!article" class="glass empty">正在读取原文…</div>
    <template v-else>
      <article class="article glass">
        <div v-if="revision" class="reference-info"><BookOpenText/>引用原文 · 发布版本 {{revision}}<span v-if="anchor">第 {{anchor.slice(1)}} 行</span></div>
        <div v-if="article.hidden" class="error">帖子已下架，公开页面不可见。</div>
        <div v-else-if="!accessible" class="reference-info"><LockKeyhole/>仅自己可见</div>
        <h1>{{article.title}}</h1>
        <div class="row byline">
          <RouterLink class="author" :to="'/user/'+article.author.id"><UserAvatar :name="article.author.nickname" :id="article.author.id"/><b>{{article.author.nickname}}</b></RouterLink>
          <time>{{relative(article.published_at)}}</time><div class="spacer"></div><FollowButton :uid="article.author.id"/>
        </div>
        <MarkdownText :id="id" :blocks="blocks" :highlight="anchor"/>
        <div class="tag-line"><RouterLink v-for="tag in article.tags" :key="tag" :to="{path:'/',query:{tag}}"># {{tag}}</RouterLink></div>
        <div v-if="accessible" class="article-foot row">
          <Reactions :post="article" detail/>
          <a class="plain" href="#comments"><MessageCircle/>讨论</a>
          <span class="spacer"></span>
          <button v-if="moderator" class="plain" @click="hide()"><ShieldOff/>下架帖子</button>
          <button class="plain" @click="report()"><Flag/>举报</button>
        </div>
      </article>
      <Comments v-if="accessible" ref="comments" :id="id" @hide="hide" @report="report" @unavailable="unavailable()"/>
    </template>
    <PromptDialog ref="prompt"/>
  </div>
</template>
