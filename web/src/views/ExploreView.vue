<script lang="ts">
import type { SavedAnswer } from '../answer'
interface ReturnPoint { owner?:string, path:string, y:number, pages:number, bookmarks?:SavedAnswer, asList:boolean }
// 仅在内存保留一次导航快照，返回时重查所有引用。切换账号不沿用对话。
let returning:ReturnPoint|undefined
</script>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ArrowDown, ArrowUpRight, Check, ChevronDown, CircleAlert, Clock3, Flame, Hash, LayoutGrid, List, LoaderCircle, SearchX, X } from 'lucide-vue-next'
import SearchBox from '../components/SearchBox.vue'
import AnswerCard from '../components/AnswerCard.vue'
import PostGrid from '../components/PostGrid.vue'
import {api,message,user} from '../api'
import {resubmit,search,standardTags,textQuery} from '../navigation'
import type { Card, Page } from '../types'
const route=useRoute()
const router=useRouter()
const tag=computed(()=>textQuery(route.query.tag))
const q=computed(()=>route.name==='search'?textQuery(route.query.q):'')
const hot=computed(()=>!q.value&&!tag.value&&route.query.sort==='hot')
const list=ref(false)
const extra=ref(false)
const moreTags=ref<string[]>([])
const items=ref<Card[]>([])
const loading=ref(true)
const error=ref('')
const next=ref('')
const answer=ref<InstanceType<typeof AnswerCard>>()
const requestId=ref('')
const saved=ref<SavedAnswer>()
let restored:ReturnPoint|undefined
let pages=0
let task:AbortController|undefined
let listDone=false
let answerDone=false
const selectedTags=computed(()=>[...new Set([...standardTags,...moreTags.value,tag.value].filter(Boolean))])
const visibleTags=computed(()=>[...new Set([...selectedTags.value.slice(0,7),tag.value].filter(Boolean))])
function toTag(t:string){
  extra.value=false
  if(q.value){ void search(router,q.value,t);return }
  void router.push({path:'/',query:t?{tag:t}:{}})
}
function chooseSort(sort:string){
  void router.push({path:'/',query:sort==='hot'?{sort}:{}})
}
async function restorePosition(){
  if(!restored||!listDone||!answerDone) return
  const y=restored.y
  restored=undefined
  await nextTick()
  requestAnimationFrame(()=>requestAnimationFrame(()=>window.scrollTo({top:y,behavior:'instant'})))
}
async function fetchList(reset=false,limit=1){
  if(reset) {items.value=[];next.value='';pages=0;task?.abort()}
  else if(loading.value||!next.value) return
  const current=new AbortController()
  task=current
  loading.value=true
  error.value=''
  try{
    for(let i=0;i<limit;i++){
      const path=q.value||tag.value?'/search':hot.value?'/feed/hot':'/feed/latest'
      const params=new URLSearchParams()
      if(q.value)params.set('q',q.value)
      if(tag.value)params.set('tag',tag.value)
      if(next.value)params.set('cursor',next.value)
      const data=await api<Page<Card>>(path+'?'+params,{
        signal:AbortSignal.any([current.signal,AbortSignal.timeout(10000)]),
        headers:q.value&&!pages?{'X-Search-Request':requestId.value}:{},
      })
      if(current.signal.aborted) return
      const seen=new Set(items.value.map(i=>i.id))
      items.value.push(...(data.items||[]).filter(i=>!seen.has(i.id)))
      next.value=data.next_cursor||''
      pages++
      if(!next.value)break
    }
  }catch(err){
    if(!current.signal.aborted)error.value=message(err)
  }finally{
    if(task===current){loading.value=false;listDone=true;void restorePosition()}
  }
}
function load(){
  if(route.name!=='home'&&route.name!=='search') return
  answer.value?.stop()
  extra.value=false
  const hasHistory=returning&&returning.owner===String(user.value?.id??'')&&returning.path===route.fullPath&&
    history.state?.xnsSaved
  restored=hasHistory?returning:undefined
  saved.value=restored?.bookmarks
  if(restored) list.value=restored.asList
  returning=undefined
  listDone=false;answerDone=!q.value
  requestId.value=crypto.randomUUID()
  void fetchList(true,restored?.pages||1)
}
watch(()=>[route.fullPath,resubmit.value],load,{immediate:true})
watch(()=>user.value?.id,()=>fetchList(true))
onMounted(async()=>{
  try{
    const data=await api<{tags:string[]}>('/feed/tags')
    moreTags.value=data.tags||[]
  }catch{/* 仍可按常用标签浏览 */}
})
onBeforeRouteLeave(to=>{
  returning={owner:String(user.value?.id??''),path:route.fullPath,pages,y:window.scrollY,bookmarks:answer.value?.snapshot(),asList:list.value}
  if(to.name==='post'||to.name==='user') history.replaceState({...history.state,xnsSaved:true},'')
})
onBeforeUnmount(()=>task?.abort())
function answerReady(){answerDone=true;void restorePosition()}
</script>
<template>
  <div v-if="!q" class="hero glass">
    <div class="hero-art"></div>
    <div class="hero-content">
      <h1>今天想探索什么<span>？</span></h1>
      <SearchBox large/>
      <div class="try-search"><span>试试</span>
        <button @click="search(router,'为什么 find 找到了 node_modules 里的日志，fd 却没找到？')">find 和 fd 的区别<ArrowUpRight/></button>
        <button @click="search(router,'Go 并发')">Go 并发<ArrowUpRight/></button>
        <button @click="search(router,'Git 分支')">Git 分支<ArrowUpRight/></button>
      </div>
    </div>
  </div>
  <div :class="{'search-page':q}">
    <div v-if="q" class="search-title">
      <h1>“{{q}}”</h1>
      <RouterLink to="/" class="plain"><X/>退出搜索</RouterLink>
    </div>
    <div class="feed-tools" :class="{filtering:!!q}">
      <div v-if="!q" class="tabs sort">
        <button :class="{active:!hot}" @click="chooseSort('latest')"><Clock3/>最新</button>
        <button :class="{active:hot}" @click="chooseSort('hot')"><Flame/>热门</button>
      </div>
      <div class="tag-strip" v-if="!hot">
        <button :class="{active:!tag}" aria-label="全部标签" @click="toTag('')">全部</button>
        <button v-for="t in visibleTags" :key="t" :class="{active:t===tag}" :aria-label="'筛选标签 '+t" @click="toTag(t)">{{t}}</button>
        <button v-if="selectedTags.length>7" aria-label="更多标签" @click="extra=!extra">更多<ChevronDown :size="14"/></button>
      </div>
      <div v-if="extra" class="topics-menu glass">
        <button v-for="t in selectedTags" :key="t" @click="toTag(t)"><Hash :size="14"/>{{t}}<Check v-if="tag===t" :size="14"/></button>
      </div>
      <div v-if="!q" class="spacer"></div>
      <div class="view-switch" v-if="!q">
        <button class="icon" aria-label="卡片视图" :class="{active:!list}" @click="list=false"><LayoutGrid :size="17"/></button>
        <button class="icon" aria-label="列表视图" :class="{active:list}" @click="list=true"><List :size="18"/></button>
      </div>
    </div>
    <AnswerCard v-if="q" :key="requestId" ref="answer" :q="q" :tag="tag" :request-id="requestId" :saved="saved" @withdrawn="fetchList(true)" @ready="answerReady"/>
    <div class="result-heading" v-if="q">
      <h2>相关帖子</h2>
      <span v-if="tag" class="tag-filter"># {{tag}}</span>
      <span class="spacer"></span>
      <button class="plain" @click="list=!list"><LayoutGrid v-if="list"/><List v-else/>{{list?'卡片':'列表'}}</button>
    </div>
    <PostGrid :items="items" :list="list" />
    <div v-if="loading&&!items.length" class="skeletons" aria-label="正在加载帖子"><div v-for="n in 3" :key="n" class="glass"></div></div>
    <div v-else-if="error" class="empty glass" role="alert"><CircleAlert/><h3>{{error}}</h3><button class="secondary" @click="fetchList(true)">重新加载帖子</button></div>
    <div v-else-if="!items.length" class="empty glass">
      <SearchX/><h3>{{hot?'暂时没有热门帖子':q?'没有找到相关帖子':'这里还没有帖子'}}</h3>
      <p>{{tag?'可切换到其他标签，或查看全部话题。':hot?'热门榜会定期更新，先看看最新发布。':q?'缩短关键词，或只保留命令、错误码和版本号。':'写下今天解决的问题，留下可复现的步骤。'}}</p>
      <button class="secondary" v-if="tag" @click="toTag('')">清除标签</button>
      <RouterLink v-else-if="q||hot" to="/" class="secondary">看看最新帖子</RouterLink>
      <RouterLink v-else to="/write" class="primary">写第一篇帖子</RouterLink>
    </div>
    <div class="more" v-if="items.length&&next"><button class="secondary" :disabled="loading" @click="fetchList()"><LoaderCircle v-if="loading" class="spin"/><ArrowDown v-else/>{{loading?'正在加载':'加载更多'}}</button></div>
  </div>
</template>
