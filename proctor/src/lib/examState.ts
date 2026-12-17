import { i18n } from '@/i18n'
import { ExamState } from '@/proto/franklyn/common/v1/common_pb'

const STATE_COLORS: Record<ExamState, string> = {
  [ExamState.UNSPECIFIED]: 'var(--text-tertiary)',
  [ExamState.SCHEDULED]: 'var(--status-scheduled)',
  [ExamState.OPEN]: 'var(--status-live)',
  [ExamState.LIVE]: 'var(--status-live)',
  [ExamState.ENDED]: 'var(--status-completed)',
}

const STATE_LABEL_KEYS: Record<ExamState, string> = {
  [ExamState.UNSPECIFIED]: 'exams.unspecified',
  [ExamState.SCHEDULED]: 'exams.scheduled',
  [ExamState.OPEN]: 'exams.open',
  [ExamState.LIVE]: 'exams.live',
  [ExamState.ENDED]: 'exams.ended',
}

export function examStateColor(state: ExamState): string {
  return STATE_COLORS[state]
}

export function examStateTranslated(state: ExamState): string {
  return i18n.global.t(STATE_LABEL_KEYS[state])
}
