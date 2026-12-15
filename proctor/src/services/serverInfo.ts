import type { MaybeRefOrGetter } from 'vue'
import { useQuery, type UseQueryReturn } from '@pinia/colada'
import { ServerInformationService } from '@/proto/franklyn/server/v1/server_pb'
import { required, rpcClient } from './rpc'

export interface ServerInfo {
  version: string
}

const client = rpcClient(ServerInformationService)

export function useServerInfo(
  enabled: MaybeRefOrGetter<boolean> = true,
): UseQueryReturn<ServerInfo> {
  return useQuery({
    key: ['serverInfo'],
    enabled,
    query: async () => {
      const information = required((await client.getInformation({})).information, 'information')
      return { version: information.version }
    },
  })
}
