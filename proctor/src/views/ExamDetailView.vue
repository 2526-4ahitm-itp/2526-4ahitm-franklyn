<script setup lang="ts">
import UiButton from '@/components/ui/Button.vue'
import UiCard from '@/components/ui/Card.vue'
import UiBadge from '@/components/ui/Badge.vue'
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useExam, useOpenExam, useStartExam, useEndExam } from '@/services/exams'
import { describeError } from '@/services/rpc'
import {
  compareStudentsByName,
  groupSessionsByStudent,
  nameSessions,
  useExamSessions,
  useGenerateSentinelVideo,
} from '@/services/sessions'
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from 'reka-ui'
import type { ExamSession } from '@/services/sessions'
import { examStateColor, examStateTranslated } from '@/lib/examState'
import { ExamState } from '@/proto/franklyn/common/v1/common_pb'
import type { Timestamp } from '@bufbuild/protobuf/wkt'
import { formatExamDate, formatExamTimeRange, toDate } from '@/lib/datetime'
import { downloadSentinelVideo } from '@/lib/videoDownload'
import { useExamEvents } from '@/services/examEvents'

defineOptions({
  name: 'ExamDetailView',
})

const route = useRoute()
const router = useRouter()
const { t, d } = useI18n()

const examId = route.params.id as string

const { data: examData } = useExam(examId)
const sessionsQuery = useExamSessions(examId)
const sessions = computed<ExamSession[]>(() => sessionsQuery.data.value ?? [])
const generateVideoMutation = useGenerateSentinelVideo(examId)

const transitionError = ref('')

// sentinelIds that the user triggered download for (awaiting DONE)
const pendingDownloads = ref(new Set<string>())

const hasPendingVideos = computed(() => sessions.value.some((s) => s.videoStatus === 'PENDING'))

// Poll while any video is PENDING
let pollInterval: ReturnType<typeof setInterval> | null = null

function startPolling() {
  if (pollInterval) return
  pollInterval = setInterval(() => sessionsQuery.refetch(), 2000)
}

function stopPolling() {
  if (pollInterval) {
    clearInterval(pollInterval)
    pollInterval = null
  }
}

watch(hasPendingVideos, (pending) => {
  if (pending) startPolling()
  else stopPolling()
})

// Auto-download when DONE and pendingDownload was set
watch(sessions, (next) => {
  for (const s of next) {
    if (s.videoStatus === 'DONE' && pendingDownloads.value.has(s.sentinelId)) {
      pendingDownloads.value.delete(s.sentinelId)
      void downloadSentinelVideo(s.sentinelId, buildFilename(s.sentinelId))
    }
  }
})

onBeforeUnmount(stopPolling)

function formatLong(value: Timestamp | undefined): string {
  const date = toDate(value)
  return date ? d(date, 'long') : t('common.not_set')
}

const examState = computed(() => examData.value?.state ?? ExamState.UNSPECIFIED)
const examEnded = computed(() => examState.value === ExamState.ENDED)

const sessionList = computed(() => nameSessions(sessions.value))
// Kept for its side effect: refetches sessions when unknown sentinels come online.
useExamEvents(examId)

// Child rows are ordered by their displayed session number (sessionIndex).
const studentGroups = computed(() =>
  groupSessionsByStudent(sessions.value)
    .sort(compareStudentsByName)
    .map((group) => ({
      ...group,
      sessions: [...group.sessions].sort((a, b) => a.sessionIndex - b.sessionIndex),
    })),
)

function buildFilename(sentinelId: string): string {
  const s = sessions.value.find((x) => x.sentinelId === sentinelId)
  const lastName = s?.user?.familyName ?? ''
  const firstName = s?.user?.givenName ?? ''
  const exam = (examData.value?.title ?? sentinelId)
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
  const baseName =
    ([lastName, firstName].filter(Boolean).join('_') || s?.user?.preferredUsername) ?? sentinelId
  const idx = sessionList.value.find((x) => x.sentinelId === sentinelId)?.sessionIndex ?? 0
  const namePart = idx === 0 ? baseName : `${baseName}_(${idx})`
  return `${namePart}_${exam}.mp4`
}

async function downloadSessions(targets: ExamSession[]) {
  if (!examEnded.value) return
  for (const s of targets.filter((x) => x.videoStatus === 'DONE')) {
    await downloadSentinelVideo(s.sentinelId, buildFilename(s.sentinelId))
  }
  const toGenerate = targets.filter((x) => x.videoStatus === null || x.videoStatus === 'FAILED')
  for (const [i, s] of toGenerate.entries()) {
    try {
      await generateVideoMutation.mutateAsync(s.sentinelId)
      pendingDownloads.value.add(s.sentinelId)
    } catch (e) {
      console.error('Failed to generate video', s.sentinelId, e)
    }
    if (i < toGenerate.length - 1) {
      await new Promise((resolve) => setTimeout(resolve, 1000))
    }
  }
}

function downloadState(targets: ExamSession[]) {
  return {
    pending: targets.some((x) => x.videoStatus === 'PENDING'),
    classes: {
      'btn-not-generated': targets.some((x) => !x.videoStatus || x.videoStatus === 'FAILED'),
      'btn-generated': targets.every((x) => x.videoStatus === 'DONE'),
    },
  }
}

