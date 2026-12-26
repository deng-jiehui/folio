import { ref } from 'vue'
import type { Router } from 'vue-router'

// 相同网址上的再次提交也要启动新一轮，历史返回则只复查来源。
export const resubmit = ref(0)
export const standardTags=['Linux','Git','Go','容器','数据库']
export function textQuery(v:unknown) { return typeof v==='string'?v.trim():'' }
export function markSubmitted() {
  performance.clearMarks('xns-submit')
  performance.mark('xns-submit')
}
export async function search(router:Router, q:string,tag='') {
  if(!q.trim()) return
  markSubmitted()
  const target={path:'/search',query:{q:q.trim(),...(tag?{tag}:{})}}
  if(router.currentRoute.value.fullPath===router.resolve(target).fullPath) {
    resubmit.value++
    window.scrollTo({top:0})
  }else await router.push(target)
}
export function back(router:Router, fallback='/') {
  if(history.state?.back) router.back()
  else void router.push(fallback)
}
