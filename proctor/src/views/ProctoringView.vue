<script setup lang="ts">
import { useWebsocketStore } from '@/stores/WebsocketStore.ts'
import UiButton from '@/components/ui/Button.vue'
import UiCard from '@/components/ui/Card.vue'
import ExpandedSentinelOverlay from '@/components/ExpandedSentinelOverlay.vue'
import { storeToRefs } from 'pinia'
import { ref, computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useExam } from '@/services/exams'
import { useExamEvents } from '@/services/examEvents'
import {
  NumberFieldDecrement,
  NumberFieldIncrement,
  NumberFieldInput,
  NumberFieldRoot,
  TabsContent,
  TabsList,
  TabsRoot,
  TabsTrigger,
} from 'reka-ui'
import type { ProctoringViewMode } from '@/stores/WebsocketStore.ts'

defineOptions({
  name: 'ProctoringView',
})

const route = useRoute()
const store = useWebsocketStore()
const {
  currentPage,
  totalPages,
  pagedSentinels,
  framesBySentinel,
  viewMode,
  slideIndex,
  slideSentinel,
  examSentinelCount,
  onlineSentinelIds,
  presenceKnown,
} = storeToRefs(store)
const { setProfile, setExamFilter, setPin, prevPage, nextPage, prevSlide, nextSlide, setViewMode } =
  store
const { t, d } = useI18n()
const activeTab = ref('students')
const panelOpen = ref(true)

const examId = computed(() => route.params.id as string | undefined)

const { data: examData } = useExam(() => examId.value ?? '')
const { students, sentinelIds, events, currentStudentCount, peakStudentCount } = useExamEvents(
  () => examId.value ?? '',
)

const examPin = computed(() => examData.value?.pin ?? null)
const examTitle = computed(() => examData.value?.title ?? '')

const DEFAULT_SLIDESHOW_SECONDS = 5
const MIN_SLIDESHOW_SECONDS = 1
const MAX_SLIDESHOW_SECONDS = 600

const slideshowSeconds = ref<number | undefined>(DEFAULT_SLIDESHOW_SECONDS)
const slideshowPlaying = ref(true)

// While the field is being cleared/typed, keep the last sane value running.
const effectiveSlideshowSeconds = computed(() => {
  const value = slideshowSeconds.value
  if (value === undefined || !Number.isFinite(value)) return DEFAULT_SLIDESHOW_SECONDS
  return Math.min(MAX_SLIDESHOW_SECONDS, Math.max(MIN_SLIDESHOW_SECONDS, value))
})

let slideshowTimer: ReturnType<typeof setTimeout> | null = null

function clearSlideshowTimer() {
  if (slideshowTimer) {
    clearTimeout(slideshowTimer)
    slideshowTimer = null
  }
}

// Restarting on every slide change means a manual step also gets the full interval. Students
// joining or leaving must not restart it, so only the student on screen and whether there is
// anything to rotate are watched, not the index or the count.
watch(
  [
    viewMode,
    slideshowPlaying,
    effectiveSlideshowSeconds,
    () => slideSentinel.value?.sentinelId,
    () => examSentinelCount.value >= 2,
  ],
  () => {
    clearSlideshowTimer()
    if (viewMode.value !== 'slideshow' || !slideshowPlaying.value) return
    if (examSentinelCount.value < 2) return
    slideshowTimer = setTimeout(nextSlide, effectiveSlideshowSeconds.value * 1000)
  },
  { immediate: true },
)

const viewModeModel = computed<ProctoringViewMode>({
  get: () => viewMode.value,
  set: (mode) => {
    if (mode === viewMode.value) return
    if (mode === 'slideshow') {
      closeSentinel()
      slideshowPlaying.value = true
    }
    setViewMode(mode)
  },
})

const expandedSentinelId = ref<string | null>(null)
const expandedSentinelName = ref<string>('')

const showOverlay = computed({
  get: () => expandedSentinelId.value !== null,
  set: (val) => {
    if (!val) {
      closeSentinel()
    }
  },
})

watch(
  sentinelIds,
  (ids) => {
    setExamFilter(ids)
  },
  { immediate: true },
)

watch(
  examPin,
  (pin) => {
    if (pin) setPin(pin)
  },
  { immediate: true },
)

