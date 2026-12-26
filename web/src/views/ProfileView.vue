<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ArchiveRestore, ArrowLeft, ChevronRight, FilePenLine, PenLine, ShieldCheck } from 'lucide-vue-next'
import { api, message, moderator, relative, requireUser, toast, user } from '../api'
import { back } from '../navigation'
import type { Card, Draft, Page, Trashed, User } from '../types'
import UserAvatar from '../components/UserAvatar.vue'
import PostGrid from '../components/PostGrid.vue'
import FollowButton from '../components/FollowButton.vue'
import PromptDialog from '../components/PromptDialog.vue'

const router=useRouter()
const route=useRoute()
const self=computed(()=>route.name==='me'||Number(route.params.id)===user.value?.id)
const id=computed(()=>self.value?user.value?.id:Number(route.params.id))
const section=computed(()=>String(route.params.section||'posts'))
const sections:Record<string,string>={posts:'已发布',drafts:'草稿箱',favorites:'收藏', 'recently-viewed':'最近浏览',trash:'回收站'}
const profile=ref<User>()
const stats=ref<{followers:number,followings:number,likes_received:number}>()
const posts=ref<Card[]>([])
const drafts=ref<Draft[]>([])
const trash=ref<Trashed[]>([])
const next=ref('')
const error=ref('')
const busy=ref(false)
const prompt=ref<InstanceType<typeof PromptDialog>>()
const empty=computed(()=>!posts.value.length&&!drafts.value.length&&!trash.value.length)
let task:AbortController|undefined
async function load(more=false){
  if(route.name!=='me'&&route.name!=='user')return
  task?.abort()
  task=new AbortController()
  const signal=task.signal
  error.value=''
  if(!more){
    posts.value=[];drafts.value=[];trash.value=[];next.value=''
    if(id.value!==profile.value?.id){profile.value=undefined;stats.value=undefined}
  }
  if(self.value&&!requireUser())return
  if(!id.value || !Object.hasOwn(sections,section.value)){error.value='页面不存在';return}
  busy.value=true
  try{
    const uid='/users/'+id.value
    if(!profile.value){
      const [who,numbers]=await Promise.all([api<User>(uid,{signal}),api<typeof stats.value>(uid+'/stats',{signal}).catch(()=>undefined)])
      if(signal.aborted)return
      profile.value=who
      stats.value=numbers
    }
    const url=(self.value?'/users/me/'+section.value:uid+'/posts')+'?cursor='+encodeURIComponent(next.value)
    const page=await api<Page<Card|Draft|Trashed>>(url,{signal})
    if(signal.aborted)return
    const items=page.items||[]
    if(section.value==='drafts')drafts.value.push(...items as Draft[])
    else if(section.value==='trash')trash.value.push(...items as Trashed[])
    else posts.value.push(...items as Card[])
    next.value=page.next_cursor||''
  } catch(err){if(!signal.aborted)error.value=message(err)}
  finally{if(!signal.aborted)busy.value=false}
}
watch(()=>[route.fullPath,user.value?.id],()=>load(),{immediate:true})
async function restore(item:Trashed) {
  if(await prompt.value?.ask('恢复帖子','将按原先的可见范围恢复，之前的旧引用仍然失效。')==null)return
  try{
    await api('/posts/'+item.id+'/restore?edit_version='+item.edit_version,{method:'POST'})
    toast('帖子已恢复')
    await load()
  }catch(err){toast(message(err))}
}
</script>
<template>
  <div class="profile-page">
    <div class="utility">
      <button class="plain" @click="back(router)"><ArrowLeft/>返回</button><span class="spacer"></span>
      <RouterLink class="plain" v-if="moderator" to="/admin"><ShieldCheck/>社区治理</RouterLink>
    </div>
    <div class="profile-head glass" v-if="profile">
      <UserAvatar :name="profile.nickname" :id="profile.id"/>
      <div class="who">
        <h1>{{profile.nickname}}</h1><p v-if="profile.bio">{{profile.bio}}</p>
        <div v-if="stats" class="numbers"><span><b>{{stats.followings}}</b> 关注</span><span><b>{{stats.followers}}</b> 粉丝</span><span><b>{{stats.likes_received}}</b> 获赞</span></div>
      </div>
      <span class="spacer"></span><FollowButton v-if="!self" :uid="profile.id"/>
      <RouterLink v-else class="secondary" to="/write"><PenLine/>写帖子</RouterLink>
    </div>
    <div v-if="self&&!user" class="empty glass"><button class="primary" @click="requireUser()">请先登录</button></div>
    <template v-else>
      <div v-if="self" class="tabs profile-tabs">
        <RouterLink v-for="(label,key) in sections" :key="key" :class="{active:section===key}" :to="'/me/'+key">{{label}}</RouterLink>
      </div>
      <h2 v-else class="result-heading">公开帖子</h2>
      <div v-if="error" class="empty glass"><h3>{{error}}</h3><button class="secondary" @click="load()">重新加载</button></div>
      <div v-else-if="empty" class="empty glass"><FilePenLine/><p>{{busy?'加载中…':'暂无内容'}}</p></div>
      <PostGrid v-else-if="posts.length" :items="posts"/>
      <div class="rows" v-else>
        <RouterLink v-for="d in drafts" :key="d.id" class="record glass" :to="'/write/'+d.id">
          <FilePenLine/><div><h3>{{d.title||'未命名草稿'}}</h3><small>{{d.published_at?'已发布帖的修改稿':'未发布'}} · {{relative(d.updated_at)}}</small></div>
          <div class="spacer"></div><ChevronRight/>
        </RouterLink>
        <article v-for="d in trash" :key="d.id" class="record glass">
          <div><h3>{{d.title}}</h3><small>{{new Date(d.expires_at).toLocaleDateString('zh-CN')}} 前可恢复</small></div><span class="spacer"></span>
          <button class="secondary" @click="restore(d)"><ArchiveRestore/>恢复</button>
        </article>
      </div>
      <div v-if="next" class="more"><button :disabled="busy" class="secondary" @click="load(true)">加载更多</button></div>
    </template>
    <PromptDialog ref="prompt"/>
  </div>
</template>
