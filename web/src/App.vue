<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { router } from './router'
import { lockOnExit, setOnLocked } from './api/client'
import { useVaultStore } from './stores/vault'

// client.ts 不 import router（避免循环依赖），由 App 注册全局 423 回调
const vault = useVaultStore()

let exiting = false
function handleExit() {
  if (exiting) return
  exiting = true
  // 关闭应用窗口/标签页时锁定后端会话，避免下次打开免密进入
  void lockOnExit()
}

onMounted(() => {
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
  window.removeEventListener('pagehide', handleExit)
  window.removeEventListener('beforeunload', handleExit)
})
</script>

<template>
  <router-view />
</template>
