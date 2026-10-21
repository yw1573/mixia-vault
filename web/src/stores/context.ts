import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api, setCSRFToken } from '../api/client'

export interface User { id: string; name: string; type: string }
export interface VaultStatus {
  exists: boolean
  unlocked: boolean
  entryCount: number
  groupCount: number
}
interface ContextResponse {
  user: User
  vault: VaultStatus
  csrfToken: string
  idleTimeoutSeconds: number
}

export const useContextStore = defineStore('context', () => {
  const user = ref<User>()
  const vault = ref<VaultStatus>({ exists: false, unlocked: false, entryCount: 0, groupCount: 0 })
  const csrf = ref('')
  const idleTimeout = ref(0)

  async function load() {
    const res = await api<ContextResponse>('/context')
    user.value = res.user
    vault.value = res.vault
    csrf.value = res.csrfToken
    idleTimeout.value = res.idleTimeoutSeconds
    setCSRFToken(res.csrfToken)
    return res
  }

  return { user, vault, csrf, idleTimeout, load }
})
