<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useQueryCache } from '@pinia/colada'
import NavComponent from './components/NavComponent.vue'
import NoticeBanner from '@/components/notice/NoticeBanner.vue'
import TelemetryBlockedDialog from '@/components/TelemetryBlockedDialog.vue'
import ServerDownScreen from '@/components/ServerDownScreen.vue'
import { useServerStatus } from '@/services/serverStatus'
import { useResolvedTheme } from '@/services/theme'
import { useCurrentUser, useRoles, useSettings } from '@/services/user'
import { useWebsocketStore } from '@/stores/WebsocketStore.ts'
import { useNotices } from '@/services/notices'
import { useDismissedNotices } from '@/services/dismissedNotices'
import { useTelemetryBlockNotice } from '@/services/telemetryBlockNotice'
import { detectTelemetryBlocked } from '@/services/telemetryBlock'
import { resolveNoticeContent } from '@/types/Notice'
import { NoticeType, type Notice } from '@/proto/franklyn/common/v1/common_pb'
import { useI18n } from 'vue-i18n'
import { toDate } from '@/lib/datetime'
import { renderNoticeMarkdown } from '@/utils/noticeMarkdown'

// Centralized theme resolution
useResolvedTheme()

const { serverDown, checking, retry } = useServerStatus()

const { data: user } = useCurrentUser()
const { data: settings } = useSettings()
const { data: noticesData } = useNotices()
const { dismissedSingleIds, dismissedTimedIds, dismissSingle, dismissTimed } = useDismissedNotices()
const { locale } = useI18n()

const noticeOrder: Record<NoticeType, number> = {
  [NoticeType.UNSPECIFIED]: 0,
  [NoticeType.ALERT]: 0,
  [NoticeType.TIMED]: 1,
  [NoticeType.SINGLE]: 2,
}

const notices = computed<Notice[]>(() => noticesData.value ?? [])

const activeNotices = computed(() => {
  const now = Date.now()
  const storedSingles = dismissedSingleIds.value
  const dismissedTimed = dismissedTimedIds.value

  return notices.value
    .filter((notice) => {
      const id = notice.id?.id ?? ''
      if (notice.type === NoticeType.SINGLE && storedSingles.has(id)) return false
      if (notice.type === NoticeType.TIMED && dismissedTimed.has(id)) return false
      if (notice.type === NoticeType.TIMED) {
        const start = toDate(notice.startTime)
        const end = toDate(notice.endTime)
        if (!start || !end) return false
        return start.getTime() <= now && now <= end.getTime()
      }
      return true
    })
    .sort((a, b) => {
      const order = noticeOrder[a.type] - noticeOrder[b.type]
      if (order !== 0) return order
      const aStart = toDate(a.startTime)?.getTime() ?? 0
      const bStart = toDate(b.startTime)?.getTime() ?? 0
      return bStart - aStart
    })
})

function dismissNotice(notice: Notice) {
  const id = notice.id?.id ?? ''
  if (notice.type === NoticeType.ALERT) return
  if (notice.type === NoticeType.TIMED) {
    dismissTimed(id)
    return
  }
  dismissSingle(id)
}

watch(
  () => settings.value?.language,
  (nextLang) => {
    if (nextLang) locale.value = nextLang
  },
  { immediate: true },
)

const { isAdmin, isTeacher } = useRoles()
const websocketStore = useWebsocketStore()

const canProctor = computed(() => user.value !== undefined && (isAdmin.value || isTeacher.value))

watch(
  canProctor,
  (allowed) => {
    if (!allowed) return
    try {
      websocketStore.connect()
    } catch (err) {
      console.error('Failed to connect proctor websocket', err)
    }
  },
  { immediate: true },
)

// Once the server is back, refetch what failed during the outage and restart the websocket.
const queryCache = useQueryCache()
watch(serverDown, (down, wasDown) => {
  if (down || !wasDown) return
  void queryCache.invalidateQueries()
  if (!canProctor.value) return
  try {
    websocketStore.reconnect()
  } catch (err) {
    console.error('Failed to reconnect proctor websocket', err)
  }
})

// Telemetry blocked detection — surface a prompt when an ad blocker silently drops
// Sentry events. Runs after mount so it never delays app boot, and is skipped once the
// user has permanently dismissed it.
const { dismissedForever, dismissForever } = useTelemetryBlockNotice()
const showTelemetryBlocked = ref(false)

onMounted(async () => {
  if (dismissedForever.value) return
  if ((await detectTelemetryBlocked()) === 'blocked') {
    showTelemetryBlocked.value = true
  }
})
</script>

<template>
  <div class="app-shell">
    <transition-group
      v-if="activeNotices.length"
      name="notice-slide"
      tag="div"
      class="notice-stack"
      :inert="serverDown"
    >
      <NoticeBanner
        v-for="notice in activeNotices"
        :key="notice.id?.id"
        :type="notice.type"
        :content-html="renderNoticeMarkdown(resolveNoticeContent(notice.content, locale))"
        :dismissible="notice.type !== NoticeType.ALERT"
        @dismiss="dismissNotice(notice)"
      />
    </transition-group>
    <NavComponent v-if="!$route.meta.hideNav" :inert="serverDown" />
    <main class="app-main" :inert="serverDown">
      <RouterView />
    </main>
    <TelemetryBlockedDialog
      :open="showTelemetryBlocked && !serverDown"
      @update:open="showTelemetryBlocked = $event"
      @dismiss-forever="dismissForever"
    />
    <ServerDownScreen v-if="serverDown" :checking="checking" @retry="retry" />
  </div>
</template>

<style scoped>
.app-shell {
  height: 100dvh;
  display: flex;
  flex-direction: column;
}

.app-main {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
}

.notice-stack {
  display: flex;
  flex-direction: column;
  gap: 0;
  width: 100%;
  box-sizing: border-box;
}

.notice-slide-enter-active,
.notice-slide-leave-active {
  transition:
    opacity 0.2s ease,
    transform 0.2s ease;
}

.notice-slide-enter-from,
.notice-slide-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

.notice-slide-leave-active {
  transition: none;
}

.notice-slide-leave-to {
  opacity: 1;
  transform: none;
}
</style>
