<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import type { EntryDetail } from '../stores/vault'
import { copyWithAutoClear } from '../clipboard'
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
    <div class="field">
      <label for="entry-group">分组</label>
      <select id="entry-group" v-model="form.groupUuid">
        <option v-for="g in groups" :key="g.uuid" :value="g.uuid">{{ g.name }}</option>
      </select>
    </div>
    <div class="field">
      <label for="entry-title">标题</label>
      <input id="entry-title" data-testid="title" v-model="form.title" required />
    </div>
    <div class="field">
      <label for="entry-username">用户名</label>
      <input id="entry-username" data-testid="username" v-model="form.username" />
    </div>
    <div class="field">
      <label for="entry-url">网址</label>
      <input id="entry-url" data-testid="url" v-model="form.url" />
    </div>
    <div class="field">
      <label for="entry-password">密码</label>
      <div class="password-row">
        <input id="entry-password" data-testid="password" v-model="form.password" :type="show ? 'text' : 'password'" />
        <button type="button" title="显示/隐藏密码" @click="show = !show">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z" />
            <circle cx="12" cy="12" r="2.8" />
          </svg>
          <span>{{ show ? '隐藏' : '显示' }}</span>
        </button>
        <button type="button" title="复制密码" @click="copyPassword">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="9" y="9" width="11" height="11" rx="2" />
            <path d="M5 15V6a2 2 0 0 1 2-2h9" />
          </svg>
          <span>复制</span>
        </button>
      </div>
    </div>
    <PasswordGenerator @use="form.password = $event" />
    <div class="field">
      <label for="entry-notes">备注</label>
      <textarea id="entry-notes" v-model="form.notes" rows="4"></textarea>
    </div>
    <div class="actions">
      <button type="submit" class="btn-primary">保存</button>
      <button v-if="entry" type="button" class="btn-danger" @click="emit('delete')">删除</button>
    </div>
  </form>
</template>

<style scoped>
.entry-form {
  display: flex;
  flex-direction: column;
}

.password-row {
  display: flex;
  gap: 6px;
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
  display: flex;
  gap: 8px;
  margin-top: 6px;
  padding-top: 14px;
  border-top: 1px solid var(--border);
}
</style>