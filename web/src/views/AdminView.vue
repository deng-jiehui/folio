<script setup lang="ts">
import {ref,watch} from 'vue'
import {ArrowLeft, ShieldCheck, ShieldOff} from 'lucide-vue-next'
import {useRouter} from 'vue-router'
import {api,message,moderator,relative,toast,user} from '../api'
import {back} from '../navigation'
import type {Page,Report} from '../types'
import PromptDialog from '../components/PromptDialog.vue'
const router=useRouter()
const hidden=ref(false)
const items=ref<Report[]>([])
const next=ref('')
const error=ref('')
const busy=ref(false)
const prompt=ref<InstanceType<typeof PromptDialog>>()
let version=0
async function load(more=false){
  const current=++version
  error.value=''
  if(!more){items.value=[];next.value=''}
  if(!user.value||!moderator.value){error.value='仅社区管理员可访问';return}
  busy.value=true
  try{
    const params=new URLSearchParams({scope:hidden.value?'hidden':'reports'})
    if(next.value)params.set('cursor',next.value)
    const page=await api<Page<Report>>('/admin/reports?'+params)
    if(current!==version)return
    items.value.push(...(page.items||[]));next.value=page.next_cursor||''
  }catch(err){error.value=message(err)}
  finally{busy.value=false}
}
watch(()=>[hidden.value,moderator.value,user.value?.id],()=>load(),{immediate:true})
async function change(item:Report){
  const reason=await prompt.value?.ask((item.hidden?'恢复':'下架')+(item.comment_id?'评论':'帖子'),'将记录管理员、目标、时间和原因。恢复操作不会改变作者的私密设置。',true)
  if(!reason)return
  busy.value=true
  try{
    await api('/posts/'+item.post_id+'/moderation',{method:'POST',data:{comment_id:item.comment_id,reason,action:item.hidden?'restore':'hide'}})
    toast(item.hidden?'已恢复':'已下架')
    await load()
  }catch(err){toast(message(err))}
  finally{busy.value=false}
}
</script>
<template>
  <div class="reader admin-page">
    <div class="utility"><button class="plain" @click="back(router)"><ArrowLeft/>返回</button></div>
    <h1>社区治理</h1>
    <div class="tabs profile-tabs">
      <button :class="{active:!hidden}" @click="hidden=false">举报记录</button>
      <button :class="{active:hidden}" @click="hidden=true">已下架</button>
    </div>
    <p class="empty glass" v-if="error||!items.length">{{error|| (busy?'正在加载…':'暂无记录')}}</p>
    <div class="rows">
      <article class="record glass" v-for="item in items" :key="item.id">
        <div>
          <small>{{item.comment_id?'评论 #'+item.comment_id:'帖子'}} · {{item.hidden?'已下架':'可见'}} · {{relative(item.created_at)}}</small>
          <h3 v-if="item.hidden">{{item.title}}</h3>
          <h3 v-else><RouterLink :to="'/post/'+item.post_id+(item.comment_id?'#comment-'+item.comment_id:'')">{{item.title}}</RouterLink></h3>
          <p>{{item.reason}}</p>
        </div>
        <div class="spacer"></div>
        <button class="secondary" :disabled="busy" @click="change(item)"><ShieldCheck v-if="item.hidden"/><ShieldOff v-else/>{{item.hidden?'恢复':'下架'}}</button>
      </article>
    </div>
    <div class="more" v-if="next"><button class="secondary" @click="load(true)">加载更多</button></div>
    <PromptDialog ref="prompt"/>
  </div>
</template>
