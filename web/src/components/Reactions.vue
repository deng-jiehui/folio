<script setup lang="ts">
import { ref } from 'vue'
import { Bookmark, Heart } from 'lucide-vue-next'
import { api, message, requireUser, toast } from '../api'
import type { Card } from '../types'
const props=defineProps<{post:Card,detail?:boolean}>()
const busy=ref(false)
async function toggle(kind:'like'|'fav'){
  if(!requireUser()||busy.value)return
  const flag=kind==='like'?'liked':'faved'
  const count=kind==='like'?'likes':'favs'
  const prev=props.post[flag]
  busy.value=true
  try{
    const result=await api<{active:boolean,changed:boolean}>('/posts/'+props.post.id+'/'+kind,{method:prev?'DELETE':'PUT'})
    if(result.changed) props.post[count]=Math.max(0,(props.post[count]||0)+(result.active?1:-1))
    props.post[flag]=result.active
  }catch(err){toast(message(err))}
  finally{busy.value=false}
}
</script>
<template>
  <div class="reactions">
    <button class="heart" :class="{chosen:post.liked}" :aria-label="post.liked?'取消点赞':'点赞'" :aria-pressed="!!post.liked" :disabled="busy" @click="toggle('like')"><Heart/>{{post.likes|| (detail?'点赞':0)}}</button>
    <button :class="{chosen:post.faved}" :aria-label="post.faved?'取消收藏':'收藏帖子'" :aria-pressed="!!post.faved" :disabled="busy" @click="toggle('fav')"><Bookmark/>{{post.favs|| (detail?'收藏':0)}}</button>
  </div>
</template>