function openSentinel(sentinelId: string, name: string) {
  expandedSentinelId.value = sentinelId
  expandedSentinelName.value = name
  setProfile(sentinelId, 'HIGH')
}

function closeSentinel() {
  if (expandedSentinelId.value) {
    setProfile(expandedSentinelId.value, 'LOW')
  }
  expandedSentinelId.value = null
  expandedSentinelName.value = ''
}

watch(onlineSentinelIds, (ids) => {
  if (!presenceKnown.value || !expandedSentinelId.value) return
  if (ids.has(expandedSentinelId.value)) return
  expandedSentinelId.value = null
  expandedSentinelName.value = ''
})

// Fullscreen targets the proctoring view itself, so the app's nav bar is left out too.
const proctorViewEl = ref<HTMLElement | null>(null)
const isFullscreen = ref(false)

function syncFullscreen() {
  isFullscreen.value =
    document.fullscreenElement !== null && document.fullscreenElement === proctorViewEl.value
}

async function toggleFullscreen() {
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen()
    } else {
      await proctorViewEl.value?.requestFullscreen()
    }
  } catch (err) {
    console.error('Failed to toggle fullscreen', err)
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'f' && event.key !== 'F') return
  if (event.ctrlKey || event.metaKey || event.altKey || event.repeat) return
  const target = event.target as HTMLElement | null
  if (target?.closest('input, textarea, select, [contenteditable="true"]')) return
  event.preventDefault()
  void toggleFullscreen()
}

onMounted(() => {
  syncFullscreen()
  document.addEventListener('fullscreenchange', syncFullscreen)
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', syncFullscreen)
  window.removeEventListener('keydown', onKeydown)
  if (document.fullscreenElement) void document.exitFullscreen()
  clearSlideshowTimer()
  setViewMode('grid')
  setExamFilter(null)
})
</script>

