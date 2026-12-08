<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { router } from './router'
import { lockOnExit, setOnLocked } from './api/client'
import { useVaultStore } from './stores/vault'
import { setDialogApi, type DialogOptions } from './dialog'
import AppDialog from './components/AppDialog.vue'

// client.ts 不 import router（避免循环依赖），由 App 注册全局 423 回调
const vault = useVaultStore()

let exiting = false
function handleExit() {
  if (exiting) return
  exiting = true
  // 关闭应用窗口/标签页时锁定后端会话，避免下次打开免密进入
  void lockOnExit()
}

const dlg = ref<InstanceType<typeof AppDialog>>()
const dialogState = ref<{ mode: 'prompt' | 'confirm'; options: DialogOptions } | null>(null)
let resolvePending: ((value: string | null) => void) | null = null

function settle(value: string | null) {
  const resolve = resolvePending
  resolvePending = null
  dialogState.value = null
  resolve?.(value)
}

function openDialog(mode: 'prompt' | 'confirm', options: DialogOptions): Promise<string | null> {
  // 同一时间只展示一个对话框；旧调用按取消处理
  if (resolvePending) settle(null)
  dialogState.value = { mode, options }
  return new Promise((resolve) => { resolvePending = resolve })
}

onMounted(() => {
  setDialogApi({
    prompt: (o) => openDialog('prompt', o),
    confirm: async (o) => (await openDialog('confirm', o)) !== null,
  })
  setOnLocked(() => {
    vault.groups = []
    vault.entries = []
    vault.total = 0
    vault.page = 1
    if (router.currentRoute.value.path !== '/unlock') {
      router.push('/unlock').catch(() => {})
    }
  })
  window.addEventListener('pagehide', handleExit)
  window.addEventListener('beforeunload', handleExit)
})

onUnmounted(() => {
  setDialogApi(null)
  window.removeEventListener('pagehide', handleExit)
  window.removeEventListener('beforeunload', handleExit)
})
</script>

<template>
  <router-view />
  <AppDialog
    ref="dlg"
    :open="dialogState !== null"
    :mode="dialogState?.mode ?? 'confirm'"
    :title="dialogState?.options.title ?? ''"
    :message="dialogState?.options.message"
    :field-label="dialogState?.options.fieldLabel"
    :default-value="dialogState?.options.defaultValue"
    :confirm-text="dialogState?.options.confirmText"
    :cancel-text="dialogState?.options.cancelText"
    :danger="dialogState?.options.danger"
    @confirm="settle($event)"
    @cancel="settle(null)"
  />
</template>
