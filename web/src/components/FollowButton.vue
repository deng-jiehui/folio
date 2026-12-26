<script setup lang="ts">
import {ref,watch} from 'vue'
import {Check,Plus} from 'lucide-vue-next'
import {api,message,requireUser,toast,user} from '../api'
const props=defineProps<{uid:number}>()
const state=ref(false)
const busy=ref(false)
watch(()=>[props.uid,user.value?.id],async ([id,current],_,cleanup)=>{
  state.value=false
  if(!id||!current||id===current)return
  const task=new AbortController()
  cleanup(()=>task.abort())
  try{
    const result=await api<{following:boolean}>('/users/'+id+'/relation',{signal:task.signal})
    if(!task.signal.aborted)state.value=result.following
  }catch{/* 未登录或状态未知时允许重新请求 */}
},{immediate:true})
async function toggle(){
  if(!requireUser()) return
  busy.value=true
  try{
    const result=await api<{following:boolean}>('/users/'+props.uid+'/follow',{method:state.value?'DELETE':'PUT'})
    state.value=result.following
  }catch(err){toast(message(err))}
  finally{busy.value=false}
}
</script>
<template>
  <button v-if="uid!==user?.id" class="follow-btn" :disabled="busy" :aria-label="state?'取消关注':'关注'" @click="toggle">
    <Check v-if="state"/><Plus v-else/>{{ state?'已关注':'关注' }}
  </button>
</template>
