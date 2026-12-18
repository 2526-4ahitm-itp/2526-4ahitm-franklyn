import { defineStore } from 'pinia'
import type { ProctorMessage, ServerMessage, SentinelInfo } from '@/types/WebsocketPayloads.ts'
import { isServerMessage } from '@/types/WebsocketPayloads.ts'
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { useKeycloakStore } from './KeycloakStore'
import {
  applySnapshot,
  mergeJournals,
  pruneJournal,
  type PresenceMark,
  type SentinelJournal,
} from '@/lib/presenceTimeline'
import {
  CURRENT_API_VERSION,
  MIN_API_VERSION,
  formatApiVersion,
  isCompatibleWithServer,
} from '@/lib/apiVersion'
import { fetchServerInfo, isLegacyServer, type ServerInfo } from '@/services/serverInfo'
import { i18n } from '@/i18n'

export const PAGE_SIZE = 6
export const MAX_RECONNECT_ATTEMPTS = 5
export const RECONNECT_DELAY_MS = 3000

export type SentinelProfile = 'HIGH' | 'MEDIUM' | 'LOW'
export type ProctoringViewMode = 'grid' | 'slideshow'

const JOURNAL_STORAGE_KEY = 'franklyn.sentinel.journal'
const ONLINE_STORAGE_KEY = 'franklyn.sentinel.online'
const LEGACY_STORAGE_KEYS = ['franklyn.sentinel.departures']
const JOURNAL_RETENTION_MS = 30 * 24 * 60 * 60 * 1000

function isMark(value: unknown): value is PresenceMark {
  if (typeof value !== 'object' || value === null) return false
  const mark = value as Record<string, unknown>
  return typeof mark.at === 'number' && Number.isFinite(mark.at) && typeof mark.exact === 'boolean'
}

function parseJournal(raw: string | null): SentinelJournal {
  if (!raw) return {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return {}
    const journal: SentinelJournal = {}
    for (const [id, value] of Object.entries(parsed)) {
      if (typeof value !== 'object' || value === null) continue
      const entry = value as Record<string, unknown>
      journal[id] = {
        ...(isMark(entry.joined) && { joined: entry.joined }),
        ...(isMark(entry.left) && { left: entry.left }),
      }
    }
    return pruneJournal(journal, Date.now() - JOURNAL_RETENTION_MS)
  } catch (err) {
    console.error('Failed to parse sentinel journal', err)
    return {}
  }
}

function readStorage(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function loadOnlineIds(): Set<string> {
  try {
    const parsed: unknown = JSON.parse(readStorage(ONLINE_STORAGE_KEY) ?? '[]')
    return new Set(
      Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === 'string') : [],
    )
  } catch {
    return new Set()
  }
}

function persistPresence(journal: SentinelJournal, onlineIds: Set<string>): SentinelJournal {
  const merged = mergeJournals(parseJournal(readStorage(JOURNAL_STORAGE_KEY)), journal)
  try {
    localStorage.setItem(JOURNAL_STORAGE_KEY, JSON.stringify(merged))
    localStorage.setItem(ONLINE_STORAGE_KEY, JSON.stringify([...onlineIds]))
    for (const key of LEGACY_STORAGE_KEYS) localStorage.removeItem(key)
  } catch (err) {
    console.error('Failed to persist sentinel journal', err)
  }
  return merged
}

