import {
  useMutation,
  useQuery,
  useQueryCache,
  type UseMutationReturn,
  type UseQueryReturn,
} from '@pinia/colada'
import type { MessageInitShape } from '@bufbuild/protobuf'
import {
  NoticeService,
  type CreateNoticeRequestSchema,
  type UpdateNoticeRequestSchema,
} from '@/proto/franklyn/notice/v1/notice_pb'
import type { Notice } from '@/proto/franklyn/common/v1/common_pb'
import { required, rpcClient, uuid } from './rpc'

const NOTICES_KEY = ['notices'] as const

const client = rpcClient(NoticeService)

export type CreateNoticeInput = MessageInitShape<typeof CreateNoticeRequestSchema>
export type UpdateNoticeInput = MessageInitShape<typeof UpdateNoticeRequestSchema>

export function useNotices(): UseQueryReturn<Notice[]> {
  return useQuery({
    key: NOTICES_KEY,
    query: async () => (await client.getNotices({})).notices,
  })
}

export function useCreateNotice(): UseMutationReturn<Notice, CreateNoticeInput, Error> {
  const queryCache = useQueryCache()
  return useMutation({
    mutation: async (input: CreateNoticeInput) =>
      required((await client.createNotice(input)).notice, 'notice'),
    onSettled: () => queryCache.invalidateQueries({ key: NOTICES_KEY }),
  })
}

export function useUpdateNotice(): UseMutationReturn<Notice, UpdateNoticeInput, Error> {
  const queryCache = useQueryCache()
  return useMutation({
    mutation: async (input: UpdateNoticeInput) =>
      required((await client.updateNotice(input)).notice, 'notice'),
    onSettled: () => queryCache.invalidateQueries({ key: NOTICES_KEY }),
  })
}

export function useDeleteNotice(): UseMutationReturn<void, string, Error> {
  const queryCache = useQueryCache()
  return useMutation({
    mutation: async (id: string) => {
      await client.deleteNotice({ id: uuid(id) })
    },
    onSettled: () => queryCache.invalidateQueries({ key: NOTICES_KEY }),
  })
}
