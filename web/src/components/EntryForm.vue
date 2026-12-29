<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import type { EntryDetail } from '../stores/vault'
import { copyWithAutoClear } from '../clipboard'
import { t } from '../i18n'
import PasswordGenerator from './PasswordGenerator.vue'

const props = defineProps<{ entry?: EntryDetail; groups: { uuid: string; name: string }[]; defaultGroupUuid?: string }>()
const emit = defineEmits<{ save: [payload: Record<string, unknown>]; delete: [] }>()
const show = ref(false)
const form = reactive({
  groupUuid: props.entry?.groupUuid ?? (props.defaultGroupUuid || props.groups[0]?.uuid || ''),
  title: props.entry?.title ?? '',
  username: props.entry?.username ?? '',
  url: props.entry?.url ?? '',
  password: props.entry?.password ?? '',
  notes: props.entry?.notes ?? '',
})

watch(() => props.entry, (e) => {
  if (!e) return
  form.groupUuid = e.groupUuid
  form.title = e.title
  form.username = e.username
  form.url = e.url
  form.password = e.password
  form.notes = e.notes
}, { immediate: true })

// 深链/刷新进入时 groups 后到，补默认分组（弹窗场景优先用当前选中分组）
watch(() => props.groups, () => {
  if (!form.groupUuid) form.groupUuid = props.defaultGroupUuid || props.groups[0]?.uuid || ''
}, { immediate: true })

function submit() {
  emit('save', { ...form })
}

async function copyPassword() {
  const seconds = Number(localStorage.getItem('copySeconds') ?? '10')
  await copyWithAutoClear(form.password, seconds)
}
</script>

<template>
  <form class="entry-form" @submit.prevent="submit">
    <label class="f-label" for="entry-group">{{ t('common.group') }}</label>
    <select id="entry-group" v-model="form.groupUuid">
      <option v-for="g in groups" :key="g.uuid" :value="g.uuid">{{ g.name }}</option>
    </select>

    <label class="f-label" for="entry-title">{{ t('common.title') }}</label>
    <input id="entry-title" data-testid="title" v-model="form.title" required />

    <label class="f-label" for="entry-username">{{ t('common.username') }}</label>
    <input id="entry-username" data-testid="username" v-model="form.username" />

    <label class="f-label" for="entry-url">{{ t('common.url') }}</label>
    <input id="entry-url" data-testid="url" v-model="form.url" />

    <label class="f-label" for="entry-password">{{ t('common.password') }}</label>
    <div class="password-row">
      <input id="entry-password" data-testid="password" v-model="form.password" :type="show ? 'text' : 'password'" />
      <button type="button" :title="t('entryForm.togglePasswordTitle')" @click="show = !show">
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z" />
          <circle cx="12" cy="12" r="2.8" />
        </svg>
        <span>{{ show ? t('common.hide') : t('common.show') }}</span>
      </button>
      <button type="button" :title="t('entryForm.copyPasswordTitle')" @click="copyPassword">
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="9" y="9" width="11" height="11" rx="2" />
          <path d="M5 15V6a2 2 0 0 1 2-2h9" />
        </svg>
        <span>{{ t('common.copy') }}</span>
      </button>
    </div>

    <PasswordGenerator class="gen-slot" @use="form.password = $event" />

    <label class="f-label" for="entry-notes">{{ t('common.notes') }}</label>
    <textarea id="entry-notes" v-model="form.notes" rows="3"></textarea>

    <div class="actions">
      <button type="submit" class="btn-primary">{{ t('common.save') }}</button>
      <button v-if="entry" type="button" class="btn-danger" @click="emit('delete')">{{ t('common.delete') }}</button>
    </div>
  </form>
</template>

<style scoped>
.entry-form {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  align-items: start;
  gap: 8px;
}

.f-label {
  display: flex;
  align-items: center;
  height: var(--control-h);
  font-size: 12px;
  color: var(--muted);
}

.gen-slot {
  grid-column: 1 / -1;
}

.password-row {
  display: flex;
  gap: 6px;
  min-width: 0;
}

.password-row input {
  flex: 1;
}

.password-row button span {
  display: none;
}

@media (min-width: 640px) {
  .password-row button span {
    display: inline;
  }
}

.actions {
  grid-column: 1 / -1;
  display: flex;
  gap: 8px;
  margin-top: 4px;
  padding-top: 12px;
  border-top: 1px solid var(--border);
}
</style>
