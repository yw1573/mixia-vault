import { onMounted, onUnmounted, ref } from 'vue'
import { api } from '../api/client'

// 每秒刷新一次，倒计时逐秒递减
const TICK_MS = 1000

export function useIdleCountdown() {
  const idleSeconds = ref(120)
  const lastActivity = ref(Date.now())
  const now = ref(Date.now())
  const expired = ref(false)
  let timer: number | undefined

  // 用户操作即视为活动；节流到 1 秒，避免高频事件刷屏
  let lastMark = 0
  function markActivity() {
    const t = Date.now()
    if (t - lastMark < 1000) return
    lastMark = t
    lastActivity.value = t
    now.value = t
    expired.value = false
  }

  const events = ['pointerdown', 'keydown', 'wheel', 'touchstart', 'focusin'] as const

  onMounted(async () => {
    for (const e of events) window.addEventListener(e, markActivity, { passive: true })
    try {
      const st = await api<{ idleTimeoutSeconds: number }>('/settings')
      idleSeconds.value = st.idleTimeoutSeconds
    } catch { /* 读取失败保留默认值 */ }
    markActivity()
    timer = window.setInterval(() => {
      now.value = Date.now()
      if (remainingSeconds() === 0) expired.value = true
    }, TICK_MS)
  })

  onUnmounted(() => {
    for (const e of events) window.removeEventListener(e, markActivity)
    if (timer) window.clearInterval(timer)
  })

  // 剩余秒数（不低于 0）
  function remainingSeconds(): number {
    const elapsed = Math.floor((now.value - lastActivity.value) / 1000)
    return Math.max(0, idleSeconds.value - elapsed)
  }

  // 已消耗比例 0..100
  function progressPercent(): number {
    if (idleSeconds.value <= 0) return 0
    return Math.min(100, Math.max(0, 100 - (remainingSeconds() / idleSeconds.value) * 100))
  }

  // 按剩余比例着色：剩余 >50% 绿、25%–50% 黄、<25% 红
  function stateClass(): string {
    const r = remainingSeconds() / Math.max(1, idleSeconds.value)
    if (r > 0.5) return 'ok'
    if (r > 0.25) return 'warn'
    return 'danger'
  }

  // 始终以秒显示，不换算为分:秒
  function formatRemaining(): string {
    return `${remainingSeconds()}s`
  }

  return { idleSeconds, expired, remainingSeconds, progressPercent, stateClass, formatRemaining, markActivity }
}
