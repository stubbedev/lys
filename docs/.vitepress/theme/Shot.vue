<script setup lang="ts">
import { withBase } from 'vitepress'

defineProps<{ name: string; alt: string }>()
</script>

<template>
  <a class="shot" :href="withBase(`/shots/${name}.webp`)" target="_blank" rel="noreferrer">
    <img :src="withBase(`/shots/${name}.webp`)" :alt="alt" loading="lazy" />
  </a>
</template>