<template>
  <div ref="proctorViewEl" class="proctor-view">
    <div v-if="!examId" class="no-exam-selected">
      <p>{{ t('proctoring.no_selection') }}</p>
      <p class="hint">{{ t('proctoring.hint') }}</p>
    </div>
    <template v-else>
      <div class="proctor-header">
        <h2>
          {{ examTitle }} <span class="pin-badge">{{ examPin }}</span>
        </h2>
        <UiButton
          as="router-link"
          :to="`/exams/${examId}`"
          variant="secondary"
          icon="bi-arrow-left"
        >
          {{ t('proctoring.back_exam') }}
        </UiButton>
        <UiButton
          class="panel-toggle"
          variant="secondary"
          icon="bi-layout-sidebar-reverse"
          :aria-label="t('proctoring.toggle_panel')"
          :title="t('proctoring.toggle_panel')"
          :aria-expanded="panelOpen"
          @click="panelOpen = !panelOpen"
        />
      </div>
      <div class="proctor-body">
        <TabsRoot v-model="viewModeModel" class="proctor-main">
          <div v-if="viewMode === 'grid'" class="frame-grid">
            <div
              v-for="sentinel in pagedSentinels"
              :key="sentinel.sentinelId"
              class="frame-card"
              @click="openSentinel(sentinel.sentinelId, sentinel.name)"
            >
              <img
                v-if="framesBySentinel[sentinel.sentinelId]"
                :src="'data:image/jpeg;base64,' + framesBySentinel[sentinel.sentinelId]"
                :alt="`Sentinel ${sentinel.name} frame`"
              />
              <div v-else class="frame-placeholder">{{ t('proctoring.waiting') }}</div>
              <p class="frame-label">{{ sentinel.name }}</p>
            </div>
          </div>
          <div v-else class="slide-stage">
            <div v-if="slideSentinel" class="frame-card slide-card">
              <img
                v-if="framesBySentinel[slideSentinel.sentinelId]"
                :src="'data:image/jpeg;base64,' + framesBySentinel[slideSentinel.sentinelId]"
                :alt="`Sentinel ${slideSentinel.name} frame`"
              />
              <div v-else class="frame-placeholder">{{ t('proctoring.waiting') }}</div>
              <p class="frame-label">{{ slideSentinel.name }}</p>
            </div>
            <div v-else class="frame-placeholder">{{ t('proctoring.no_students') }}</div>
          </div>

          <UiCard class="control-panel">
            <div class="control-start">
              <UiButton
                variant="secondary"
                :icon="isFullscreen ? 'bi-fullscreen-exit' : 'bi-fullscreen'"
                :aria-label="
                  isFullscreen ? t('proctoring.exit_fullscreen') : t('proctoring.fullscreen')
                "
                :title="`${isFullscreen ? t('proctoring.exit_fullscreen') : t('proctoring.fullscreen')} (F)`"
                :aria-pressed="isFullscreen"
                aria-keyshortcuts="F"
                @click="toggleFullscreen()"
              />
              <TabsList class="mode-toggle" :aria-label="t('proctoring.view_mode')">
                <TabsTrigger value="grid" as-child>
                  <UiButton
                    icon="bi-grid-3x3-gap"
                    :variant="viewMode === 'grid' ? 'primary' : 'secondary'"
                    >{{ t('proctoring.grid_view') }}</UiButton
                  >
                </TabsTrigger>
                <TabsTrigger value="slideshow" as-child>
                  <UiButton
                    icon="bi-collection-play"
                    :variant="viewMode === 'slideshow' ? 'primary' : 'secondary'"
                    >{{ t('proctoring.slideshow_view') }}</UiButton
                  >
                </TabsTrigger>
              </TabsList>
            </div>

            <TabsContent value="grid" class="control-tab">
              <div class="control-nav">
                <UiButton
                  variant="secondary"
                  icon="bi-chevron-left"
                  :aria-label="t('proctoring.previous')"
                  :title="t('proctoring.previous')"
                  :disabled="currentPage === 0"
                  @click="prevPage()"
                />
                <span class="control-status"
                  >{{ t('proctoring.page') }} {{ currentPage + 1 }} / {{ totalPages }}</span
                >
                <UiButton
                  variant="secondary"
                  icon="bi-chevron-right"
                  :aria-label="t('proctoring.next')"
                  :title="t('proctoring.next')"
                  :disabled="currentPage >= totalPages - 1"
                  @click="nextPage()"
                />
              </div>
            </TabsContent>

            <TabsContent value="slideshow" class="control-tab">
              <div class="control-nav">
                <UiButton
                  variant="secondary"
                  icon="bi-skip-start-fill"
                  :aria-label="t('proctoring.previous')"
                  :title="t('proctoring.previous')"
                  :disabled="examSentinelCount < 2"
                  @click="prevSlide()"
                />
                <UiButton
                  :icon="slideshowPlaying ? 'bi-pause-fill' : 'bi-play-fill'"
                  :aria-label="slideshowPlaying ? t('proctoring.pause') : t('proctoring.play')"
                  :title="slideshowPlaying ? t('proctoring.pause') : t('proctoring.play')"
                  :disabled="examSentinelCount < 2"
                  @click="slideshowPlaying = !slideshowPlaying"
                />
                <UiButton
                  variant="secondary"
                  icon="bi-skip-end-fill"
                  :aria-label="t('proctoring.next')"
                  :title="t('proctoring.next')"
                  :disabled="examSentinelCount < 2"
                  @click="nextSlide()"
                />
              </div>
              <div class="control-settings">
                <span class="control-status"
                  >{{ examSentinelCount === 0 ? 0 : slideIndex + 1 }} /
                  {{ examSentinelCount }}</span
                >
                <NumberFieldRoot
                  id="slideshow-interval"
                  v-model="slideshowSeconds"
                  class="interval-field"
                  :min="MIN_SLIDESHOW_SECONDS"
                  :max="MAX_SLIDESHOW_SECONDS"
                  :step="1"
                >
                  <label for="slideshow-interval" class="interval-label">{{
                    t('proctoring.interval')
                  }}</label>
                  <div class="interval-input">
                    <NumberFieldDecrement class="interval-step">
                      <i class="bi bi-dash" />
                    </NumberFieldDecrement>
                    <NumberFieldInput />
                    <NumberFieldIncrement class="interval-step">
                      <i class="bi bi-plus" />
                    </NumberFieldIncrement>
                  </div>
                  <span class="interval-unit">s</span>
                </NumberFieldRoot>
              </div>
            </TabsContent>
          </UiCard>
        </TabsRoot>
        <div class="event-panel" :class="{ closed: !panelOpen }" :inert="!panelOpen">
          <UiCard class="event-log">
            <p
              class="student-count"
              :class="{ dropped: currentStudentCount < peakStudentCount }"
            >
              {{ t('proctoring.students') }}: {{ currentStudentCount }}/{{ peakStudentCount }}
            </p>
            <TabsRoot v-model="activeTab" class="event-tabs-root">
            <TabsList class="event-tabs">
              <TabsTrigger value="students" as-child>
                <UiButton block :variant="activeTab === 'students' ? 'primary' : 'secondary'">{{
                  t('proctoring.students')
                }}</UiButton>
              </TabsTrigger>
              <TabsTrigger value="events" as-child>
                <UiButton block :variant="activeTab === 'events' ? 'primary' : 'secondary'">{{
                  t('proctoring.events')
                }}</UiButton>
              </TabsTrigger>
            </TabsList>
            <TabsContent value="events" class="event-tab-content">
              <p v-if="events.length === 0" class="hint">{{ t('proctoring.no_events') }}</p>
              <ul v-else>
                <li v-for="event in events" :key="event.id" :class="event.type">
                  <span class="event-time">{{ d(event.time, 'time') }}</span>
                  {{ event.name }}
                  {{ event.type === 'join' ? t('proctoring.joined') : t('proctoring.left') }}
                </li>
              </ul>
            </TabsContent>
            <TabsContent value="students" class="event-tab-content">
              <p v-if="students.length === 0" class="hint">{{ t('proctoring.no_students') }}</p>
              <ul v-else>
                <li
                  v-for="student in students"
                  :key="student.studentId"
                  :class="{ leave: !student.present }"
                >
                  {{ student.name }}
                </li>
              </ul>
            </TabsContent>
            </TabsRoot>
          </UiCard>
        </div>
      </div>

      <ExpandedSentinelOverlay
        v-model:open="showOverlay"
        :sentinel-name="expandedSentinelName"
        :frame-data="expandedSentinelId ? framesBySentinel[expandedSentinelId] : null"
      />
    </template>
  </div>
