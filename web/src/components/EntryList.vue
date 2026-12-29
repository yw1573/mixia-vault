<script setup lang="ts">
import type { EntrySummary } from '../stores/vault'
import { t } from '../i18n'
defineProps<{ entries: EntrySummary[]; selected?: string }>()
const emit = defineEmits<{ select: [uuid: string] }>()
</script>

<template>
  <ul class="entry-list">
    <li v-for="e in entries" :key="e.uuid" data-testid="entry-row">
      <button
        type="button"
        class="entry-row"
        :class="{ active: selected === e.uuid }"
        @click="emit('select', e.uuid)"
      >
        <span class="entry-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
            <rect x="4" y="10" width="16" height="10" rx="2" />
            <path d="M8 10V7a4 4 0 0 1 8 0v3" />
          </svg>
        </span>
        <span class="entry-text">
          <span class="entry-title">{{ e.title }}</span>
          <span class="entry-meta">{{ e.username || e.url || t('entryList.unsetUsername') }}</span>
        </span>
      </button>
    </li>
  </ul>
</template>

<style scoped>
.entry-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.entry-row {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  height: 44px;
  padding: 0 12px;
  border: none;
  border-radius: 0;
  background: transparent;
  text-align: left;
  justify-content: flex-start;
}

.entry-row:hover:not(:disabled) {
  background: #f5f6f8;
}

.entry-row.active {
  background: var(--primary-soft);
}

.entry-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  flex: none;
  border-radius: var(--radius);
  background: #eef1f5;
  color: #64748b;
}

.entry-row.active .entry-icon {
  background: #d8e5fd;
  color: var(--primary-text);
}

.entry-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}

.entry-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.entry-row.active .entry-title {
  color: var(--primary-text);
}

.entry-meta {
  font-size: 11px;
  color: var(--muted);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.entry-row + .entry-row {
  border-top: none;
}
</style>