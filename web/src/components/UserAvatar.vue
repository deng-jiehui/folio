<script setup lang="ts">
import { computed } from 'vue'
const props=defineProps<{name:string,id:number}>()
const colors=['#e5e1ef','#d7e6ec','#e7ddcf','#d7e5df','#e9dce1','#dbe1f1']
const color=computed(()=>colors[props.id%colors.length])
</script>
<template>
  <span class="avatar" :style="{backgroundColor:color}" aria-hidden="true">{{ Array.from(name||'书')[0] }}</span>
</template>