</template>

<style scoped>
.proctor-body {
  flex: 1;
  display: flex;
  min-height: 0;
}

.proctor-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

/* The panel collapses to width 0 while the card keeps its width, so the card slides out
   to the right instead of being squished; overflow: hidden clips it. */
.event-panel {
  flex-shrink: 0;
  display: flex;
  width: 20rem;
  margin-left: 1rem;
  overflow: hidden;
  transition:
    width 0.2s,
    margin-left 0.2s;
}

.event-panel.closed {
  width: 0;
  margin-left: 0;
}

.event-log {
  flex-shrink: 0;
  width: 20rem;
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}

.event-tabs-root {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.event-tab-content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.event-tabs {
  display: flex;
  gap: var(--space-2);
  margin-bottom: var(--space-4);
}

.event-log ul {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.event-log li {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
  background: var(--bg-subtle);
  font-size: 0.9rem;
  font-weight: 500;
  color: var(--text-primary);
}

.event-log li.join {
  color: var(--status-completed);
}

.event-log li.leave {
  color: var(--status-live);
}

.event-log .event-time {
  flex-shrink: 0;
  white-space: nowrap;
  color: var(--text-tertiary);
  font-family: var(--font-mono);
}

.event-log .hint {
  margin: 0;
  font-size: 0.9rem;
  color: var(--text-tertiary);
}

.student-count {
  margin: 0 0 var(--space-4);
  font-weight: 500;
}

.panel-toggle {
  margin-left: auto;
}

.student-count.dropped {
  color: var(--status-live);
}

.proctor-view {
  min-height: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  padding: 1rem;
  box-sizing: border-box;
}

/* Stage and control panel are plain flex siblings: the stage scrolls on its own and its
   content disappears under the panel, which always sits right below it. */
.frame-grid {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.4rem 1rem;
  justify-items: center;
  align-items: start;
  align-content: safe center;
  min-height: 0;
  overflow-y: auto;
}

.frame-card {
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-md);
  background: var(--bg-card);
  box-shadow: var(--shadow-card);
  border: 1px solid var(--border-default);
  padding: 0.35rem;
  gap: 0.35rem;
  width: 100%;
  cursor: pointer;
}

.frame-card:hover {
  border-color: var(--border-strong);
}

.frame-card img {
  width: 100%;
  height: auto;
  aspect-ratio: 16 / 9;
  object-fit: cover;
  display: block;
  border-radius: var(--radius-sm);
  background: var(--bg-card);
}

.frame-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 0.95rem;
  padding: 0.75rem 0.5rem;
  border-radius: var(--radius-sm);
  background: var(--bg-card);
  width: 100%;
  aspect-ratio: 16 / 9;
}

