<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useCreateNotice, useDeleteNotice, useNotices, useUpdateNotice } from '@/services/notices'
import { describeError, formError, uuid, type FieldErrors } from '@/services/rpc'
import UiButton from '@/components/ui/Button.vue'
import UiDialog from '@/components/ui/Dialog.vue'
import UiBadge from '@/components/ui/Badge.vue'
import UiTextField from '@/components/ui/TextField.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import NoticeBanner from '@/components/notice/NoticeBanner.vue'
import {
  parseNoticeContent,
  resolveNoticeContent,
  serializeNoticeContent,
  type NoticeTranslations,
} from '@/types/Notice'
import { NoticeType, type Notice } from '@/proto/franklyn/common/v1/common_pb'
import { timestampFromDate, type Timestamp } from '@bufbuild/protobuf/wkt'
import { toDate } from '@/lib/datetime'
import { renderNoticeMarkdown } from '@/utils/noticeMarkdown'

defineOptions({
  name: 'AdminNoticeBannersView',
})

const { t, d, locale, availableLocales } = useI18n()
const { data: noticesData, isLoading: loading, error: queryError } = useNotices()
const createNoticeMutation = useCreateNotice()
const updateNoticeMutation = useUpdateNotice()
const deleteNoticeMutation = useDeleteNotice()

const notices = computed<Notice[]>(() => noticesData.value ?? [])
const error = computed(() =>
  queryError.value ? describeError(queryError.value, t('notices.status.load_failed')) : null,
)

const showCreateModal = ref(false)
const noticeType = ref<NoticeType>(NoticeType.ALERT)
const noticeContents = ref<Record<string, string>>(emptyContents())
const noticeStart = ref('')
const noticeEnd = ref('')
const createError = ref('')
const createFieldErrors = ref<FieldErrors>({})

const showEditModal = ref(false)
const editNoticeId = ref<string | null>(null)
const editContents = ref<Record<string, string>>({})
const editStart = ref('')
const editEnd = ref('')
const editError = ref('')
const editFieldErrors = ref<FieldErrors>({})

const showDeleteModal = ref(false)
const deleteNoticeId = ref<string | null>(null)
const deleteError = ref('')

const editNoticeType = computed(() => {
  if (!editNoticeId.value) return null
  return notices.value.find((notice) => notice.id?.id === editNoticeId.value)?.type ?? null
})

const NOTICE_FORM_FIELDS = ['content', 'start_time', 'end_time']

function isLast(language: string, contents: Record<string, string>): boolean {
  const languages = Object.keys(contents)
  return languages[languages.length - 1] === language
}

const hasNotices = computed(() => notices.value.length > 0)
const sortedNotices = computed(() => {
  return [...notices.value].sort((a, b) => {
    const aStart = toDate(a.startTime)?.getTime() ?? 0
    const bStart = toDate(b.startTime)?.getTime() ?? 0
    return bStart - aStart
  })
})

const canSubmit = computed(() => {
  if (Object.keys(toTranslations(noticeContents.value)).length === 0) return false
  if (noticeType.value === NoticeType.TIMED) return Boolean(noticeStart.value && noticeEnd.value)
  return true
})

function emptyContents(): Record<string, string> {
  return Object.fromEntries(availableLocales.map((language) => [language, '']))
}

function toTranslations(contents: Record<string, string>): NoticeTranslations {
  const translations: NoticeTranslations = {}
  for (const [language, content] of Object.entries(contents)) {
    const text = content.trim()
    if (text) translations[language] = text
  }
  return translations
}

// The server stores the serialized translations in a single content field of at most 4096 chars.
function validateTranslations(translations: NoticeTranslations): string | null {
  const texts = Object.values(translations)
  if (texts.length === 0) return t('notices.errors.content_required')
  if (texts.some((text) => text.length < 3)) return t('notices.errors.content_too_short')
  if (serializeNoticeContent(translations).length > 4096)
    return t('notices.errors.content_too_long')
  return null
}

function languageLabel(language: string): string {
  try {
    return new Intl.DisplayNames([locale.value], { type: 'language' }).of(language) ?? language
  } catch {
    return language
  }
}

function formatLanguages(notice: Notice): string {
  const translations = parseNoticeContent(notice.content)
  if (!translations) return ''
  return Object.keys(translations)
    .map((language) => language.toUpperCase())
    .join(' · ')
}

