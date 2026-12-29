<script setup lang="ts">
import { ref, watch } from 'vue'
import type { EntryDetail } from '../stores/vault'
import { copyWithAutoClear } from '../clipboard'
import { t, locale } from '../i18n'
import EntryForm from './EntryForm.vue'

const props = defineProps<{ entry: EntryDetail; groups: { uuid: string; name: string }[] }>()
const emit = defineEmits<{ save: [payload: Record<string, unknown>]; delete: [] }>()

const editing = ref(false)
const revealed = ref(false)
const copied = ref(false)

watch(() => props.entry.uuid, () => {
  editing.value = false
  revealed.value = false
  copied.value = false
})

async function copyPassword() {
  const seconds = Number(localStorage.getItem('copySeconds') ?? '10')
  await copyWithAutoClear(props.entry.password, seconds)
  copied.value = true
  window.setTimeout(() => { copied.value = false }, 1500)
}

function fmt(iso: string) {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString(locale.value)
}

function onSave(payload: Record<string, unknown>) {
  editing.value = false
  emit('save', payload)
}
</script>

<template>
  <section class="detail">
    <template v-if="!editing">
      <header class="detail-head">
        <div class="title-wrap">
          <h2 class="detail-title">{{ entry.title }}</h2>
          <span class="detail-group">{{ groups.find((g) => g.uuid === entry.groupUuid)?.name ?? '' }}</span>
        </div>
      </header>

      <div class="fields">
        <div class="field-row">
          <span class="field-name">{{ t('common.username') }}</span>
          <span class="field-value" :class="{ muted: !entry.username }">{{ entry.username || t('common.notSet') }}</span>
        </div>
        <div class="field-row">
          <span class="field-name">{{ t('common.url') }}</span>
          <span class="field-value" :class="{ muted: !entry.url }">{{ entry.url || t('common.notSet') }}</span>
        </div>
        <div class="field-row">
          <span class="field-name">{{ t('common.password') }}</span>
          <span class="field-value password">
            <code class="password-text">{{ entry.password ? (revealed ? entry.password : '••••••••••••') : t('common.notSet') }}</code>
            <span v-if="entry.password" class="password-actions">
              <button type="button" class="btn-sm" @click="revealed = !revealed">{{ revealed ? t('common.hide') : t('common.show') }}</button>
              <button type="button" class="btn-sm" @click="copyPassword">{{ copied ? t('common.copied') : t('common.copy') }}</button>
            </span>
          </span>
        </div>
        <div class="field-row">
          <span class="field-name">{{ t('common.notes') }}</span>
          <span class="field-value notes" :class="{ muted: !entry.notes }">{{ entry.notes || t('common.notSet') }}</span>
        </div>
      </div>

      <footer class="detail-foot">
        <div class="times">
          <span v-if="entry.modifiedAt">{{ t('detail.modifiedAt', { time: fmt(entry.modifiedAt) }) }}</span>
          <span v-if="entry.createdAt">{{ t('detail.createdAt', { time: fmt(entry.createdAt) }) }}</span>
        </div>
        <div class="actions">
          <button type="button" class="btn-primary" @click="editing = true">{{ t('common.edit') }}</button>
          <button type="button" class="btn-danger" @click="emit('delete')">{{ t('common.delete') }}</button>
        </div>
      </footer>
    </template>

    <template v-else>
      <header class="detail-head">
        <h2 class="detail-title">{{ t('detail.editTitle') }}</h2>
      </header>
      <EntryForm :entry="entry" :groups="groups" @save="onSave" @delete="emit('delete')" />
      <button type="button" class="btn-sm cancel" @click="editing = false">{{ t('common.cancel') }}</button>
    </template>
  </section>
</template>

<style scoped>
.detail {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow-y: auto;
  padding: 20px 22px;
}

.detail-head {
  margin-bottom: 18px;
}

.title-wrap {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.detail-title {
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.01em;
  word-break: break-word;
}

.detail-group {
  color: var(--muted);
  font-size: 12px;
}

.fields {
  display: flex;
  flex-direction: column;
}

.field-row {
  display: flex;
  gap: 16px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}

.field-row:first-child {
  border-top: 1px solid var(--border);
}

.field-name {
  flex: none;
  width: 64px;
  color: var(--muted);
  font-size: 12px;
  padding-top: 1px;
}

.field-value {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  word-break: break-all;
}

.field-value.muted {
  color: #9ca3af;
}

.notes {
  white-space: pre-wrap;
}

.password {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.password-text {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  word-break: break-all;
}

.password-actions {
  display: flex;
  gap: 4px;
}

.detail-foot {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  margin-top: 22px;
  flex-wrap: wrap;
}

.times {
  display: flex;
  flex-direction: column;
  gap: 2px;
  color: var(--muted);
  font-size: 11px;
}

.actions {
  display: flex;
  gap: 8px;
}

.cancel {
  align-self: flex-start;
  margin-top: 10px;
  border-color: transparent;
  background: transparent;
  color: var(--muted);
}
</style>