import {createApp} from 'vue'
import {createRouter, createWebHistory} from 'vue-router'
import App from './App.vue'
import ExploreView from './views/ExploreView.vue'
import { checkModerator } from './api'
import './styles/base.css'
import './styles/feed.css'
import './styles/writing.css'

const router=createRouter({
  history:createWebHistory(),
  routes:[
    {name:'home',path:'/',component:ExploreView},
    {name:'search',path:'/search',component:ExploreView},
    {name:'post',path:'/post/:id',component:()=>import('./views/PostView.vue')},
    {name:'write',path:'/write/:id?',component:()=>import('./views/EditorView.vue')},
    {name:'user',path:'/user/:id',component:()=>import('./views/ProfileView.vue')},
    {name:'me',path:'/me/:section?',component:()=>import('./views/ProfileView.vue')},
    {name:'admin',path:'/admin',component:()=>import('./views/AdminView.vue')},
    {path:'/:pathMatch(.*)*',redirect:'/'},
  ],
  scrollBehavior(to,_from,saved) {
    if(to.hash||saved) return false
    return {top:0}
  },
})
router.afterEach(to=>{
  const titles:Record<string,string>={home:'技术社区',post:'帖子详情',write:'创作中心',me:'个人空间',user:'个人主页',admin:'社区治理'}
  document.title=(to.query.q? String(to.query.q).slice(0,50):titles[String(to.name)]||'搜索')+' · 小年书'
})
createApp(App).use(router).mount('#app')
void checkModerator()