function formatDate(value: Timestamp | undefined) {
  const date = toDate(value)
  if (!date) return t('notices.meta.na')
  return d(date, 'datetime')
}

const NOTICE_TYPE_COLORS: Record<NoticeType, string> = {
  [NoticeType.UNSPECIFIED]: 'var(--text-tertiary)',
  [NoticeType.ALERT]: 'var(--status-live)',
  [NoticeType.TIMED]: 'var(--status-scheduled)',
  [NoticeType.SINGLE]: 'var(--status-completed)',
}

const NOTICE_TYPE_LABEL_KEYS: Record<NoticeType, string> = {
  [NoticeType.UNSPECIFIED]: 'notices.types.unspecified',
  [NoticeType.ALERT]: 'notices.types.alert',
  [NoticeType.TIMED]: 'notices.types.timed',
  [NoticeType.SINGLE]: 'notices.types.single',
}

const CREATABLE_NOTICE_TYPES = [NoticeType.ALERT, NoticeType.TIMED, NoticeType.SINGLE]

function formatTypeLabel(type: NoticeType) {
  return t(NOTICE_TYPE_LABEL_KEYS[type])
}

function resetForm() {
  noticeType.value = NoticeType.ALERT
  noticeContents.value = emptyContents()
  noticeStart.value = ''
  noticeEnd.value = ''
  createError.value = ''
  createFieldErrors.value = {}
}

function closeModal() {
  showCreateModal.value = false
  resetForm()
}

function resetEditForm() {
  editNoticeId.value = null
  editContents.value = {}
  editStart.value = ''
  editEnd.value = ''
  editError.value = ''
  editFieldErrors.value = {}
}

function closeEditModal() {
  showEditModal.value = false
  resetEditForm()
}

function openDeleteModal(noticeId: string) {
  deleteNoticeId.value = noticeId
  deleteError.value = ''
  showDeleteModal.value = true
}

function closeDeleteModal() {
  showDeleteModal.value = false
  deleteNoticeId.value = null
  deleteError.value = ''
}

function parseDateTime(value: string): Date | null {
  if (!value) return null
  const date = new Date(value)
  return isNaN(date.getTime()) ? null : date
}

function formatDateTimeInput(value: Timestamp | undefined): string {
  const date = toDate(value)
  if (!date) return ''
  const year = date.getFullYear()
  const month = `${date.getMonth() + 1}`.padStart(2, '0')
  const day = `${date.getDate()}`.padStart(2, '0')
  const hours = `${date.getHours()}`.padStart(2, '0')
  const minutes = `${date.getMinutes()}`.padStart(2, '0')
  return `${year}-${month}-${day}T${hours}:${minutes}`
}

async function submitNotice() {
  createError.value = ''
  createFieldErrors.value = {}
  const translations = toTranslations(noticeContents.value)
  const contentError = validateTranslations(translations)
  if (contentError) {
    createError.value = contentError
    return
  }

  const startTime = noticeType.value === NoticeType.TIMED ? parseDateTime(noticeStart.value) : null
  const endTime = noticeType.value === NoticeType.TIMED ? parseDateTime(noticeEnd.value) : null

  if (noticeType.value === NoticeType.TIMED) {
    if (!startTime || !endTime) {
      createError.value = t('notices.errors.start_end_required')
      return
    }
    if (endTime <= startTime) {
      createError.value = t('notices.errors.end_after_start')
      return
    }
  }

  try {
    await createNoticeMutation.mutateAsync({
      type: noticeType.value,
      content: serializeNoticeContent(translations),
      startTime: startTime ? timestampFromDate(startTime) : undefined,
      endTime: endTime ? timestampFromDate(endTime) : undefined,
    })
    closeModal()
  } catch (err) {
    console.error(err)
    const { message, fields } = formError(
      err,
      t('notices.errors.create_failed'),
      NOTICE_FORM_FIELDS,
    )
    createError.value = message
    createFieldErrors.value = fields
  }
}

function openEditModal(notice: Notice) {
  editNoticeId.value = notice.id?.id ?? null
  editContents.value = {
    ...emptyContents(),
    // plain-text notices from before translations are placed in the current language
    ...(parseNoticeContent(notice.content) ?? { [locale.value]: notice.content }),
  }
  editStart.value = formatDateTimeInput(notice.startTime)
  editEnd.value = formatDateTimeInput(notice.endTime)
  editError.value = ''
  editFieldErrors.value = {}
  showEditModal.value = true
}

