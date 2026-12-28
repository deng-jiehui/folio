<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ArrowUpRight, BookOpenText, Check, ChevronDown, ChevronUp, Copy, CornerDownRight, MessageCirclePlus, RotateCw, Send, Sparkles, Square, TriangleAlert } from 'lucide-vue-next'
import { fresh, locator, useAnswer, type SavedAnswer, type Part } from '../answer'
import { toast, user } from '../api'
import { commandNotes } from '../commandNotes'

const MarkdownText=defineAsyncComponent(()=>import('./MarkdownText.vue'))
const props=defineProps<{q:string,tag:string,requestId:string,saved?:SavedAnswer}>()
const emit=defineEmits<{withdrawn:[],ready:[]}>()
const {parts,busy,stop,run,reload}=useAnswer(()=>emit('withdrawn'))
const show=ref(props.saved?.show??true)
const sourcesOpen=ref(props.saved?.sourcesOpen??false)
const asking=ref(false)
const question=ref('')
const box=ref<HTMLInputElement>()
const transcript=ref<HTMLDivElement>()
const copied=ref(false)
let copyTimer=0
const count=computed(()=>parts.value.reduce((n,p)=>n+p.paragraphs.length,0))
const last=computed(()=>parts.value.at(-1)!)
const canAsk=computed(()=>!busy.value&&parts.value.some(p=>p.code==='ok'))
const hasText=computed(()=>!!last.value?.prose||!!last.value?.paragraphs.length)
async function start(follow='',id:string=crypto.randomUUID(),retry=false){
  copied.value=false
  sourcesOpen.value=false
  const pending=run(props.q,props.tag,id,follow,retry)
  if(follow){
    await nextTick()
    const node=transcript.value?.lastElementChild
    if(node&&(node.getBoundingClientRect().top>innerHeight*0.55||node.getBoundingClientRect().top<64))node.scrollIntoView({block:'start',behavior:'smooth'})
  }
  await pending
}
async function follow(){
  const prompt=question.value.trim()
  if(!canAsk.value||!prompt)return
  question.value=''
  await start(prompt)
}
function openFollow(){
  asking.value=true
  void nextTick(()=>box.value?.focus())
}
async function copyAnswer(p:Part){
  const quotes=p.paragraphs.map(v=>v.text+' ['+v.source.number+']').join('\n\n')
  const links=p.paragraphs.map(({source:s})=>'['+s.number+'] '+s.title+' '+new URL(s.url,location.origin).href).join('\n')
  const body=p.proseFirst?[p.prose,quotes]:[quotes,p.prose]
  try{
    await navigator.clipboard.writeText([...body,links].filter(Boolean).join('\n\n'))
    copied.value=true
    clearTimeout(copyTimer)
    copyTimer=window.setTimeout(()=>copied.value=false,1800)
  }catch{toast('当前页面无法复制，请选中回答手动复制')}
}
onMounted(async()=>{
  if(props.saved?.parts.length)await reload(props.saved.parts)
  else await start('',props.requestId)
  if(parts.value.some(p=>p.prose))await import('./MarkdownText.vue')
  emit('ready')
})
watch(()=>user.value?.id,()=>{
  stop()
  question.value=''
  asking.value=false
  sourcesOpen.value=false
  parts.value=[{...fresh(),code:'expired',status:'账号已切换，可重试开启新对话。'}]
})
onBeforeUnmount(()=>{clearTimeout(copyTimer);stop()})
defineExpose({snapshot:()=>({parts:parts.value.map(locator),show:show.value,sourcesOpen:sourcesOpen.value}),stop})
</script>
<template>
  <section class="answer glass" aria-label="社区解答" data-testid="answer" :data-request-id="requestId">
    <div class="answer-head">
      <span class="spark"><Sparkles :size="20"/></span><h2>社区解答</h2>
      <span v-if="parts.length>1" class="verified">{{parts.length}} 轮对话</span>
      <span v-else-if="!busy&&count" class="verified"><BookOpenText :size="14"/>引用可查</span>
      <div class="spacer"></div>
      <button v-if="busy" class="plain" @click="stop"><Square :size="13"/>停止</button>
      <button v-else class="plain" @click="start(last.prompt,undefined,true)"><RotateCw/>重试</button>
      <button class="icon" :aria-label="show?'收起解答':'展开解答'" :aria-expanded="show" @click="show=!show"><ChevronUp v-if="show"/><ChevronDown v-else/></button>
    </div>
    <div v-show="show">
      <div ref="transcript">
        <div v-for="(p,i) in parts" :key="i" class="part" :data-testid="i?'follow-result':'initial-result'" :data-code="p.code" :data-mode="p.mode" aria-live="polite">
          <h3 v-if="p.prompt" class="turn-question"><CornerDownRight :size="17"/>{{p.prompt}}</h3>
          <p v-if="p.status&&!(busy&&p.paragraphs.length)" class="answer-status" :class="{loading:busy&&i===parts.length-1}">{{p.status}}</p>
          <aside v-for="note in commandNotes(p.prose)" :key="note.title" class="command-note" role="note">
            <TriangleAlert :size="17" aria-hidden="true"/>
            <div><strong>{{ note.title }}</strong>{{ note.body }}</div>
          </aside>
          <div class="answer-body" :class="{'starts-with-prose':p.proseFirst}">
            <MarkdownText v-if="p.prose&&p.proseFirst" class="answer-prose" id="" answer :source="p.prose" data-testid="prose" />
            <div v-if="p.paragraphs.length" class="answer-quotes">
              <p v-for="item in p.paragraphs" :key="item.source.number" class="conclusion" data-testid="paragraph">{{item.text}}<RouterLink class="citation" :to="item.source.url" :title="item.source.title">[{{item.source.number}}]</RouterLink></p>
            </div>
            <MarkdownText v-if="p.prose&&!p.proseFirst" class="answer-prose" id="" answer :source="p.prose" data-testid="prose" />
          </div>
          <p class="turn-pending" role="status" v-if="busy&&i===parts.length-1&&p.paragraphs.length&&!p.prose&&p.status">{{p.status}}</p>
          <div class="source-list" v-if="sourcesOpen&&p.paragraphs.length">
            <RouterLink v-for="{source:s} in p.paragraphs" :key="s.number" :to="s.url" data-testid="source">
              <b>[{{s.number}}]</b><span><strong>{{s.title}}</strong><small>{{s.heading||'正文'}} · 第 {{s.anchor.slice(1)}} 行 · 版本 {{s.revision}}</small></span><ArrowUpRight/>
            </RouterLink>
          </div>
        </div>
      </div>
      <div v-if="count||canAsk||hasText||parts.length>1" class="answer-foot">
        <button v-if="count" :aria-label="sourcesOpen?'收起来源':'展开来源'" class="plain" @click="sourcesOpen=!sourcesOpen">
          <BookOpenText/>{{sourcesOpen?'收起来源':'展开来源'}}<b>{{count}}</b>
        </button>
        <button v-if="hasText&&!busy" class="plain copy-answer" title="复制本轮回答" aria-label="复制本轮回答" @click="copyAnswer(last)">
          <Check v-if="copied"/><Copy v-else/><span>{{copied?'已复制':'复制回答'}}</span>
        </button>
        <button v-if="!busy&&parts.length>1" class="plain retry-turn" aria-label="重新回答最后一问" title="重新回答最后一问" @click="start(last.prompt,undefined,true)"><RotateCw/><span>重新回答</span></button>
        <span class="spacer"></span>
        <button v-if="busy&&parts.length>1" class="plain" aria-label="停止本轮生成" @click="stop"><Square/>停止生成</button>
        <button v-else-if="canAsk&&!asking" class="follow-btn" @click="openFollow"><MessageCirclePlus/>继续追问</button>
      </div>
      <form class="follow-form" v-if="canAsk&&asking" @submit.prevent="follow">
        <input ref="box" v-model="question" aria-label="追问内容" placeholder="沿着上面的回答继续问…" maxlength="300" autocomplete="off" @keydown.esc="asking=false">
        <button class="primary" aria-label="发送追问" :disabled="!question.trim()"><Send/></button>
      </form>
    </div>
  </section>
</template>
