<script setup lang="ts">
import { computed } from 'vue'
import { LockKeyhole } from 'lucide-vue-next'
import type { Card } from '../types'
import { relative } from '../api'
import { excerptText } from '../content'
import MarkText from './MarkText.vue'
import UserAvatar from './UserAvatar.vue'
import MediaImage from './MediaImage.vue'
import Reactions from './Reactions.vue'
const props=defineProps<{post:Card,compact?:boolean}>()
const body=computed(()=>props.post.highlight?.body ? excerptText(props.post.highlight.body, props.post.description || '') : props.post.description)
</script>
<template>
  <article class="post-card glass" :class="{compact}" data-testid="post-card" :data-id="post.id">
    <RouterLink :to="'/post/'+post.id" class="card-content">
      <MediaImage v-if="post.cover_url" :src="post.cover_url" :id="post.id" class="cover"/>
      <div class="post-copy">
        <h3><LockKeyhole v-if="post.visibility==='private'" :size="15"/><MarkText v-if="post.highlight?.title" :value="post.highlight.title"/><template v-else>{{post.title}}</template></h3>
        <p v-if="body" class="excerpt"><MarkText v-if="post.highlight?.body" :value="body"/><template v-else>{{body}}</template></p>
      </div>
    </RouterLink>
    <div v-if="post.tags?.length" class="tag-line">
      <RouterLink v-for="tag in post.tags.slice(0,3)" :key="tag" :to="{path:'/',query:{tag}}"><span>#</span> {{tag}}</RouterLink>
    </div>
    <div class="card-footer">
      <RouterLink :to="'/user/'+post.author.id" class="author">
        <UserAvatar :name="post.author.nickname" :id="post.author.id"/><b>{{post.author.nickname}}</b>
      </RouterLink>
      <time :datetime="post.published_at||undefined">{{relative(post.published_at)}}</time>
      <Reactions :post="post"/>
    </div>
  </article>
</template>
