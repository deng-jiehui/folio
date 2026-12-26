<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Block } from '../types'
import { renderMarkdown } from '../markdown'
import { imagePath } from '../content'
import { request,toast } from '../api'
const props=defineProps<{id:string,source?:string,answer?:boolean,blocks?:Block[],highlight?:string}>()
const root=ref<HTMLElement>()
const html=computed(()=>{
  if(!props.blocks)return renderMarkdown(props.source||'',props.id,props.answer)
  return props.blocks.filter(b=>/^L\d+$/.test(b.anchor)).map(b=>
    '<section id="'+b.anchor+'" class="passage'+(b.anchor===props.highlight?' current':'')+'">'+renderMarkdown(b.text,props.id)+'</section>'
  ).join('')
})
watch(html,async (_html,_,cleanup)=>{
  const controller=new AbortController()
  const blobs:string[]=[]
  cleanup(()=>{controller.abort();blobs.forEach(path=>URL.revokeObjectURL(path))})
  await nextTick()
  const images=root.value?.querySelectorAll<HTMLImageElement>('img[data-image]')
  if(!images || controller.signal.aborted)return
  for(const el of images){
    const path=imagePath(el.dataset.image||'',props.id)
    if(!path) continue
    try{
      const res=await request(path.slice(7),{signal:controller.signal})
      const blob=await res.blob()
      if(controller.signal.aborted)return
      if(blob.size>8*1024*1024)continue
      const url=URL.createObjectURL(blob)
      blobs.push(url)
      el.src=url
    }catch{el.alt='图片已失效或暂不可用'}
  }
},{immediate:true})
async function copy(event:MouseEvent){
  const button=(event.target as HTMLElement).closest<HTMLButtonElement>('button[data-copy]')
  const code=button?.closest('.code-card')?.querySelector('code')?.textContent
  if(!button||!code)return
  try{
    await navigator.clipboard.writeText(code)
    button.textContent='已复制'
    setTimeout(()=>button.textContent='复制',1800)
  }catch{toast('当前页面不允许复制，请选中代码手动复制')}
}
</script>
<template><div class="prose" ref="root" @click="copy" v-html="html"></div></template>