export const useWebsocketStore = defineStore('websocketStore', () => {
  const sentinelList = ref<SentinelInfo[]>([])
  const currentPage = ref(0)
  const viewMode = ref<ProctoringViewMode>('grid')
  const slideIndex = ref(0)
  const framesBySentinel = reactive<Record<string, string>>({})
  const subscribedSentinels = reactive(new Set<string>())
  const socket = shallowRef<WebSocket | null>(null)
  const messageQueue: string[] = []
  const examSentinelIds = ref<Set<string> | null>(null)
  const sentinelJournal = ref<SentinelJournal>(parseJournal(readStorage(JOURNAL_STORAGE_KEY)))
  const presenceKnown = ref(false)
  let receivedInitialSentinels = false

  const { keycloak } = useKeycloakStore()

  let reconnectTimeout: ReturnType<typeof setTimeout> | null = null
  let reconnectAttempts = 0
  let currentPin: number | null = null
  let pendingNegotiation: symbol | null = null
  let apiIncompatible = false

  function connect(): void {
    if (socket.value || pendingNegotiation) return

    const token = keycloak.token
    if (token === undefined) {
      throw new Error('Keycloak token cannot be undefined')
    }

    const negotiation = Symbol('api-negotiation')
    pendingNegotiation = negotiation
    void negotiateThenOpen(negotiation, token)
  }

  async function negotiateThenOpen(negotiation: symbol, tokenBeforeFetch: string): Promise<void> {
    let serverInfo: ServerInfo
    try {
      serverInfo = await fetchServerInfo()
    } catch (e) {
      if (pendingNegotiation !== negotiation) return
      pendingNegotiation = null
      console.error('Failed to fetch server API version', e)
      handleReconnect()
      return
    }
    if (pendingNegotiation !== negotiation) return
    pendingNegotiation = null

    apiIncompatible = !isCompatibleWithServer(serverInfo.minApiVersion, serverInfo.apiVersion)
    if (apiIncompatible) {
      window.alert(
        i18n.global.t('api_version.incompatible', {
          proctor: `${formatApiVersion(MIN_API_VERSION)}–${formatApiVersion(CURRENT_API_VERSION)}`,
          server: `${serverInfo.minApiVersion}–${serverInfo.apiVersion}`,
        }),
      )
      return
    }
    openSocket(keycloak.token ?? tokenBeforeFetch)
  }

  function openSocket(token: string): void {
    const ws = new WebSocket('/api/ws/proctor')

    ws.addEventListener('open', () => {
      reconnectAttempts = 0
      const proctorRegister: ProctorMessage = {
        type: 'proctor.register',
        payload: {
          auth: token,
          ...(!isLegacyServer.value && {
            minApiVersion: formatApiVersion(MIN_API_VERSION),
            apiVersion: formatApiVersion(CURRENT_API_VERSION),
          }),
        },
        timestamp: Math.floor(Date.now() / 1000),
      }
      ws.send(JSON.stringify(proctorRegister))
      if (currentPin !== null) setPin(currentPin)
      while (messageQueue.length > 0) {
        // eslint-disable-next-line @typescript-eslint/no-non-null-assertion
        ws.send(messageQueue.shift()!)
      }
    })

    ws.addEventListener('message', (event) => {
      try {
        const parsed = JSON.parse(event.data)
        if (!isServerMessage(parsed)) {
          console.error('Received malformed websocket message', parsed)
          return
        }
        const requestResult: ServerMessage = parsed
        if (requestResult.type === 'server.update-sentinels') {
          updateLocalSentinels(requestResult.payload.sentinels)
        } else if (requestResult.type === 'server.frame') {
          updateFrames(requestResult.payload.frames)
        }
      } catch (e) {
        console.error('Failed to parse websocket message', e)
      }
    })

    ws.addEventListener('close', (event) => {
      if (socket.value === ws) {
        socket.value = null
        presenceKnown.value = false
        receivedInitialSentinels = false
      }
      if (event.code !== 1000 && !apiIncompatible) {
        console.error(
          `WebSocket closed unexpectedly (code: ${event.code}). Attempting reconnect...`,
        )
        handleReconnect()
      }
    })

    socket.value = ws
  }

  function handleReconnect(): void {
    if (reconnectTimeout) return
    if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
      console.error('Max WebSocket reconnect attempts reached. Stopping reconnection.')
      return
    }
    reconnectTimeout = setTimeout(() => {
      reconnectTimeout = null
      reconnectAttempts++
      try {
        connect()
      } catch (e) {
        console.error('Reconnect failed, retrying...', e)
        handleReconnect()
      }
    }, RECONNECT_DELAY_MS)
  }

  // Retries may have given up during a long outage; start over with a fresh budget.
  function reconnect(): void {
    if (reconnectTimeout) {
      clearTimeout(reconnectTimeout)
      reconnectTimeout = null
    }
    reconnectAttempts = 0
    connect()
  }

  async function disconnect(): Promise<void> {
    if (reconnectTimeout) {
      clearTimeout(reconnectTimeout)
      reconnectTimeout = null
    }
    reconnectAttempts = 0
    currentPin = null
    pendingNegotiation = null

    const ws = socket.value
    if (ws) {
      socket.value = null
      if (ws.readyState !== WebSocket.CLOSED && ws.readyState !== WebSocket.CLOSING) {
        await new Promise<void>((resolve) => {
          ws.addEventListener('close', () => resolve(), { once: true })
          ws.close()
        })
      }
    }
    sentinelList.value = []
    for (const key of Object.keys(framesBySentinel)) {
      // eslint-disable-next-line @typescript-eslint/no-dynamic-delete
      delete framesBySentinel[key]
    }
    subscribedSentinels.clear()
    messageQueue.length = 0
    presenceKnown.value = false
    receivedInitialSentinels = false
  }

  function prevPage(): void {
    if (currentPage.value > 0) {
      currentPage.value--
    }
  }

  function nextPage(): void {
    if (currentPage.value < totalPages.value - 1) {
      currentPage.value++
    }
  }

  // The slide follows the student, not the position: remember who is on screen so a roster
  // change can find them again at their new index.
  let slideAnchorId: string | null = null

  function showSlide(index: number): void {
    slideIndex.value = index
    slideAnchorId = examSentinels.value[index]?.sentinelId ?? null
  }

  function prevSlide(): void {
    const count = examSentinels.value.length
    if (count === 0) return
    showSlide((slideIndex.value - 1 + count) % count)
  }

  function nextSlide(): void {
    const count = examSentinels.value.length
    if (count === 0) return
    showSlide((slideIndex.value + 1) % count)
  }

  function setViewMode(mode: ProctoringViewMode): void {
    viewMode.value = mode
  }

  function updateLocalSentinels(newSentinels: SentinelInfo[]): void {
    const newIds = new Set(newSentinels.map((s) => s.sentinelId))
    const existingIds = new Set(sentinelList.value.map((s) => s.sentinelId))
    const toAdd = newSentinels.filter((s) => !existingIds.has(s.sentinelId))
    recordSnapshot(newIds)
    sentinelList.value = sentinelList.value.filter((e) => newIds.has(e.sentinelId))
    sentinelList.value.push(...toAdd)
    for (const existing of Object.keys(framesBySentinel)) {
      if (!newIds.has(existing)) {
        // eslint-disable-next-line @typescript-eslint/no-dynamic-delete
        delete framesBySentinel[existing]
      }
    }
  }

  function recordSnapshot(newIds: Set<string>): void {
    const previousIds = receivedInitialSentinels
      ? new Set(sentinelList.value.map((s) => s.sentinelId))
      : loadOnlineIds()
    const next = applySnapshot(
      sentinelJournal.value,
      previousIds,
      newIds,
      Date.now(),
      receivedInitialSentinels,
    )
    sentinelJournal.value = persistPresence(next, newIds)
    receivedInitialSentinels = true
    presenceKnown.value = true
  }

  if (typeof window !== 'undefined') {
    window.addEventListener('storage', (event) => {
      if (event.key !== JOURNAL_STORAGE_KEY) return
      sentinelJournal.value = mergeJournals(sentinelJournal.value, parseJournal(event.newValue))
    })
  }

  function setExamFilter(sentinelIds: string[] | null): void {
    examSentinelIds.value = sentinelIds ? new Set(sentinelIds) : null
  }

  function sendMessage(message: ProctorMessage): void {
    if (!socket.value) return

    if (socket.value.readyState === WebSocket.OPEN) {
      socket.value.send(JSON.stringify(message))
    } else if (socket.value.readyState === WebSocket.CONNECTING) {
      messageQueue.push(JSON.stringify(message))
    }
  }

  function subscribeToSentinel(sentinelId: string): void {
    if (subscribedSentinels.has(sentinelId)) {
      return
    }
    subscribedSentinels.add(sentinelId)
    sendMessage({
      type: 'proctor.subscribe',
      payload: { sentinelId },
      timestamp: Math.floor(Date.now() / 1000),
    })
    setProfile(sentinelId, 'LOW')
  }

  function revokeSubscription(sentinelId: string): void {
    if (!subscribedSentinels.has(sentinelId)) {
      return
    }
    subscribedSentinels.delete(sentinelId)
    sendMessage({
      type: 'proctor.revoke-subscription',
      payload: { sentinelId },
      timestamp: Math.floor(Date.now() / 1000),
    })
  }

  function setProfile(sentinelId: string, profile: SentinelProfile): void {
    sendMessage({
      type: 'proctor.set-profile',
      payload: { sentinelId, profile },
      timestamp: Math.floor(Date.now() / 1000),
    })
  }

  function setPin(pin: number): void {
    currentPin = pin
    if (socket.value?.readyState !== WebSocket.OPEN) return
    sendMessage({
      type: 'proctor.set-pin',
      payload: { pin },
      timestamp: Math.floor(Date.now() / 1000),
    })
  }

  function updateFrames(frames: { sentinelId: string; data: string }[]): void {
    for (const frame of frames) {
      framesBySentinel[frame.sentinelId] = frame.data
    }
  }

  const onlineSentinelIds = computed<Set<string>>(
    () => new Set(sentinelList.value.map((s) => s.sentinelId)),
  )

  const examSentinels = computed<SentinelInfo[]>(() => {
    const filter = examSentinelIds.value
    return filter ? sentinelList.value.filter((s) => filter.has(s.sentinelId)) : []
  })

  const totalPages = computed<number>(() => {
    return Math.max(1, Math.ceil(examSentinels.value.length / PAGE_SIZE))
  })

  const pagedSentinels = computed<SentinelInfo[]>(() => {
    const start = currentPage.value * PAGE_SIZE
    return examSentinels.value.slice(start, start + PAGE_SIZE)
  })

  watch(totalPages, (nextTotal) => {
    if (currentPage.value > nextTotal - 1) {
      currentPage.value = Math.max(0, nextTotal - 1)
    }
  })

  const slideSentinel = computed<SentinelInfo | null>(
    () => examSentinels.value[slideIndex.value] ?? null,
  )

  // Only when the student on screen is gone does the slide fall back to the clamped position.
  watch(examSentinels, (list) => {
    const anchored =
      slideAnchorId === null ? -1 : list.findIndex((s) => s.sentinelId === slideAnchorId)
    showSlide(anchored !== -1 ? anchored : Math.min(slideIndex.value, Math.max(0, list.length - 1)))
  })

  // Subscribed sentinels: the current page in grid mode; in slideshow mode the current slide
  // plus its neighbours, so stepping back or forward already has a frame to show.
  const subscribedTargets = computed<SentinelInfo[]>(() => {
    if (viewMode.value === 'grid') return pagedSentinels.value
    const list = examSentinels.value
    const count = list.length
    if (count === 0) return []
    const indices = new Set([
      (slideIndex.value - 1 + count) % count,
      slideIndex.value,
      (slideIndex.value + 1) % count,
    ])
    return [...indices].flatMap((i) => (list[i] ? [list[i]] : []))
  })

  function syncSubscriptions(targets: SentinelInfo[]): void {
    const targetIds = new Set(targets.map((s) => s.sentinelId))
    for (const id of [...subscribedSentinels]) {
      if (!targetIds.has(id)) revokeSubscription(id)
    }
    for (const sentinel of targets) {
      subscribeToSentinel(sentinel.sentinelId)
    }
  }

  // Switching modes starts from scratch: drop every subscription, then subscribe the new set.
  watch(
    [subscribedTargets, viewMode] as const,
    ([targets, mode], previous) => {
      if (previous && previous[1] !== mode) {
        for (const id of [...subscribedSentinels]) revokeSubscription(id)
      }
      syncSubscriptions(targets)
    },
    { immediate: true },
  )

  // In slideshow mode only the slide on screen streams at HIGH; its neighbours stay LOW.
  watch(
    () => [viewMode.value, slideSentinel.value?.sentinelId] as const,
    ([mode, currentId], previous) => {
      if (mode !== 'slideshow' || !currentId) return
      const [prevMode, prevId] = previous ?? []
      if (prevMode === 'slideshow' && prevId && prevId !== currentId) {
        if (subscribedSentinels.has(prevId)) setProfile(prevId, 'LOW')
      }
      if (prevMode !== mode || prevId !== currentId) setProfile(currentId, 'HIGH')
    },
    { immediate: true },
  )

  return {
    currentPage,
    totalPages,
    pagedSentinels,
    pageSize: PAGE_SIZE,
    viewMode,
    slideIndex,
    slideSentinel,
    examSentinelCount: computed(() => examSentinels.value.length),
    framesBySentinel,
    onlineSentinelIds,
    sentinelJournal,
    presenceKnown,
    setExamFilter,
    setProfile,
    setPin,
    connect,
    reconnect,
    disconnect,
    prevPage,
    nextPage,
    prevSlide,
    nextSlide,
    setViewMode,
  }
})
