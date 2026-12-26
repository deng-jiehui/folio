<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Bookmark, ChevronDown, Compass, FilePenLine, LogOut, Menu, NotebookPen, ShieldCheck, UserRound, X } from 'lucide-vue-next'
import { user, loginOpen, logout, moderator, notice, requireUser } from './api'
import AuthDialog from './components/AuthDialog.vue'
import SearchBox from './components/SearchBox.vue'
import UserAvatar from './components/UserAvatar.vue'
const route=useRoute()
const router=useRouter()
const menu=ref(false)
const compact=ref(false)
const home=computed(()=>route.name==='home')
const headerSearch=computed(()=>!home.value||compact.value)
function scroll(){compact.value=window.scrollY>250}
function keys(event:KeyboardEvent){
  if(event.key==='Escape') menu.value=false
  if(event.key!=='/'||event.altKey||event.ctrlKey||event.metaKey||document.querySelector('dialog[open]'))return
  if((event.target as HTMLElement)?.closest('input,textarea,[contenteditable=true]'))return
  event.preventDefault()
  document.querySelector<HTMLInputElement>('.search-bar input')?.focus()
}
function outside(event:Event){
  if(!(event.target as HTMLElement)?.closest('.account-area')) menu.value=false
}
watch(()=>route.fullPath,()=>menu.value=false)
onMounted(()=>{
  scroll()
  window.addEventListener('scroll',scroll,{passive:true})
  window.addEventListener('keydown',keys)
  window.addEventListener('pointerdown',outside)
})
onUnmounted(()=>{
  window.removeEventListener('scroll',scroll)
  window.removeEventListener('keydown',keys)
  window.removeEventListener('pointerdown',outside)
})
async function exit(){
  menu.value=false
  await logout()
  await router.push('/')
}
function guard(e:MouseEvent) {
  if(!requireUser()){menu.value=false;e.preventDefault()}
}
</script>
<template>
  <header class="topbar" :class="{compact:headerSearch}">
    <div class="shell nav-inner">
      <RouterLink to="/" class="brand" aria-label="小年书首页"><img src="/leaf.svg" alt=""><span>小年书</span></RouterLink>
      <nav class="nav-links" v-if="!headerSearch" aria-label="社区导航">
        <RouterLink to="/" class="active"><Compass/>发现</RouterLink>
        <RouterLink to="/me/favorites" @click.capture="guard"><Bookmark/>收藏</RouterLink>
        <RouterLink to="/me/drafts" @click.capture="guard"><NotebookPen/>草稿箱</RouterLink>
      </nav>
      <SearchBox v-else />
      <div class="nav-actions">
        <RouterLink class="primary write-btn" aria-label="发帖" to="/write" @click.capture="guard"><FilePenLine/><span>发帖</span></RouterLink>
        <div class="account-area">
          <button v-if="user" class="profile-toggle" :aria-expanded="menu" aria-label="个人菜单" @click="menu=!menu">
            <UserAvatar :name="user.nickname" :id="user.id"/><ChevronDown :size="15"/>
          </button>
          <button v-else class="login-btn" @click="loginOpen=true">登录</button>
          <button v-if="!user" class="icon mobile-menu" aria-label="菜单" @click="menu=!menu"><X v-if="menu"/><Menu v-else/></button>
          <div v-if="menu" class="dropdown glass">
            <RouterLink to="/me" @click.capture="guard"><UserRound/>{{user?.nickname||'个人主页'}}</RouterLink>
            <RouterLink to="/me/favorites" @click.capture="guard"><Bookmark/>我的收藏</RouterLink>
            <RouterLink to="/me/drafts" @click.capture="guard"><NotebookPen/>草稿箱</RouterLink>
            <RouterLink v-if="moderator" to="/admin"><ShieldCheck/>社区治理</RouterLink>
            <button v-if="user" @click="exit"><LogOut/>退出登录</button>
          </div>
        </div>
      </div>
    </div>
  </header>
  <main class="shell content">
    <RouterView v-slot="{Component}">
      <component :is="Component" :key="route.name==='post'?route.params.id:undefined"/>
    </RouterView>
  </main>
  <AuthDialog v-if="loginOpen"/>
  <Transition name="fade"><div class="toast" v-if="notice" role="status">{{notice}}</div></Transition>
</template>