.frame-label {
  padding: 0.15rem 0;
  font-size: 0.95rem;
  text-align: center;
  word-break: break-all;
  font-family: var(--font-mono);
}

.slide-stage {
  flex: 1;
  display: flex;
  justify-content: center;
  min-height: 0;
}

.slide-card {
  width: auto;
  max-width: 100%;
  min-height: 0;
  cursor: default;
}

.slide-card img {
  flex: 1;
  min-height: 0;
  width: auto;
  max-width: 100%;
  object-fit: contain;
}

.control-panel {
  flex-shrink: 0;
  margin-top: var(--space-2);
  padding: var(--space-2) var(--space-3);
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: var(--space-4);
}

.control-start {
  justify-self: start;
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.mode-toggle {
  display: inline-flex;
  gap: var(--space-1);
  padding: var(--space-1);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
  background: var(--bg-body);
}

.mode-toggle .button--secondary {
  border-color: transparent;
}

/* Each tab's controls fill the centre and right columns of the panel. */
.control-tab {
  display: contents;
}

.control-nav {
  grid-column: 2;
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.control-settings {
  grid-column: 3;
  justify-self: end;
  display: flex;
  align-items: center;
  gap: var(--space-4);
}

.control-status {
  font-size: 0.9rem;
  font-weight: 500;
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.control-nav .control-status {
  min-width: 7rem;
  text-align: center;
}

.interval-field {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.interval-label {
  font-size: 0.85rem;
  font-weight: 500;
  color: var(--text-secondary);
}

.interval-input {
  display: flex;
  align-items: center;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
  background: var(--bg-subtle);
}

.interval-input:focus-within {
  outline: 2px solid var(--primary);
  outline-offset: 1px;
}

.interval-input input {
  width: 3rem;
  padding: var(--space-2) 0;
  border: none;
  background: transparent;
  color: var(--text-primary);
  font-family: var(--font-sans);
  font-size: 0.9rem;
  text-align: center;
  outline: none;
}

.interval-step {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  align-self: stretch;
  border: none;
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
}

.interval-step:hover:not(:disabled) {
  color: var(--text-primary);
}

.interval-step:disabled {
  color: var(--text-disabled);
  cursor: not-allowed;
}

.interval-unit {
  font-size: 0.85rem;
  color: var(--text-secondary);
}

.proctor-view:fullscreen {
  background: var(--bg-body);
}

.no-exam-selected {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  min-height: 50vh;
  color: var(--text-secondary);
  text-align: center;
}

.no-exam-selected p {
  margin: 0;
  font-size: 1.1rem;
}

.no-exam-selected .hint {
  font-size: 0.9rem;
  color: var(--text-tertiary);
}

.proctor-header {
  margin-bottom: 1rem;
  display: flex;
  align-items: center;
  gap: 1rem;
}

.proctor-header h2 {
  margin: 0;
  font-size: 1.25rem;
  font-weight: 500;
  color: var(--text-primary);
  display: flex;
  align-items: center;
  gap: 0.75rem;
}

.pin-badge {
  font-family: var(--font-mono);
  font-size: 0.9rem;
  font-weight: 500;
  color: var(--text-secondary);
  background: var(--bg-subtle);
  padding: 0.25rem 0.5rem;
  border-radius: var(--radius-sm);
  letter-spacing: 0.05em;
}

@media (max-width: 900px) {
  .frame-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .control-panel {
    grid-template-columns: 1fr;
    justify-items: center;
  }

  .control-start,
  .control-nav,
  .control-settings {
    grid-column: 1;
    justify-self: center;
  }

  .proctor-body {
    flex-direction: column;
    gap: 1rem;
  }

  .event-panel {
    width: auto;
    margin-left: 0;
    transition: none;
  }

  .event-panel.closed {
    display: none;
  }

  .event-log {
    width: auto;
    flex: 1;
    max-height: 12rem;
  }
}

@media (max-width: 600px) {
  .frame-grid {
    grid-template-columns: 1fr;
  }
}
</style>
