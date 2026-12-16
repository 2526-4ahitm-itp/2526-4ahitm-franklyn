import { readonly, ref, type Ref } from 'vue'
import { BACKEND_HEALTH_URL } from '@/services/telemetryBlock'

interface ServerStatusApi {
  serverDown: Readonly<Ref<boolean>>
  checking: Readonly<Ref<boolean>>
  retry: () => Promise<void>
}

const UP_INTERVAL_MS = 15_000
const DOWN_INTERVAL_MS = 5_000
const CONFIRM_INTERVAL_MS = 1_000
const PROBE_TIMEOUT_MS = 5_000
// A single dropped probe does not block the app; the next one has to fail too.
const FAILURE_THRESHOLD = 2

const serverDown = ref(false)
const checking = ref(false)
let failures = 0
let timer: ReturnType<typeof setTimeout> | null = null
let started = false

async function probe(): Promise<boolean> {
  try {
    const res = await fetch(BACKEND_HEALTH_URL, {
      cache: 'no-store',
      signal: AbortSignal.timeout(PROBE_TIMEOUT_MS),
    })
    return res.ok
  } catch {
    return false
  }
}

function schedule() {
  if (timer) clearTimeout(timer)
  let delay = UP_INTERVAL_MS
  if (serverDown.value) delay = DOWN_INTERVAL_MS
  else if (failures > 0) delay = CONFIRM_INTERVAL_MS
  timer = setTimeout(() => void check(), delay)
}

async function check(): Promise<void> {
  if (checking.value) return
  checking.value = true
  // Offline wins over a probe that was already in flight when the network dropped.
  const ok = (await probe()) && navigator.onLine
  failures = ok ? 0 : failures + 1
  serverDown.value = failures >= FAILURE_THRESHOLD
  checking.value = false
  schedule()
}

function markOffline() {
  failures = Math.max(failures, FAILURE_THRESHOLD)
  serverDown.value = true
  if (!checking.value) schedule()
}

export function useServerStatus(): ServerStatusApi {
  if (!started) {
    started = true
    void check()
    window.addEventListener('online', () => void check())
    window.addEventListener('offline', markOffline)
  }
  return { serverDown: readonly(serverDown), checking: readonly(checking), retry: check }
}
