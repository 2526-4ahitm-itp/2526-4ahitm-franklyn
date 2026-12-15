import { useQuery, useQueryCache, type UseQueryReturn } from '@pinia/colada'
import type { MaybeRefOrGetter } from 'vue'
import { toValue } from 'vue'
import { ExamSessionService } from '@/proto/franklyn/exam_session/v1/exam_session_pb'
import { UserService } from '@/proto/franklyn/user/v1/user_pb'
import type { User } from '@/proto/franklyn/common/v1/common_pb'
import { required, rpcClient, uuid } from './rpc'

export interface ExamSession {
  studentId: string
  // The exam session id; the websocket reports online sentinels by this same id.
  sentinelId: string
  examId: string
  // The student; null while unknown or when the lookup failed.
  user: User | null
}

const client = rpcClient(ExamSessionService)
const userClient = rpcClient(UserService)

export function useExamSessions(examId: MaybeRefOrGetter<string>): UseQueryReturn<ExamSession[]> {
  const queryCache = useQueryCache()

  // Users never change during an exam, so each student is fetched once and served from the
  // query cache afterwards.
  async function fetchStudent(studentId: string): Promise<User | null> {
    const entry = queryCache.ensure({
      key: ['users', studentId],
      query: async () =>
        required((await userClient.getUserById({ id: uuid(studentId) })).user, 'user'),
      staleTime: Infinity,
    })
    try {
      return (await queryCache.refresh(entry)).data ?? null
    } catch (err) {
      console.error('Failed to load student', studentId, err)
      return null
    }
  }

  return useQuery({
    key: () => ['sessions', toValue(examId)],
    query: async () => {
      const { examSessions } = await client.findExamSessionsByExam({
        examId: uuid(toValue(examId)),
      })
      const sessions = examSessions.flatMap((session) =>
        session.id && session.studentId && session.examId
          ? [
              {
                studentId: session.studentId.id,
                sentinelId: session.id.id,
                examId: session.examId.id,
              },
            ]
          : [],
      )
      const studentIds = [...new Set(sessions.map((s) => s.studentId))]
      const users = new Map(
        await Promise.all(studentIds.map(async (id) => [id, await fetchStudent(id)] as const)),
      )
      return sessions.map((s) => ({ ...s, user: users.get(s.studentId) ?? null }))
    },
  })
}

export interface NamedExamSession extends ExamSession {
  sessionIndex: number
  studentName: string
}

export interface StudentSessions {
  studentId: string
  name: string
  sessions: NamedExamSession[]
}

function studentName(session: ExamSession): string {
  if (!session.user) return session.studentId.slice(0, 8)
  const { givenName, familyName, preferredUsername } = session.user
  return [givenName, familyName].filter(Boolean).join(' ') || preferredUsername
}

export function nameSessions(sessions: ExamSession[]): NamedExamSession[] {
  const sessionsPerStudent: Record<string, number> = {}
  return [...sessions]
    .sort((a, b) => a.sentinelId.localeCompare(b.sentinelId))
    .map((s) => {
      const sessionIndex = sessionsPerStudent[s.studentId] ?? 0
      sessionsPerStudent[s.studentId] = sessionIndex + 1
      return {
        ...s,
        sessionIndex,
        studentName: studentName(s),
      }
    })
}

/** Orders students alphabetically by display name (locale-aware, numeric-aware). */
export function compareStudentsByName(a: StudentSessions, b: StudentSessions): number {
  return (
    a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true }) ||
    a.studentId.localeCompare(b.studentId)
  )
}

export function groupSessionsByStudent(sessions: ExamSession[]): StudentSessions[] {
  const groups = new Map<string, StudentSessions>()
  for (const session of nameSessions(sessions)) {
    const group = groups.get(session.studentId)
    if (group) {
      group.sessions.push(session)
    } else {
      groups.set(session.studentId, {
        studentId: session.studentId,
        name: session.studentName,
        sessions: [session],
      })
    }
  }
  return [...groups.values()]
}
