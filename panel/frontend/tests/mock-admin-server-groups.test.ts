import type { Server } from 'node:http'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { MOCK_ACCOUNTS } from '../dev/mock-api'
import { servers } from '../dev/mock/admin/nodes-infra'
import { onlineSummary, serverGroupSchema, serverGroupsResponse } from '../src/admin/screens/nodes/serverGroup'
import { bearer, close, loginAs, mockFetch, serve } from './mock-helpers'

describe('mock api · admin server groups', () => {
  let server: Server
  let base: string
  let auth: Record<string, string>
  beforeAll(async () => {
    ;({ server, base } = await serve('admin'))
    auth = bearer((await loginAs(base, MOCK_ACCOUNTS.admin)).access_token)
  })
  afterAll(() => close(server))

  let n = 0
  const call = (method: string, path: string, body?: unknown, idem = false) => mockFetch(base, auth, method, path, body, idem ? `sg-test-${++n}` : undefined)

  it('creates a group, moves servers in and out, and judges online by heartbeat', async () => {
    expect((await call('POST', '/v1/server-groups', { name: 'g' })).status).toBe(400) // 没幂等键

    const created = await call('POST', '/v1/server-groups', { name: '新加坡入口', domain: ' Entry.Example.com ' }, true)
    expect(created.status).toBe(201)
    const g = serverGroupSchema.parse(await created.json())
    expect(g.domain).toBe('entry.example.com')
    expect(g.members).toEqual([])
    expect((await call('POST', '/v1/server-groups', { name: '新加坡入口' }, true)).status).toBe(409)
    expect((await call('POST', '/v1/server-groups', { name: 'x', domain: 'not a domain' }, true)).status).toBe(422)

    const fresh = servers.find((s) => s.status !== 'retired')!
    const stale = servers.find((s) => s.id !== fresh.id && s.status !== 'retired')!
    fresh.last_heartbeat_at = new Date().toISOString()
    stale.last_heartbeat_at = new Date(Date.now() - 3600_000).toISOString()

    expect((await call('PUT', `/v1/servers/${fresh.id}/group`, { group_id: g.id })).status).toBe(200)
    expect((await call('PUT', `/v1/servers/${stale.id}/group`, { group_id: g.id })).status).toBe(200)
    expect((await call('PUT', `/v1/servers/${fresh.id}/group`, { group_id: 'nope' })).status).toBe(422)

    const list = serverGroupsResponse.parse(await (await call('GET', '/v1/server-groups')).json())
    const got = list.groups.find((x) => x.id === g.id)!
    expect(got.members).toHaveLength(2)
    expect(got.online_count).toBe(1)
    expect(onlineSummary(got)).toBe('1/2 在线')

    // 改名并清空域名，旧 row_version 冲突
    const patched = serverGroupSchema.parse(await (await call('PATCH', `/v1/server-groups/${g.id}`, { row_version: g.row_version, name: '新加坡入口二', domain: null })).json())
    expect([patched.name, patched.domain, patched.row_version]).toEqual(['新加坡入口二', null, g.row_version + 1])
    expect((await call('PATCH', `/v1/server-groups/${g.id}`, { row_version: g.row_version, name: 'y' })).status).toBe(409)

    // 移出一台，再删组：成员自动脱离
    expect((await call('PUT', `/v1/servers/${stale.id}/group`, { group_id: null })).status).toBe(200)
    expect((await call('DELETE', `/v1/server-groups/${g.id}`)).status).toBe(200)
    const after = serverGroupsResponse.parse(await (await call('GET', '/v1/server-groups')).json())
    expect(after.groups.find((x) => x.id === g.id)).toBeUndefined()
    expect((await call('DELETE', `/v1/server-groups/${g.id}`)).status).toBe(404)
  })
})
