<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { LoaderCircle, X } from 'lucide-vue-next'
import { api, login, loginOpen, message, toast } from '../api'
const form=ref<HTMLDialogElement>()
const register=ref(false)
const sending=ref(false)
const busy=ref(false)
const email=ref('')
const code=ref('')
const password=ref('')
const nickname=ref('')
const info=ref('')
const error=ref('')
function switchTo(next:boolean) {
  register.value=next; info.value='';error.value=''
}
onMounted(()=>form.value?.showModal())
async function sendCode(){
  if(!email.value){error.value='请先输入邮箱';return}
  sending.value=true; error.value='';info.value=''
  try{
    const result=await api<{dev_code?:string}|undefined>('/auth/codes',{method:'POST',data:{account:email.value},guest:true})
    if(result?.dev_code){code.value=result.dev_code;info.value='本机演示已自动填入验证码'}
    else info.value='验证码已发送，请查看邮箱'
  } catch(err){error.value=message(err)}
  finally{sending.value=false}
}
async function enter(){
  busy.value=true;error.value=''
  try{
    if(register.value) await api('/auth/register',{method:'POST',data:{account:email.value,password:password.value,nickname:nickname.value,code:code.value},guest:true})
    await login(email.value,password.value)
    toast('欢迎来到小年书')
  }catch(err){error.value=message(err)}
  finally{busy.value=false}
}
</script>
<template>
  <dialog ref="form" class="modal glass" aria-label="账号" @close="loginOpen=false" @click.self="form?.close()">
    <form @submit.prevent="enter">
      <button type="button" class="icon close" aria-label="关闭" @click="form?.close()"><X/></button>
      <div class="brand"><img src="/leaf.svg" alt="">小年书</div>
      <div class="tabs">
        <button type="button" :class="{active:!register}" @click="switchTo(false)">登录</button>
        <button type="button" :class="{active:register}" @click="switchTo(true)">注册</button>
      </div>
      <label class="field">邮箱<input v-model.trim="email" required type="email" autocomplete="email" placeholder="输入邮箱地址"></label>
      <template v-if="register">
        <label class="field">昵称<input v-model.trim="nickname" required maxlength="32" autocomplete="nickname" placeholder="在社区使用的名字"></label>
        <div class="field"><label for="code">验证码</label><div class="row"><input id="code" v-model.trim="code" required inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" placeholder="6 位验证码"><button type="button" class="secondary" :disabled="sending" @click="sendCode">{{sending?'发送中':'获取验证码'}}</button></div></div>
      </template>
      <label class="field">密码<input v-model="password" required type="password" minlength="8" :autocomplete="register?'new-password':'current-password'" placeholder="至少 8 位"></label>
      <p v-if="error" role="alert" class="error">{{error}}</p><p v-else-if="info" class="muted">{{info}}</p>
      <button type="submit" class="primary full" :disabled="busy"><LoaderCircle v-if="busy" class="spin"/>{{register?'注册并登录':'登录小年书'}}</button>
    </form>
  </dialog>
</template>
