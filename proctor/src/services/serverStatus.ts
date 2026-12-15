import { readonly, ref, type Ref } from 'vue'

const HEALTH_URL = '/api/q/health'
const UP_INTERVAL_MS = 15_000
const DOWN_INTERVAL_MS = 5_000

const serverDown = ref(false)
const checking = ref(false)
let timer: ReturnType<typeof setTimeout> | null = null
let started = false

async function probe(): Promise<boolean> {
  try {
    const res = await fetch(HEALTH_URL, { cache: 'no-store' })
    return res.ok
  } catch {
    return false
  }
}

async function check(): Promise<void> {
  if (checking.value) return
  checking.value = true
  if (timer) clearTimeout(timer)
  serverDown.value = !(await probe())
  checking.value = false
  timer = setTimeout(check, serverDown.value ? DOWN_INTERVAL_MS : UP_INTERVAL_MS)
}

export function useServerStatus(): {
  serverDown: Readonly<Ref<boolean>>
  checking: Readonly<Ref<boolean>>
  retry: () => Promise<void>
} {
  if (!started) {
    started = true
    void check()
    window.addEventListener('online', () => void check())
    window.addEventListener('offline', () => (serverDown.value = true))
  }
  return { serverDown: readonly(serverDown), checking: readonly(checking), retry: check }
}
