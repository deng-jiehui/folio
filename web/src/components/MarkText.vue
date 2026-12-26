<script setup lang="ts">
import {computed} from 'vue'
import {highlightParts} from '../content'
const props=defineProps<{value:string}>()
const parts=computed(()=>highlightParts(props.value))
</script>
<template><template v-for="(part,index) in parts" :key="index"><mark v-if="part.hit">{{part.text}}</mark><template v-else>{{part.text}}</template></template></template>
