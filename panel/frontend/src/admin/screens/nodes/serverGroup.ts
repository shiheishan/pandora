import { z } from 'zod'

// 服务器组（GET v1/server-groups，node/handler/server_groups.go 的 DTO）：几台入口机共用一个入口名，
// 成员是服务器，在线与否取节点端（pdnd）的心跳。

export const serverGroupMemberSchema = z.object({
  id: z.string(),
  name: z.string(),
  status: z.string(),
  public_ipv4: z.string().nullable(),
  last_heartbeat_at: z.string().nullable(),
  online: z.boolean(),
})
export type ServerGroupMember = z.output<typeof serverGroupMemberSchema>

export const serverGroupSchema = z.object({
  id: z.string(),
  name: z.string(),
  domain: z.string().nullable(),
  row_version: z.number(),
  online_count: z.number(),
  members: z.array(serverGroupMemberSchema),
  created_at: z.string(),
  updated_at: z.string(),
})
export type ServerGroup = z.output<typeof serverGroupSchema>

export const serverGroupsResponse = z.object({ groups: z.array(serverGroupSchema) })

/** 一组的在线概况，如「2/3 在线」 */
export function onlineSummary(g: Pick<ServerGroup, 'online_count' | 'members'>): string {
  return `${g.online_count}/${g.members.length} 在线`
}