async function submitEdit() {
  editError.value = ''
  editFieldErrors.value = {}
  if (!editNoticeId.value || !editNoticeType.value) return
  const translations = toTranslations(editContents.value)
  const contentError = validateTranslations(translations)
  if (contentError) {
    editError.value = contentError
    return
  }

  const startTime =
    editNoticeType.value === NoticeType.TIMED ? parseDateTime(editStart.value) : null
  const endTime = editNoticeType.value === NoticeType.TIMED ? parseDateTime(editEnd.value) : null

  if (editNoticeType.value === NoticeType.TIMED) {
    if (!startTime || !endTime) {
      editError.value = t('notices.errors.start_end_required')
      return
    }
    if (endTime <= startTime) {
      editError.value = t('notices.errors.end_after_start')
      return
    }
  }

  try {
    await updateNoticeMutation.mutateAsync({
      id: uuid(editNoticeId.value),
      type: editNoticeType.value,
      content: serializeNoticeContent(translations),
      startTime: startTime ? timestampFromDate(startTime) : undefined,
      endTime: endTime ? timestampFromDate(endTime) : undefined,
    })
    closeEditModal()
  } catch (err) {
    console.error(err)
    const { message, fields } = formError(
      err,
      t('notices.errors.update_failed'),
      NOTICE_FORM_FIELDS,
    )
    editError.value = message
    editFieldErrors.value = fields
  }
}

async function confirmDelete() {
  deleteError.value = ''
  if (!deleteNoticeId.value) return
  try {
    await deleteNoticeMutation.mutateAsync(deleteNoticeId.value)
    closeDeleteModal()
  } catch (err) {
    console.error(err)
    deleteError.value = describeError(err, t('notices.errors.delete_failed'))
  }
}
</script>

