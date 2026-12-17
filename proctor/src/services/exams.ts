import {
  useMutation,
  useQuery,
  useQueryCache,
  type UseMutationReturn,
  type UseQueryReturn,
} from '@pinia/colada'
import type { MessageInitShape } from '@bufbuild/protobuf'
import { toValue, type MaybeRefOrGetter } from 'vue'
import { ExamService, type CreateExamRequestSchema } from '@/proto/franklyn/exam/v1/exam_pb'
import type { Exam } from '@/proto/franklyn/common/v1/common_pb'
import { required, rpcClient, uuid } from './rpc'

const EXAMS_KEY = ['exams'] as const

const client = rpcClient(ExamService)

export type CreateExamInput = MessageInitShape<typeof CreateExamRequestSchema>

export function useExamList(): UseQueryReturn<Exam[]> {
  return useQuery({
    key: EXAMS_KEY,
    query: async () => (await client.findMyExams({})).exam,
  })
}

export function useExam(id: MaybeRefOrGetter<string>): UseQueryReturn<Exam> {
  return useQuery({
    key: () => ['exams', toValue(id)],
    query: async () =>
      required((await client.findExamById({ id: uuid(toValue(id)) })).exam, 'exam'),
  })
}

export function useCreateExam(): UseMutationReturn<Exam, CreateExamInput, Error> {
  const queryCache = useQueryCache()
  return useMutation({
    mutation: async (input: CreateExamInput) =>
      required((await client.createExam(input)).exam, 'exam'),
    onSettled: () => queryCache.invalidateQueries({ key: EXAMS_KEY }),
  })
}

function useExamTransition(
  rpc: 'openExam' | 'startExam' | 'endExam',
): UseMutationReturn<Exam, string, Error> {
  const queryCache = useQueryCache()
  return useMutation({
    mutation: async (examId: string) =>
      required((await client[rpc]({ id: uuid(examId) })).exam, 'exam'),
    onSuccess: (exam, examId) => queryCache.setQueryData(['exams', examId], exam),
    onSettled: () => queryCache.invalidateQueries({ key: EXAMS_KEY }),
  })
}

export function useOpenExam(): UseMutationReturn<Exam, string, Error> {
  return useExamTransition('openExam')
}

export function useStartExam(): UseMutationReturn<Exam, string, Error> {
  return useExamTransition('startExam')
}

export function useEndExam(): UseMutationReturn<Exam, string, Error> {
  return useExamTransition('endExam')
}
