<script setup lang="ts">
import { onMounted } from 'vue'
import { router } from './router'
import { setOnLocked } from './api/client'
import { useVaultStore } from './stores/vault'

// client.ts 不 import router（避免循环依赖），由 App 注册全局 423 回调
const vault = useVaultStore()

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
})
</script>

<template>
  <router-view />
</template>
