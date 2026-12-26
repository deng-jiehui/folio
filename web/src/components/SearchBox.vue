<script setup lang="ts">
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { useRoute,useRouter } from 'vue-router'
import { ArrowUpLeft, Search, X } from 'lucide-vue-next'
import { api } from '../api'
import { search,textQuery } from '../navigation'
defineProps<{large?:boolean}>()
const route=useRoute()
const router=useRouter()
const input=ref<HTMLInputElement>()
const q=ref(textQuery(route.query.q))
const titles=ref<string[]>([])
const selected=ref(-1)
const focus=ref(false)
let pending:AbortController|undefined
let timer=0
function clearList(){
  window.clearTimeout(timer);pending?.abort()
  titles.value=[];selected.value=-1
}
watch(()=>route.fullPath,()=>{q.value=textQuery(route.query.q);clearList();input.value?.blur()})
onUnmounted(clearList)
function suggest(){
  clearList()
  const prefix=q.value.trim()
  if(!prefix) return
  const controller=new AbortController()
  pending=controller
  timer=window.setTimeout(async()=>{
    try{
      const result=await api<{titles:string[]}>('/search/suggest?'+new URLSearchParams({prefix}),{signal:controller.signal,guest:true})
      if(controller===pending&&!controller.signal.aborted&&focus.value) titles.value=(result.titles||[]).slice(0,7)
    }catch{/* 联想失败不影响显式提交 */}
  },200)
}
function select(delta:number){
  if(titles.value.length) selected.value=(selected.value+delta+titles.value.length)%titles.value.length
}
function submit(value?:string){
  const next=value??titles.value[selected.value]??q.value
  if(!next.trim()){input.value?.focus();return}
  clearList();q.value=next;input.value?.blur()
  void search(router,next,textQuery(route.query.tag))
}
function reset(){
  clearList();q.value='';void nextTick(()=>input.value?.focus())
}
</script>
<template>
  <div class="search-wrap" :class="{large}">
    <form role="search" class="search-bar" @submit.prevent="submit()">
      <Search class="magnifier" :size="large?22:18"/>
      <input ref="input" v-model="q" type="search" maxlength="500" autocomplete="off" aria-label="搜索社区"
        :placeholder="large?'搜索技术帖，或直接提问…':'搜索帖子或提出问题…'"
        @input="suggest" @compositionend="suggest" @focus="focus=true" @blur="focus=false;clearList()"
        @keydown.down.prevent="select(1)" @keydown.up.prevent="select(-1)" @keydown.esc="clearList();input?.blur()">
      <button v-if="q" class="icon quiet" type="button" @click="reset" aria-label="清空搜索"><X :size="16"/></button>
      <kbd v-else-if="!focus" aria-hidden="true">/</kbd>
      <button class="search-go" type="submit">搜索</button>
    </form>
    <div v-if="focus&&titles.length" class="suggestions glass" aria-label="标题联想">
      <button v-for="(title,i) in titles" :key="i" :class="{selected:selected===i}" @mousedown.prevent @click="submit(title)">
        <Search :size="15"/><span>{{title}}</span><ArrowUpLeft :size="16"/>
      </button>
    </div>
  </div>
</template>
