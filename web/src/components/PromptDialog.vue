<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { X } from 'lucide-vue-next'
const modal=ref<HTMLDialogElement>()
const title=ref('')
const content=ref('')
const reason=ref('')
const needReason=ref(false)
let settle:(s:string|null)=>void
async function ask(name:string,detail:string,required=false) {
  title.value=name;content.value=detail;reason.value='';needReason.value=required
  await nextTick()
  modal.value?.showModal()
  return new Promise<string|null>(r=>settle=r)
}
function close(ok=false){
  if(ok && needReason.value && !reason.value.trim()) return
  modal.value?.close()
  settle(ok?reason.value.trim():null)
}
defineExpose({ask})
</script>
<template>
  <dialog ref="modal" class="modal glass" :aria-label="title" @cancel.prevent="close()">
    <form @submit.prevent="close(true)">
      <button type="button" class="icon close" aria-label="取消" @click="close()"><X/></button>
      <h2>{{title}}</h2><p>{{content}}</p>
      <label class="field" v-if="needReason">原因<textarea v-model="reason" required maxlength="300" rows="4" placeholder="请具体说明原因" /></label>
      <div class="row end"><button class="secondary" type="button" @click="close()">返回</button><button class="primary" type="submit" :disabled="needReason&&!reason.trim()">确认{{title}}</button></div>
    </form>
  </dialog>
</template>