<template>
  <main class="view-management">
    <div class="section-header">
      <h2>{{ t('notices.title') }}</h2>
      <UiButton variant="primary" @click="showCreateModal = true">
        {{ t('notices.actions.create') }}
      </UiButton>
    </div>

    <section class="notice-section">
      <p v-if="loading && !hasNotices" class="status-message">
        {{ t('notices.status.loading') }}
      </p>
      <p v-else-if="!hasNotices" class="status-message">{{ t('notices.status.empty') }}</p>
      <p v-if="error" class="status-message status-error">{{ error }}</p>

      <div v-if="hasNotices" class="notice-list">
        <div v-for="notice in sortedNotices" :key="notice.id?.id" class="notice-row">
          <div class="notice-row-content">
            <div class="notice-details">
              <div class="notice-title-row">
                <h3
                  class="notice-title notice-markdown"
                  v-safe-html="renderNoticeMarkdown(resolveNoticeContent(notice.content, locale))"
                ></h3>
              </div>
              <div v-if="formatLanguages(notice)" class="notice-meta-row">
                <span class="notice-meta">{{ formatLanguages(notice) }}</span>
              </div>
              <div v-if="notice.type === NoticeType.TIMED" class="notice-meta-row">
                <span class="notice-meta">{{ formatDate(notice.startTime) }}</span>
                <span class="notice-meta-separator">·</span>
                <span class="notice-meta">{{ formatDate(notice.endTime) }}</span>
              </div>
            </div>
            <div class="notice-actions">
              <UiBadge :color="NOTICE_TYPE_COLORS[notice.type]">
                {{ formatTypeLabel(notice.type) }}
              </UiBadge>
              <UiButton variant="secondary" @click="openEditModal(notice)">
                {{ t('common.edit') }}
              </UiButton>
              <UiButton variant="danger" @click="openDeleteModal(notice.id?.id ?? '')">
                {{ t('common.delete') }}
              </UiButton>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Create Modal -->
    <UiDialog v-model:open="showCreateModal" :title="t('notices.create.title')">
      <form class="modal-body" @submit.prevent="submitNotice">
        <div class="form-group">
          <label for="noticeType">{{ t('notices.fields.type') }}</label>
          <select id="noticeType" v-model="noticeType" class="form-control" required>
            <option v-for="type in CREATABLE_NOTICE_TYPES" :key="type" :value="type">
              {{ formatTypeLabel(type) }}
            </option>
          </select>
        </div>
        <UiTextField
          v-for="language in Object.keys(noticeContents)"
          :id="`noticeContent-${language}`"
          :key="language"
          v-model="noticeContents[language]"
          :error="isLast(language, noticeContents) ? createFieldErrors.content : ''"
          multiline
          :label="t('notices.fields.content_in', { language: languageLabel(language) })"
          rows="3"
          minlength="3"
          maxlength="4096"
        />
        <details class="markdown-legend">
          <summary>{{ t('notices.markdown.title') }}</summary>
          <div class="markdown-legend-body">
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.bold') }}</span>
              <span class="markdown-legend-example">{{ t('notices.markdown.examples.bold') }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.italic') }}</span>
              <span class="markdown-legend-example">{{
                t('notices.markdown.examples.italic')
              }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.strikethrough') }}</span>
              <span class="markdown-legend-example">{{
                t('notices.markdown.examples.strikethrough')
              }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.inline_code') }}</span>
              <span class="markdown-legend-example">{{
                t('notices.markdown.examples.inline_code')
              }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.link') }}</span>
              <span class="markdown-legend-example">{{ t('notices.markdown.examples.link') }}</span>
            </div>
          </div>
        </details>
        <div v-for="(content, language) in noticeContents" :key="language" class="form-group">
          <label>{{ t('notices.fields.preview_in', { language: languageLabel(language) }) }}</label>
          <NoticeBanner
            class="notice-preview-banner"
            :type="noticeType"
            :content-html="
              content.trim() ? renderNoticeMarkdown(content) : t('notices.preview.placeholder')
            "
            :dismissible="false"
          />
        </div>
        <div v-if="noticeType === NoticeType.TIMED" class="form-row">
          <UiTextField
            id="noticeStart"
            v-model="noticeStart"
            type="datetime-local"
            :label="t('notices.fields.start_time')"
            :error="createFieldErrors.start_time"
            required
          />
          <UiTextField
            id="noticeEnd"
            v-model="noticeEnd"
            type="datetime-local"
            :label="t('notices.fields.end_time')"
            :error="createFieldErrors.end_time"
            required
          />
        </div>
        <p v-if="createError" class="form-error">{{ createError }}</p>
        <div class="modal-actions">
          <UiButton variant="secondary" type="button" @click="closeModal">
            {{ t('common.cancel') }}
          </UiButton>
          <UiButton variant="primary" type="submit" :disabled="!canSubmit">
            {{ t('common.create') }}
          </UiButton>
        </div>
      </form>
    </UiDialog>

    <!-- Edit Modal -->
    <UiDialog v-model:open="showEditModal" :title="t('notices.edit.title')">
      <form class="modal-body" @submit.prevent="submitEdit">
        <UiTextField
          id="editNoticeType"
          :model-value="editNoticeType ? formatTypeLabel(editNoticeType) : ''"
          :label="t('notices.fields.type')"
          disabled
        />
        <UiTextField
          v-for="language in Object.keys(editContents)"
          :id="`editNoticeContent-${language}`"
          :key="language"
          v-model="editContents[language]"
          :error="isLast(language, editContents) ? editFieldErrors.content : ''"
          multiline
          :label="t('notices.fields.content_in', { language: languageLabel(language) })"
          rows="3"
          minlength="3"
          maxlength="4096"
        />
        <details class="markdown-legend">
          <summary>{{ t('notices.markdown.title') }}</summary>
          <div class="markdown-legend-body">
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.bold') }}</span>
              <span class="markdown-legend-example">{{ t('notices.markdown.examples.bold') }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.italic') }}</span>
              <span class="markdown-legend-example">{{
                t('notices.markdown.examples.italic')
              }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.strikethrough') }}</span>
              <span class="markdown-legend-example">{{
                t('notices.markdown.examples.strikethrough')
              }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.inline_code') }}</span>
              <span class="markdown-legend-example">{{
                t('notices.markdown.examples.inline_code')
              }}</span>
            </div>
            <div class="markdown-legend-row">
              <span class="markdown-legend-label">{{ t('notices.markdown.link') }}</span>
              <span class="markdown-legend-example">{{ t('notices.markdown.examples.link') }}</span>
            </div>
          </div>
        </details>
        <div v-for="(content, language) in editContents" :key="language" class="form-group">
          <label>{{ t('notices.fields.preview_in', { language: languageLabel(language) }) }}</label>
          <NoticeBanner
            class="notice-preview-banner"
            :type="editNoticeType ?? NoticeType.ALERT"
            :content-html="
              content.trim() ? renderNoticeMarkdown(content) : t('notices.preview.placeholder')
            "
            :dismissible="false"
          />
        </div>
        <div v-if="editNoticeType === NoticeType.TIMED" class="form-row">
          <UiTextField
            id="editNoticeStart"
            v-model="editStart"
            type="datetime-local"
            :label="t('notices.fields.start_time')"
            :error="editFieldErrors.start_time"
            required
          />
          <UiTextField
            id="editNoticeEnd"
            v-model="editEnd"
            type="datetime-local"
            :label="t('notices.fields.end_time')"
            :error="editFieldErrors.end_time"
            required
          />
        </div>
        <p v-if="editError" class="form-error">{{ editError }}</p>
        <div class="modal-actions">
          <UiButton variant="secondary" type="button" @click="closeEditModal">
            {{ t('common.cancel') }}
          </UiButton>
          <UiButton variant="primary" type="submit">
            {{ t('notices.actions.save') }}
          </UiButton>
        </div>
      </form>
    </UiDialog>

    <!-- Delete Modal -->
    <ConfirmDialog
      v-model:open="showDeleteModal"
      variant="danger"
      :title="t('notices.delete.title')"
      :description="t('notices.delete.confirmation')"
      :confirm-label="t('common.delete')"
      :cancel-label="t('common.cancel')"
      @confirm="confirmDelete"
    />
  </main>
</template>

<style scoped>
.view-management {
  padding: var(--space-10);
  width: min(95%, var(--body-base-width));
  margin: 0 auto;
  color: var(--text-primary);
}

.section-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: var(--space-5);
}

.section-header h2 {
  color: var(--text-primary);
  margin: 0;
  font-size: 1.5rem;
}

.notice-section {
  background: var(--bg-card);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-xl);
  padding: var(--space-4);
}

.status-message {
  margin: 0;
  color: var(--text-secondary);
  font-size: 0.9rem;
}

.status-error {
  white-space: pre-line;
  color: var(--error);
}

.notice-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  margin-top: 1rem;
}

.notice-preview-banner {
  margin-top: 0.25rem;
  border-radius: 10px;
}

.notice-row {
  background: var(--bg-card);
  padding: var(--space-5) var(--space-6);
  border-radius: var(--radius-xl);
  border: 1px solid var(--border-default);
  transition: border-color 0.15s ease;
}

.notice-row:hover {
  border-color: var(--primary);
}

.notice-row-content {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  gap: var(--space-4);
}

.notice-details {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.notice-title-row {
  display: flex;
  align-items: center;
  gap: var(--space-3);
}

.notice-title {
  margin: 0;
  font-size: 1.1rem;
  font-weight: 600;
  color: var(--text-primary);
}

.notice-meta-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: 0.9rem;
  color: var(--text-secondary);
}

.notice-meta-separator {
  color: var(--text-tertiary);
}

.notice-actions {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  flex-shrink: 0;
  margin-left: auto;
}

@media (max-width: 720px) {
  .view-management {
    padding: var(--space-5);
  }

  .notice-row-content {
    flex-direction: column;
    align-items: flex-start;
  }

  .notice-actions {
    width: 100%;
    justify-content: flex-end;
    margin-left: 0;
  }
}

.modal-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}

.form-group label {
  font-size: 0.85rem;
  font-weight: 500;
  color: var(--text-secondary);
}

.form-control {
  padding: 0.55rem 0.75rem;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-lg);
  background: var(--bg-subtle);
  color: var(--text-primary);
  font-size: 0.9rem;
}

.form-control:focus {
  outline: 2px solid var(--primary);
  outline-offset: 1px;
}

.markdown-legend {
  margin-top: 0.5rem;
  border: 1px dashed var(--border-default);
  border-radius: 8px;
  padding: 0.5rem 0.7rem;
  color: var(--text-secondary);
  background: var(--bg-card);
}

.markdown-legend summary {
  cursor: pointer;
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--text-secondary);
}

.markdown-legend[open] summary {
  color: var(--text-primary);
}

.markdown-legend-body {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  margin-top: 0.5rem;
}

.markdown-legend-row {
  display: flex;
  justify-content: space-between;
  gap: 0.75rem;
  font-size: 0.85rem;
}

.markdown-legend-label {
  font-weight: 600;
  color: var(--text-secondary);
}

.markdown-legend-example {
  font-family: var(--font-mono);
  color: var(--text-primary);
}

.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.8rem;
}

.form-error {
  margin: 0;
  white-space: pre-line;
  font-size: 0.85rem;
  color: var(--error);
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
}
</style>
