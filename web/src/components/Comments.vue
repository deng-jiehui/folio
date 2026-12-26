<script setup lang="ts">
import {computed,nextTick,ref,watch} from 'vue'
import {useRoute} from 'vue-router'
import {Flag, MessageCircle, X} from 'lucide-vue-next'
import {api, message, moderator, relative, requireUser, toast} from '../api'
import type {Comment,Page} from '../types'
import UserAvatar from './UserAvatar.vue'
const props=defineProps<{id:string}>()
const emit=defineEmits<{report:[comment:number],hide:[comment:number],unavailable:[]}>()
const route=useRoute()
const target=computed(()=>/^#comment-[1-9]\d{0,15}$/.test(route.hash)?Number(route.hash.slice(9)):0)
const path=computed(()=>'/posts/'+props.id+'/comments')
const comments=ref<Comment[]>([])
const status=ref('')
const next=ref('')
const replying=ref<Comment>()
const body=ref('')
const input=ref<HTMLTextAreaElement>()
const busy=ref(false)
const threads=computed(()=>{
  const replies=new Map<number,Comment[]>()
  for(const c of comments.value) {
    if(!c.parent_id)replies.set(c.id,[c])
    else replies.get(c.parent_id)?.push(c)
  }
  return [...replies.values()]
})
async function load(reset=false,through=0){
  status.value=''
  if(reset){comments.value=[];next.value='';replying.value=undefined}
  try{
    // 从举报记录跳转时按游标查找，限制自动翻页数量，避免任意锚点造成无界请求。
    let pages=0
    do{
      const result=await api<Page<Comment>>(path.value+(next.value?'?cursor='+encodeURIComponent(next.value):''))
      comments.value.push(...(result.items||[]))
      next.value=result.next_cursor||''
      pages++
    }while(through&&next.value&&(comments.value.at(-1)?.id||0)<through&&(!target.value||pages<5))
    if(target.value){
      await nextTick()
      const location=document.getElementById('comment-'+target.value)
      if(location)location.scrollIntoView({block:'center'})
      else status.value=next.value?'未在当前页找到指定评论，可加载后续评论。':'这条评论已不可见。'
    }
  }catch(err){
    status.value=message(err)
    if((err as {status?:number}).status===404)emit('unavailable')
  }
}
watch(()=>[props.id,target.value],()=>load(true,target.value),{immediate:true})
async function send(){
  if(!requireUser()||!body.value.trim()||busy.value)return
  busy.value=true
  try{
    const result=await api<{id:number}>(path.value,{method:'POST',data:{body:body.value.trim(),parent_id:replying.value?.id||0}})
    body.value=''
    replying.value=undefined
    await load(true,result.id)
    toast('评论已发布')
  }catch(err){toast(message(err))}
  finally{busy.value=false}
}
function reply(c:Comment){
  if(!requireUser())return
  replying.value=c;input.value?.focus()
}
defineExpose({refresh:()=>load(true)})
</script>
<template>
  <section id="comments" class="discussion glass">
    <h2><MessageCircle/>讨论 <small>{{comments.length}}{{next?'+':''}}</small></h2>
    <form class="comment-box" @submit.prevent="send">
      <button v-if="replying" type="button" class="plain" @click="replying=undefined">回复 {{replying.nickname}}<X/></button>
      <textarea aria-label="评论内容" ref="input" v-model="body" placeholder="分享思路、补充环境或复现结果…" rows="3" maxlength="1200" @keydown.ctrl.enter.prevent="send"></textarea>
      <div class="row end"><span class="muted">{{body.length}} / 1200</span><button class="primary" :disabled="busy||!body.trim()">{{replying?'发表回复':'发表评论'}}</button></div>
    </form>
    <p v-if="status" class="error">{{status}}</p>
    <p v-else-if="!comments.length" class="muted">还没有评论，欢迎留下第一条讨论。</p>
    <div v-for="thread in threads" :key="thread[0].id" class="thread">
      <section v-for="c in thread" :key="c.id" :id="'comment-'+c.id" :class="{reply:!!c.parent_id,current:target===c.id}">
        <div class="row">
          <RouterLink class="author" :to="'/user/'+c.author_id"><UserAvatar :name="c.nickname" :id="c.author_id"/><b>{{c.nickname}}</b></RouterLink>
          <small>{{relative(c.created_at)}}</small><span class="spacer"></span>
          <button v-if="moderator" class="plain" @click="emit('hide',c.id)">下架评论</button>
          <button class="icon" aria-label="举报评论" title="举报评论" @click="emit('report',c.id)"><Flag :size="15"/></button>
        </div>
        <p>{{c.body}}</p>
        <button v-if="!c.parent_id" class="plain" @click="reply(c)">回复</button>
      </section>
    </div>
    <button v-if="next" class="secondary" @click="load()">更多评论</button>
  </section>
</template>