const { mutateAsync: openExamMutation, isLoading: opening } = useOpenExam()
const { mutateAsync: startExamMutation, isLoading: starting } = useStartExam()
const { mutateAsync: endExamMutation, isLoading: ending } = useEndExam()
const transitioning = computed(() => opening.value || starting.value || ending.value)

async function transition(run: (id: string) => Promise<unknown>) {
  transitionError.value = ''
  try {
    await run(examId)
  } catch (e) {
    console.error('Failed to change exam state', e)
    transitionError.value = describeError(e, t('exams.errors.update_failed'))
  }
}

const copied = ref(false)

async function copyUuid() {
  if (examData.value?.id) {
    await navigator.clipboard.writeText(examData.value.id.id)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  }
}
</script>

<template>
  <div class="view-management" v-if="examData">
    <header class="top-bar">
      <div class="header-main">
        <button
          class="back-btn"
          :aria-label="t('detail.back_exams')"
          @click="router.push({ name: 'home' })"
        >
          <svg
            width="20"
            height="20"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
          >
            <path d="M19 12H5M12 19l-7-7 7-7" />
          </svg>
        </button>
        <h1>{{ examData.title }}</h1>
        <UiBadge :color="examStateColor(examState)">{{ examStateTranslated(examState) }}</UiBadge>
      </div>
      <div class="header-meta">
        <span class="meta-item">PIN {{ examData.pin }}</span>
        <template v-if="formatExamDate(examData.startTime)">
          <span class="meta-divider">·</span>
          <span class="meta-item">{{ formatExamDate(examData.startTime) }}</span>
        </template>
        <template v-if="formatExamTimeRange(examData.startTime, examData.endTime)">
          <span class="meta-divider">·</span>
          <span class="meta-item">{{
            formatExamTimeRange(examData.startTime, examData.endTime)
          }}</span>
        </template>
        <span class="meta-divider">·</span>
        <i
          class="bi meta-item copy-btn"
          :class="[copied ? 'bi-clipboard-check copied' : 'bi-clipboard']"
          tabindex="0"
          role="button"
          :aria-label="t('detail.copy_uuid')"
          :title="copied ? t('detail.copied') : t('detail.copy_uuid')"
          @click="copyUuid"
          @keydown.enter.prevent="copyUuid"
          @keydown.space.prevent="copyUuid"
        ></i>
      </div>
    </header>

    <div class="dashboard-layout">
      <!-- Left: Students -->
      <UiCard class="sessions-card">
        <h3>{{ t('detail.students') }}</h3>
        <p v-if="!examEnded" class="download-notice">
          <i class="bi bi-info-circle"></i>
          {{ t('detail.download_after_exam') }}
        </p>
        <div class="session-list">
          <CollapsibleRoot
            v-for="student in studentGroups"
            :key="student.studentId"
            class="student-group"
          >
            <div class="session-row">
              <CollapsibleTrigger
                v-if="student.sessions.length > 1"
                class="session-toggle"
                :aria-label="t('detail.show_sessions')"
              >
                <i class="bi bi-chevron-right session-chevron"></i>
                <span class="session-name">{{ student.name }}</span>
                <span class="session-count">({{ student.sessions.length }})</span>
              </CollapsibleTrigger>
              <span v-else class="session-name">{{ student.name }}</span>
              <UiButton
                variant="secondary"
                :class="downloadState(student.sessions).classes"
                :disabled="!examEnded || downloadState(student.sessions).pending"
                :title="!examEnded ? t('detail.download_after_exam') : undefined"
                @click="downloadSessions(student.sessions)"
              >
                <span v-if="downloadState(student.sessions).pending" class="spinner"></span>
                {{ student.sessions.length > 1 ? t('detail.download_all') : t('detail.download') }}
              </UiButton>
            </div>
            <CollapsibleContent v-if="student.sessions.length > 1" class="session-children">
              <div
                v-for="session in student.sessions"
                :key="session.sentinelId"
                class="session-row"
              >
                <span class="session-name">
                  {{ t('detail.session') }} {{ session.sessionIndex + 1 }}
                </span>
                <UiButton
                  variant="secondary"
                  :class="downloadState([session]).classes"
                  :disabled="!examEnded || downloadState([session]).pending"
                  :title="!examEnded ? t('detail.download_after_exam') : undefined"
                  @click="downloadSessions([session])"
                >
                  <span v-if="downloadState([session]).pending" class="spinner"></span>
                  {{ t('detail.download') }}
                </UiButton>
              </div>
            </CollapsibleContent>
          </CollapsibleRoot>
        </div>
      </UiCard>

      <!-- Right: Details + Actions -->
      <div class="right-panel">
        <UiCard class="info-card">
          <h3>{{ t('detail.details') }}</h3>
          <div class="info-row">
            <span class="info-label">{{ t('exams.wizard.start_time') }}</span>
            <span class="info-value">{{ formatLong(examData.startTime) }}</span>
          </div>
          <div class="info-row">
            <span class="info-label">{{ t('exams.wizard.end_time') }}</span>
            <span class="info-value">{{ formatLong(examData.endTime) }}</span>
          </div>
          <div class="info-row">
            <span class="info-label">{{ t('detail.status') }}</span>
            <UiBadge :color="examStateColor(examState)">{{
              examStateTranslated(examState)
            }}</UiBadge>
          </div>
        </UiCard>

        <UiCard class="actions-card">
          <h3>{{ t('detail.actions') }}</h3>
          <div class="action-buttons">
            <UiButton block variant="secondary" @click="router.push(`/proctoring/${examId}`)">
              {{ t('detail.proctoring') }}
            </UiButton>
            <UiButton
              block
              variant="secondary"
              :disabled="!examEnded"
              :title="!examEnded ? t('detail.download_after_exam') : undefined"
              @click="downloadSessions(sessions)"
            >
              {{ t('detail.download_all') }}
            </UiButton>
            <UiButton
              v-if="examState === ExamState.SCHEDULED"
              block
              variant="primary"
              :disabled="transitioning"
              @click="transition(openExamMutation)"
            >
              {{ t('detail.open') }}
            </UiButton>
            <UiButton
              v-if="examState === ExamState.OPEN"
              block
              variant="primary"
              :disabled="transitioning"
              @click="transition(startExamMutation)"
            >
              {{ t('detail.start') }}
            </UiButton>
            <UiButton
              v-if="examState === ExamState.LIVE"
              block
              variant="primary"
              :disabled="transitioning"
              @click="transition(endExamMutation)"
            >
              {{ t('detail.end') }}
            </UiButton>
            <p v-if="transitionError" class="transition-error" role="alert">
              {{ transitionError }}
            </p>
          </div>
        </UiCard>
      </div>
    </div>
  </div>
  <div v-else class="view-management loading-state">
    <p>{{ t('detail.loading') }}</p>
  </div>
