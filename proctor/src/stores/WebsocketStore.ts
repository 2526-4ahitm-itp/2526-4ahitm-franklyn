import { defineStore } from 'pinia'
import type { SentinelInfo } from '@/types/WebsocketPayloads.ts'
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf'
import {
  ProctorToServerSchema,
  ServerToProctorSchema,
  type ServerToProctor,
  type Session,
  type Thumbnail,
} from '@/proto/franklyn/ws/v1/messages_pb'
import { uuid } from '@/services/rpc'
import { useKeycloakStore } from './KeycloakStore'
import {
  applySnapshot,
  mergeJournals,
  pruneJournal,
  type PresenceMark,
  type SentinelJournal,
} from '@/lib/presenceTimeline'

export const PAGE_SIZE = 6
export const MAX_RECONNECT_ATTEMPTS = 5
export const RECONNECT_DELAY_MS = 3000

export type SentinelProfile = 'HIGH' | 'MEDIUM' | 'LOW'
export type ProctoringViewMode = 'grid' | 'slideshow'

const JOURNAL_STORAGE_KEY = 'franklyn.sentinel.journal'
const ONLINE_STORAGE_KEY = 'franklyn.sentinel.online'
const LEGACY_STORAGE_KEYS = ['franklyn.sentinel.departures']
const JOURNAL_RETENTION_MS = 30 * 24 * 60 * 60 * 1000

// Register rejections that a reconnect cannot fix: bad request, unauthorized, exam not found,
// and the policy violation close for a missing register message.
const FATAL_CLOSE_CODES = new Set([1008, 4400, 4403, 4404])

// The server crashes on a malformed session id, so only well-formed UUIDs are ever sent.
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

type ProctorToServerInit = MessageInitShape<typeof ProctorToServerSchema>

function sessionName(session: Session): string {
  const user = session.user
  if (!user) return session.sessionId?.id.slice(0, 8) ?? ''
  return [user.givenName, user.familyName].filter(Boolean).join(' ') || user.preferredUsername
}

