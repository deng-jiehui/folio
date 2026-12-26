<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue'
import type { Card } from '../types'
import PostCard from './PostCard.vue'
const props=defineProps<{items:Card[], list?:boolean}>()
const root=ref<HTMLElement>()
// 量取实际高度后在网格中错落排布，始终保留 DOM 的发布时间顺序。
const observer=new ResizeObserver(entries=>{
  for(const entry of entries){
    const wrap=entry.target.parentElement
    if(wrap) wrap.style.gridRowEnd='span '+Math.ceil((entry.target.getBoundingClientRect().height+20)/4)
  }
})
function observe(){
  observer.disconnect()
  if(!props.list) root.value?.querySelectorAll('.post-card').forEach(el=>observer.observe(el))
}
onMounted(observe)
watch(()=>[props.items.length,props.items,props.list],()=>nextTick(observe))
onBeforeUnmount(()=>observer.disconnect())
</script>
<template>
  <div ref="root" class="post-grid" :class="{list}">
    <div v-for="post in items" :key="post.id" class="cell"><PostCard :post="post" :compact="list"/></div>
  </div>
</template>
