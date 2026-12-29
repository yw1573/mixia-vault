<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import type { Group } from '../stores/vault'
import EntryForm from './EntryForm.vue'
import { t } from '../i18n'

const props = defineProps<{ open: boolean; groups: Group[]; defaultGroupUuid?: string }>()
const emit = defineEmits<{ save: [payload: Record<string, unknown>]; cancel: [] }>()
const cardEl = ref<HTMLElement>()

// 打开时把焦点移入卡片，Escape 才能稳定命中
watch(() => props.open, async (open) => {
  if (!open) return
  await nextTick()
  cardEl.value?.focus()
})
</script>

<template>
  <div
    v-if="open"
    class="entry-dialog-overlay"
    data-testid="entry-dialog"
    @keydown.esc="emit('cancel')"
    @click.self="emit('cancel')"
  >
    <div
      ref="cardEl"
      class="entry-dialog-card"
      role="dialog"
      aria-modal="true"
      aria-labelledby="entry-dialog-title"
      tabindex="-1"
    >
      <h2 id="entry-dialog-title" class="entry-dialog-title">{{ t('vault.newEntry') }}</h2>
      <div class="entry-dialog-body">
        <EntryForm :groups="groups" :default-group-uuid="defaultGroupUuid" @save="emit('save', $event)" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.entry-dialog-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(16, 24, 40, 0.35);
}

.entry-dialog-card {
  display: flex;
  flex-direction: column;
  width: 520px;
  max-width: 100%;
  max-height: 85vh;
  padding: 16px 20px;
  background: var(--panel);
  border-radius: 10px;
  box-shadow: var(--shadow-lg);
  outline: none;
}

.entry-dialog-body {
  min-height: 0;
  overflow-y: auto;
}

.entry-dialog-title {
  margin-bottom: 10px;
  font-size: 16px;
  font-weight: 600;
}
</style>
