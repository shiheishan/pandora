import type { Json, MockContext, MockModule, MockResult } from '../types.ts'
import { serverById, servers } from './nodes-infra.ts'

// ---------------------------------------------------------------------------
// 服务器组（镜像 node/handler/server_groups.go + service/server_groups.go）：
// GET|POST /v1/server-groups、PATCH|DELETE /v1/server-groups/:id、PUT /v1/servers/:id/group。
// 成员只靠服务器上的 group_id（这里用 memberOf 表示）；在线 = 没退役且 10 分钟内有心跳，组本身不存状态。
// ---------------------------------------------------------------------------

const err = (status: number, code: string, message: string, fields?: Record<string, string>): MockResult => ({ status, body: { error: { code, message, ...(fields ? { fields } : {}) } } })
const invalid = (fields: Record<string, string>) => err(422, 'validation_failed', '请求参数校验未通过', fields)
const reply = (ctx: MockContext, r: MockResult) => ctx.send(r.status, r.body)
const notFound = () => err(404, 'not_found', '资源不存在或无权访问')

const FRESH_MS = 10 * 60_000

interface Group {
  id: string
  name: string
  domain: string | null
  row_version: number
  created_at: string
  updated_at: string
}

const groups: Group[] = []
/** 服务器 id → 组 id */
const memberOf = new Map<string, string>()
let seq = 0

const online = (s: { status: string; last_heartbeat_at: string | null }) => s.status !== 'retired' && !!s.last_heartbeat_at && Date.now() - new Date(s.last_heartbeat_at).getTime() < FRESH_MS

const view = (g: Group): Json => {
  const members = servers
    .filter((s) => memberOf.get(s.id) === g.id)
    .map((s) => ({ id: s.id, name: s.name, status: s.status, public_ipv4: s.public_ipv4, last_heartbeat_at: s.last_heartbeat_at, online: online(s) }))
  return { ...g, online_count: members.filter((m) => m.online).length, members } as unknown as Json
}

const strict = (body: Record<string, unknown> | null, allowed: string[]): MockResult | null => {
  if (!body) return err(400, 'bad_request', '请求体不是合法的 JSON')
  const extra = Object.keys(body).find((k) => !allowed.includes(k))
  return extra ? err(400, 'bad_request', `请求体包含未知字段 "${extra}"`) : null
}

const DOMAIN = /^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}$/

/** 空串当没填；非法域名返回 undefined */
function parseDomain(v: unknown): string | null | undefined {
  if (v === null || v === undefined) return null
  if (typeof v !== 'string') return undefined
  const d = v.trim().toLowerCase()
  if (!d) return null
  return DOMAIN.test(d) ? d : undefined
}

export const serverGroupsModule: MockModule = {
  routes: {
    'GET /v1/server-groups': (ctx) => ctx.send(200, { groups: groups.map(view) }),
    'POST /v1/server-groups': (ctx) =>
      ctx.idempotent('server_group_create', async () => {
        const body = await ctx.body()
        const bad = strict(body, ['name', 'domain'])
        if (bad) return bad
        const name = typeof body!.name === 'string' ? body!.name.trim() : ''
        if (!name) return invalid({ name: '名称必填' })
        if (name.length > 64) return invalid({ name: '名称最多 64 个字符' })
        const domain = parseDomain(body!.domain)
        if (domain === undefined) return invalid({ domain: '域名格式不对' })
        if (groups.some((g) => g.name === name)) return err(409, 'conflict', '服务器组名称已被使用')
        const now = new Date().toISOString()
        const g: Group = { id: `d0a1-0000-4000-8000-${String(++seq).padStart(12, '0')}`, name, domain, row_version: 1, created_at: now, updated_at: now }
        groups.push(g)
        return { status: 201, body: view(g) }
      }),
    'PATCH /v1/server-groups/:id': async (ctx) => {
      const g = groups.find((x) => x.id === ctx.params.id)
      if (!g) return reply(ctx, notFound())
      const body = await ctx.body()
      const bad = strict(body, ['row_version', 'name', 'domain'])
      if (bad) return reply(ctx, bad)
      if (body!.row_version !== g.row_version) return reply(ctx, err(409, 'conflict', '别人刚改过，请载入最新'))
      if (typeof body!.name === 'string') {
        const name = body!.name.trim()
        if (!name) return reply(ctx, invalid({ name: '名称必填' }))
        if (groups.some((o) => o !== g && o.name === name)) return reply(ctx, err(409, 'conflict', '服务器组名称已被使用'))
        g.name = name
      }
      if ('domain' in body!) {
        const domain = parseDomain(body!.domain)
        if (domain === undefined) return reply(ctx, invalid({ domain: '域名格式不对' }))
        g.domain = domain
      }
      g.row_version += 1
      g.updated_at = new Date().toISOString()
      ctx.send(200, view(g))
    },
    'DELETE /v1/server-groups/:id': (ctx) => {
      const i = groups.findIndex((x) => x.id === ctx.params.id)
      if (i < 0) return reply(ctx, notFound())
      const id = groups[i]!.id
      for (const [sid, gid] of [...memberOf]) if (gid === id) memberOf.delete(sid)
      groups.splice(i, 1)
      ctx.send(200, { deleted: true })
    },
    'PUT /v1/servers/:id/group': async (ctx) => {
      const s = serverById(ctx.params.id)
      if (!s) return reply(ctx, notFound())
      const body = await ctx.body()
      const bad = strict(body, ['group_id'])
      if (bad) return reply(ctx, bad)
      const gid = body!.group_id
      if (gid === null) {
        memberOf.delete(s.id)
        return ctx.send(200, { ok: true })
      }
      if (typeof gid !== 'string' || !groups.some((g) => g.id === gid)) return reply(ctx, invalid({ group_id: '服务器组不存在' }))
      if (s.status === 'retired') return reply(ctx, err(409, 'conflict', '已退役的服务器不能加入服务器组'))
      memberOf.set(s.id, gid)
      ctx.send(200, { ok: true })
    },
  },
}