</template>

<style scoped>
.view-management {
  padding: var(--space-8) var(--space-10);
  width: min(95%, var(--body-base-width));
  margin: 0 auto;
}

.top-bar {
  margin-bottom: var(--space-8);
}

.header-main {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  margin-bottom: var(--space-2);
}

.header-meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  color: var(--text-secondary);
  font-size: var(--text-sm);
}

.back-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: var(--space-8);
  height: var(--space-8);
  border: none;
  background: var(--bg-subtle);
  padding: 0;
  border-radius: var(--radius-md);
  color: var(--text-secondary);
  cursor: pointer;
  transition: background 0.15s;
}
.back-btn:hover {
  background: var(--border-default);
  color: var(--text-primary);
}

h1 {
  font-size: 1.25rem;
  font-weight: 500;
  color: var(--text-primary);
  letter-spacing: -0.01em;
}

.copy-btn {
  cursor: pointer;
  transition: color 0.15s;
}

.copy-btn:hover {
  color: var(--primary);
}

.copy-btn.copied {
  color: var(--success);
}
.dashboard-layout {
  display: grid;
  grid-template-columns: 1fr 320px;
  gap: var(--space-5);
  align-items: start;
}
/* Sessions Card */
.sessions-card h3,
.info-card h3,
.actions-card h3 {
  margin: 0 0 var(--space-4);
  font-size: 1rem;
  font-weight: 600;
  color: var(--text-primary);
}
.session-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}
.session-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
  background: var(--bg-subtle);
}
.session-toggle {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.session-chevron {
  color: var(--text-secondary);
  transition: transform 0.15s;
}

.student-group[data-state='open'] .session-chevron {
  transform: rotate(90deg);
}

.session-count {
  color: var(--text-secondary);
}

.session-children[data-state='open'] {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  margin: var(--space-2) 0 0 var(--space-5);
}

.session-name {
  font-size: 0.9rem;
  color: var(--text-primary);
  font-weight: 500;
}
/* Right Panel */
.right-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
.info-row {
  display: flex;
  justify-content: space-between;
  padding: var(--space-2) 0;
  border-bottom: 1px solid var(--border-default);
}

.info-row:last-child {
  border-bottom: none;
}

.transition-error {
  margin: 0;
  white-space: pre-line;
  color: var(--error);
  font-size: 0.85rem;
}

.info-label {
  color: var(--text-secondary);
  font-size: 0.875rem;
}

.info-value {
  color: var(--text-primary);
  font-size: 0.875rem;
  font-weight: 500;
}

.action-buttons {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}
.loading-state {
  text-align: center;
  color: var(--text-secondary);
  font-size: 1rem;
  margin-top: var(--space-12);
}

.btn-generated {
  border-color: var(--primary) !important;
  color: var(--primary) !important;
}

.download-notice {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 0.875rem;
  font-weight: 500;
  color: var(--warning);
  background: var(--alert-warning-bg);
  border: 1px solid var(--warning);
  border-radius: 8px;
  padding: 10px 14px;
  margin: 0 0 16px;
}

.spinner {
  display: inline-block;
  width: 12px;
  height: 12px;
  border: 2px solid currentColor;
  border-top-color: transparent;
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
  flex-shrink: 0;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
