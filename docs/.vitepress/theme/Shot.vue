<script setup lang="ts">
import { withBase } from 'vitepress'

const props = defineProps<{ name: string; alt: string; themed?: boolean }>()
const shots = props.themed
  ? [
      { name: props.name, look: 'shot-dark' },
      { name: `${props.name}-light`, look: 'shot-light' },
    ]
  : [{ name: props.name, look: '' }]
</script>

<template>
  <a
    v-for="shot in shots"
    :key="shot.name"
    :class="['shot', shot.look]"
    :href="withBase(`/shots/${shot.name}.webp`)"
    target="_blank"
    rel="noreferrer"
  >
    <img :src="withBase(`/shots/${shot.name}.webp`)" :alt="alt" loading="lazy" />
  </a>
</template>
