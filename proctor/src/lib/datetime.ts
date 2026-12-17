import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt'
import { i18n } from '@/i18n'

export function toDate(value: Timestamp | undefined): Date | null {
  return value ? timestampDate(value) : null
}

export function formatExamRange(
  startTime: Timestamp | undefined,
  endTime: Timestamp | undefined,
): string {
  const start = toDate(startTime)
  const end = toDate(endTime)

  if (start && end) {
    return (
      i18n.global.d(start, 'short') +
      ' · ' +
      i18n.global.d(start, 'time') +
      ' – ' +
      i18n.global.d(end, 'time')
    )
  }
  if (start) {
    return i18n.global.d(start, 'short') + ' · ' + i18n.global.d(start, 'time')
  }
  return i18n.global.t('exams.not_scheduled')
}

export function formatExamDate(startTime: Timestamp | undefined): string | null {
  const start = toDate(startTime)
  return start ? i18n.global.d(start, 'short') : null
}

export function formatExamTimeRange(
  startTime: Timestamp | undefined,
  endTime: Timestamp | undefined,
): string | null {
  const start = toDate(startTime)
  const end = toDate(endTime)
  if (!start) return null
  return end
    ? i18n.global.d(start, 'time') + ' – ' + i18n.global.d(end, 'time')
    : i18n.global.d(start, 'time')
}
