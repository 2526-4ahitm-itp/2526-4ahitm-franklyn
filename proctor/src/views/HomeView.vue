<script setup lang="ts">
import { useExamList, useCreateExam } from '@/services/exams'
import { formError, type FieldErrors } from '@/services/rpc'
import { timestampFromDate } from '@bufbuild/protobuf/wkt'
import { ref, computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import UiButton from '@/components/ui/Button.vue'
import NewExamDialog from '@/components/NewExamDialog.vue'
import ExamStateFilter from '@/components/ExamStateFilter.vue'
import ExamRow from '@/components/ExamRow.vue'
import type { Exam, ExamState } from '@/proto/franklyn/common/v1/common_pb'
import { useI18n } from 'vue-i18n'

defineOptions({
  name: 'HomeView',
})

const router = useRouter()
const { t } = useI18n()

const { data: examsData } = useExamList()
const exams = computed<Exam[]>(() => examsData.value ?? [])
const { mutateAsync: createExam } = useCreateExam()

const showWizard = ref(false)
const activeFilter = ref<'all' | ExamState>('all')
const createError = ref('')
const createFieldErrors = ref<FieldErrors>({})

watch(showWizard, (newVal) => {
  if (newVal) {
    createError.value = ''
    createFieldErrors.value = {}
  }
})

function isState(exam: Exam, filter: 'all' | ExamState): boolean {
  return filter === 'all' || exam.state === filter
}

async function handleCreateSubmit(payload: {
  title: string
  date: string
  startTime: string
  endTime: string
}): Promise<void> {
  createError.value = ''
  createFieldErrors.value = {}
  const { title, date, startTime: sTime, endTime: eTime } = payload

  const [startHours = 0, startMinutes = 0] = sTime.split(':').map(Number)
  const [endHours = 0, endMinutes = 0] = eTime.split(':').map(Number)
  const dateParts = date.split('-').map(Number)

  const year = dateParts[0]
  const month = dateParts[1]
  const day = dateParts[2]

  if (!year || !month || !day || isNaN(year) || isNaN(month) || isNaN(day)) {
    createFieldErrors.value = { start_time: t('exams.errors.invalid_date_format') }
    return
  }

  const startTime = new Date(year, month - 1, day, startHours, startMinutes, 0, 0)
  const endTime = new Date(year, month - 1, day, endHours, endMinutes, 0, 0)

  if (isNaN(startTime.getTime()) || isNaN(endTime.getTime())) {
    createFieldErrors.value = { start_time: t('exams.errors.invalid_date_values') }
    return
  }

  if (endTime <= startTime) {
    createFieldErrors.value = { end_time: t('exams.errors.end_after_start') }
    return
  }

  try {
    const exam = await createExam({
      title,
      startTime: timestampFromDate(startTime),
      endTime: timestampFromDate(endTime),
    })
    showWizard.value = false
    await goToExam(exam.id?.id ?? '')
  } catch (e) {
    console.error(e)
    const { message, fields } = formError(e, t('exams.errors.create_failed'), [
      'title',
      'start_time',
      'end_time',
    ])
    createError.value = message
    createFieldErrors.value = fields
  }
}

async function goToExam(id: string): Promise<void> {
  await router.push('/exams/' + id)
}
</script>

<template>
  <div class="view-management">
    <div class="section-header">
      <h2>{{ t('exams.title') }}</h2>
      <UiButton variant="primary" @click="showWizard = true">{{ t('exams.new') }}</UiButton>
    </div>

    <!-- Create Exam Modal -->
    <NewExamDialog
      v-model:open="showWizard"
      :error="createError"
      :field-errors="createFieldErrors"
      @submit="handleCreateSubmit"
    />

    <ExamStateFilter v-model="activeFilter" />

    <div class="exam-list">
      <ExamRow
        v-for="exam in exams.filter((e) => isState(e, activeFilter))"
        :key="exam.id?.id"
        :exam="exam"
        @click="goToExam(exam.id?.id ?? '')"
      />
    </div>
  </div>
</template>

<style scoped>
.view-management {
  padding: var(--space-10);
  width: min(95%, var(--body-base-width));
  margin: 0 auto;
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

.exam-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}
</style>
