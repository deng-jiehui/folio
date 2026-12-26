<script setup lang="ts">
import { ref, watch, onUnmounted } from 'vue'
import { request, user } from '../api'
import { imagePath } from '../content'
const props=defineProps<{src:string,id:string,alt?:string}>()
const blob=ref('')
const loading=ref(false)
function release(){
  if(blob.value) URL.revokeObjectURL(blob.value)
  blob.value=''
}
watch(()=>[props.src,props.id,user.value?.id],async (_,__,cleanup)=>{
  release()
  const path=imagePath(props.src,props.id)
  if(!path) return
  const task=new AbortController()
  cleanup(()=>task.abort())
  loading.value=true
  try{
    const res=await request(path.slice(7),{signal:task.signal})
    const file=await res.blob()
    if(!task.signal.aborted&&file.size<=8*1024*1024) blob.value=URL.createObjectURL(file)
  }catch{/* 已撤回或读取失败时显示原有文字 */}
  finally{if(!task.signal.aborted)loading.value=false}
},{immediate:true})
onUnmounted(release)
</script>
<template><img v-if="blob" :src="blob" :alt="alt||''" loading="lazy"><span v-else-if="loading" class="image-loading" /></template>
