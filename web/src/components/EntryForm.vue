<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import type { EntryDetail } from '../stores/vault'
import { copyWithAutoClear } from '../clipboard'
import PasswordGenerator from './PasswordGenerator.vue'

const props = defineProps<{ entry?: EntryDetail; groups: { uuid: string; name: string }[] }>()
const emit = defineEmits<{ save: [payload: Record<string, unknown>]; delete: [] }>()
const show = ref(false)
const form = reactive({
  groupUuid: props.entry?.groupUuid ?? props.groups[0]?.uuid ?? '',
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

// 深链/刷新进入时 groups 后到，补默认分组
watch(() => props.groups, () => {
  if (!form.groupUuid && props.groups[0]) form.groupUuid = props.groups[0].uuid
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
    <label>分组
      <select v-model="form.groupUuid">
        <option v-for="g in groups" :key="g.uuid" :value="g.uuid">{{ g.name }}</option>
      </select>
    </label>
    <label>标题 <input data-testid="title" v-model="form.title" required /></label>
    <label>用户名 <input data-testid="username" v-model="form.username" /></label>
    <label>网址 <input data-testid="url" v-model="form.url" /></label>
    <label>密码
      <span class="password-row">
        <input data-testid="password" v-model="form.password" :type="show ? 'text' : 'password'" />
        <button type="button" @click="show = !show">{{ show ? '隐藏' : '显示' }}</button>
        <button type="button" @click="copyPassword">复制</button>
      </span>
    </label>
    <PasswordGenerator @use="form.password = $event" />
    <label>备注 <textarea v-model="form.notes" rows="4"></textarea></label>
    <div class="actions">
      <button type="submit">保存</button>
      <button v-if="entry" type="button" class="danger" @click="emit('delete')">删除</button>
    </div>
  </form>
</template>