function toBase64(bytes: Uint8Array): string {
  let binary = ''
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(binary)
}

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
  // Highest frame index shown per session; frames may arrive out of order.
  const frameIndexBySentinel = new Map<string, number>()
  // Subscriptions and other messages may only be sent once the server approved the register.
  let registered = false
  let enabled = false
  const examSentinelIds = ref<Set<string> | null>(null)
  const sentinelJournal = ref<SentinelJournal>(parseJournal(readStorage(JOURNAL_STORAGE_KEY)))
  const presenceKnown = ref(false)
  let receivedInitialSentinels = false

  const { keycloak } = useKeycloakStore()

  let reconnectTimeout: ReturnType<typeof setTimeout> | null = null
  let reconnectAttempts = 0
  let currentPin: number | null = null

  // The server needs the exam pin in the register message, so the socket only opens once
  // both connect() was called and a pin is known.
  function connect(): void {
    enabled = true
    if (socket.value || currentPin === null) return

    const token = keycloak.token
    if (token === undefined) {
      throw new Error('Keycloak token cannot be undefined')
    }
    const pin = currentPin

    const ws = new WebSocket('/api/ws/proctor')
    ws.binaryType = 'arraybuffer'

    ws.addEventListener('open', () => {
      ws.send(
        toBinary(
          ProctorToServerSchema,
          create(ProctorToServerSchema, {
            payloadOneof: { case: 'register', value: { jwt: token, pin } },
          }),
        ),
      )
    })

    ws.addEventListener('message', (event) => {
      if (socket.value !== ws) return
      if (!(event.data instanceof ArrayBuffer)) {
        console.error('Received non-binary websocket message', event.data)
        return
      }
      let message: ServerToProctor
      try {
        message = fromBinary(ServerToProctorSchema, new Uint8Array(event.data))
      } catch (e) {
        console.error('Failed to decode websocket message', e)
        return
      }
      const payload = message.payloadOneof
      switch (payload.case) {
        case 'registerApproveProctor':
          reconnectAttempts = 0
          registered = true
          // Subscriptions are per connection: replay all of them after (re)connecting.
          for (const id of subscribedSentinels) sendSubscription(id, true)
          break
        case 'updateSessions':
          updateLocalSentinels(
            payload.value.sessions.flatMap((session) =>
              session.sessionId
                ? [{ sentinelId: session.sessionId.id, name: sessionName(session) }]
                : [],
            ),
          )
          break
        case 'thumbnail':
          updateFrame(payload.value)
          break
        case 'error':
          console.error(
            `Websocket server error (code: ${payload.value.code}): ${payload.value.message}`,
          )
          break
        default:
          break
      }
    })

    ws.addEventListener('close', (event) => {
      if (socket.value === ws) {
        socket.value = null
        registered = false
        presenceKnown.value = false
        receivedInitialSentinels = false
        frameIndexBySentinel.clear()
      } else {
        return
      }
      if (event.code === 1000) return
      if (FATAL_CLOSE_CODES.has(event.code)) {
        console.error(`WebSocket registration rejected (code: ${event.code}). Not reconnecting.`)
        return
      }
      console.error(`WebSocket closed unexpectedly (code: ${event.code}). Attempting reconnect...`)
      handleReconnect()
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

  async function disconnect(): Promise<void> {
    if (reconnectTimeout) {
      clearTimeout(reconnectTimeout)
      reconnectTimeout = null
    }
    reconnectAttempts = 0
    currentPin = null
    enabled = false
    registered = false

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
    frameIndexBySentinel.clear()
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
        frameIndexBySentinel.delete(existing)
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

  function sendMessage(message: ProctorToServerInit): void {
    const ws = socket.value
    if (!ws || !registered || ws.readyState !== WebSocket.OPEN) return
    ws.send(toBinary(ProctorToServerSchema, create(ProctorToServerSchema, message)))
  }

  function sendSubscription(sentinelId: string, subscribe: boolean): void {
    if (!UUID_PATTERN.test(sentinelId)) {
      console.error('Refusing to send malformed session id', sentinelId)
      return
    }
    const value = { sessionId: uuid(sentinelId) }
    sendMessage({
      payloadOneof: subscribe
        ? { case: 'subscribeToSession', value }
        : { case: 'unsubscribeFromSession', value },
    })
  }

  // Unsent subscriptions are not lost: the set is replayed once the register is approved.
  function subscribeToSentinel(sentinelId: string): void {
    if (subscribedSentinels.has(sentinelId)) {
      return
    }
    subscribedSentinels.add(sentinelId)
    sendSubscription(sentinelId, true)
  }

  function revokeSubscription(sentinelId: string): void {
    if (!subscribedSentinels.has(sentinelId)) {
      return
    }
    subscribedSentinels.delete(sentinelId)
    frameIndexBySentinel.delete(sentinelId)
    sendSubscription(sentinelId, false)
  }

  // TODO(ws-migration): the new websocket API has no stream quality profiles (old
  // proctor.set-profile HIGH/MEDIUM/LOW); kept as a no-op so callers stay unchanged.
  function setProfile(sentinelId: string, profile: SentinelProfile): void {
    void sentinelId
    void profile
  }

  // The pin is part of the register message: a new pin means a new connection.
  function setPin(pin: number): void {
    if (pin === currentPin) return
    currentPin = pin
    const ws = socket.value
    if (ws) {
      socket.value = null
      registered = false
      presenceKnown.value = false
      receivedInitialSentinels = false
      frameIndexBySentinel.clear()
      ws.close(1000)
    }
    if (!enabled) return
    try {
      connect()
    } catch (e) {
      console.error('Failed to connect proctor websocket', e)
    }
  }

  function updateFrame(thumbnail: Thumbnail): void {
    const sentinelId = thumbnail.sessionId?.id
    if (!sentinelId || !subscribedSentinels.has(sentinelId)) return
    const lastIndex = frameIndexBySentinel.get(sentinelId)
    if (lastIndex !== undefined && thumbnail.index <= lastIndex) return
    frameIndexBySentinel.set(sentinelId, thumbnail.index)
    framesBySentinel[sentinelId] = toBase64(thumbnail.data)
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

  // TODO(ws-migration): slideshow used to stream the slide on screen at HIGH and its
  // neighbours at LOW via proctor.set-profile; the new websocket API has no profiles.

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
    disconnect,
    prevPage,
    nextPage,
    prevSlide,
    nextSlide,
    setViewMode,
  }
})
