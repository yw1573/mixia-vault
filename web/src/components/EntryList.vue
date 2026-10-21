<script setup lang="ts">
import type { EntrySummary } from '../stores/vault'
defineProps<{ entries: EntrySummary[] }>()
const emit = defineEmits<{ select: [uuid: string] }>()
</script>

<template>
  <ul class="entry-list">
    <li v-for="e in entries" :key="e.uuid" data-testid="entry-row">
      <button @click="emit('select', e.uuid)">
        <strong>{{ e.title }}</strong>
        <span>{{ e.username }}</span>
        <span>{{ e.url }}</span>
      </button>
    </li>
  </ul>
</template>
