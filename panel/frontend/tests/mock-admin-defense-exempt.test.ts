import type { Server } from 'node:http'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { MOCK_ACCOUNTS } from '../dev/mock-api'
import { exemptionSchema, exemptionsResponse, replayResponse } from '../src/admin/screens/defense/schemas'
import { bearer, close, loginAs, mockFetch, serve } from './mock-helpers'

describe('mock api · admin node defense replay and exemptions', () => {
  let server: Server
  let base: string
  let auth: Record<string, string>
  beforeAll(async () => {
    ;({ server, base } = await serve('admin'))
    auth = bearer((await loginAs(base, MOCK_ACCOUNTS.admin)).access_token)
  })
  afterAll(() => close(server))

  const call = (method: string, path: string, body?: unknown, key?: string) => mockFetch(base, auth, method, path, body, key)
  const json = async (res: Response) => (await res.json()) as unknown
  const post = (body: unknown, key: string) => call('POST', '/v1/node-defense/exemptions', body, key)
  const errorOf = async (res: Response) => ((await json(res)) as { error: { code: string; fields?: Record<string, string> } }).error
  const strict = (e: string) => e === 'manual' || e === 'infra'

  it('serves a replay the page schema accepts: IPv6 sources carry /64, unregistered ones sort first, gate follows the rules', async () => {
    const r = replayResponse.parse(await json(await call('GET', '/v1/node-defense/replay')))
    expect(r.min_days).toBe(30)
    expect(r.domestic_total).toBe(r.sources.length)
    expect(r.sources.some((s) => s.source.endsWith('/64'))).toBe(true)
    expect(r.sources.every((s) => s.class.kind === 'datacenter' && s.class.domestic)).toBe(true)
    expect(r.uncovered).toBe(r.sources.filter((s) => !strict(s.exemption)).length)
    const firstCovered = r.sources.findIndex((s) => strict(s.exemption))
    if (firstCovered >= 0) expect(r.sources.slice(firstCovered).every((s) => strict(s.exemption))).toBe(true)
    expect(r.gate_ok).toBe(false)
    expect(r.gate_reasons.length).toBeGreaterThan(0)
    expect(r.sources.some((s) => s.exemption === 'infra')).toBe(true)
  })

  it('lists manual exemptions (expired ones included) and the read-only own-server addresses', async () => {
    const l = exemptionsResponse.parse(await json(await call('GET', '/v1/node-defense/exemptions')))
    expect(l.manual.some((m) => m.active)).toBe(true)
    expect(l.manual.some((m) => !m.active)).toBe(true)
    expect(l.infra.length).toBeGreaterThan(0)
  })

  it('needs reauth and an idempotency key for writes, and rejects unknown fields and bad values like the Go handler', async () => {
    await fetch(`${base}/__mock/expire-reauth`, { method: 'POST' })
    expect((await errorOf(await post({ prefix: '203.0.113.0/24' }, 'e-0'))).code).toBe('reauth_required')
    const reauth = await call('POST', '/v1/auth/reauth', { password: MOCK_ACCOUNTS.admin.password })
    auth = bearer(((await reauth.json()) as { access_token: string }).access_token)

    expect((await call('POST', '/v1/node-defense/exemptions', { prefix: '203.0.113.0/24' })).status).toBe(400)
    expect((await post({ prefix: '203.0.113.0/24', bogus: 1 }, 'e-1')).status).toBe(400)
    expect((await post({ prefix: '203.0.113.0/24', expires_at: 'yesterday' }, 'e-2')).status).toBe(400)
    const bad = ['', 'abc', '0.0.0.0/0', '203.0.0.0/15', '::/0', '2001:db8::/47', '10.1.0.0/16', '127.0.0.1', 'fe80::1']
    for (const [i, prefix] of bad.entries()) {
      const e = await errorOf(await post({ prefix, note: '验必填' }, `e-bad-${i}`))
      expect([prefix, e.code, Object.keys(e.fields ?? {})]).toEqual([prefix, 'validation_failed', ['prefix']])
    }
    // 备注必填：与 Go 的 CreateExemption 同口径
    for (const blank of ['', '   ']) {
      const e = await errorOf(await post({ prefix: '203.0.113.0/24', note: blank }, `e-nonote-${blank.length}`))
      expect(Object.keys(e.fields ?? {})).toEqual(['note'])
      expect(e.fields!.note).toContain('必填')
    }
    const past = await errorOf(await post({ prefix: '203.0.113.0/24', note: '验必填', expires_at: '2001-01-01T00:00:00Z' }, 'e-past'))
    expect(past.fields).toHaveProperty('expires_at')
    const far = await errorOf(await post({ prefix: '203.0.113.0/24', note: '验必填', expires_at: new Date(Date.now() + 400 * 86400_000).toISOString() }, 'e-far'))
    expect(far.fields).toHaveProperty('expires_at')
    const both = await errorOf(await post({ prefix: 'x', note: 'a'.repeat(201) }, 'e-both'))
    expect(Object.keys(both.fields ?? {}).sort()).toEqual(['note', 'prefix'])
  })

  it('creates with a normalized prefix, rejects duplicates, replays by key, audits, and deletes', async () => {
    const expiresAt = new Date(Date.now() + 86400_000).toISOString()
    const res = await post({ prefix: '203.0.113.77/24', note: ' 探针 ', expires_at: expiresAt }, 'e-ok')
    expect(res.status).toBe(201)
    const created = exemptionSchema.parse(await json(res))
    expect(created).toMatchObject({ prefix: '203.0.113.0/24', note: '探针', active: true })
    // 同键同请求重放：不再新增
    expect(exemptionSchema.parse(await json(await post({ prefix: '203.0.113.77/24', note: ' 探针 ', expires_at: expiresAt }, 'e-ok'))).id).toBe(created.id)
    // 同网段换个键：重复
    expect((await errorOf(await post({ prefix: '203.0.113.0/24', note: '验必填' }, 'e-dup'))).fields).toHaveProperty('prefix')

    const audit = (await json(await call('GET', '/v1/audit?action=node.defense_exemption.create'))) as { events: Array<{ action: string; resource_type: string }> }
    expect(audit.events[0]).toMatchObject({ action: 'node.defense_exemption.create', resource_type: 'node_defense_exemption' })

    // 删除：需要键；不写原因 422；写了才 204；再删 404；非 UUID 也是 404
    expect((await call('DELETE', `/v1/node-defense/exemptions/${created.id}`)).status).toBe(400)
    expect((await call('DELETE', `/v1/node-defense/exemptions/${created.id}`, {}, 'e-nonote')).status).toBe(422)
    expect((await call('DELETE', `/v1/node-defense/exemptions/${created.id}`, { note: '  ' }, 'e-blank')).status).toBe(422)
    expect((await call('DELETE', `/v1/node-defense/exemptions/${created.id}`, { note: '验完撤掉' }, 'e-del')).status).toBe(204)
    expect((await call('DELETE', `/v1/node-defense/exemptions/${created.id}`, { note: '验完撤掉' }, 'e-del2')).status).toBe(404)
    expect((await call('DELETE', '/v1/node-defense/exemptions/not-a-uuid', { note: '验完撤掉' }, 'e-del3')).status).toBe(404)
    const l = exemptionsResponse.parse(await json(await call('GET', '/v1/node-defense/exemptions')))
    expect(l.manual.some((m) => m.id === created.id)).toBe(false)
    // 删除的原因进审计列表的「原因」列
    const del = (await json(await call('GET', '/v1/audit?action=node.defense_exemption.delete'))) as { events: Array<{ action: string; reason: string | null }> }
    expect(del.events[0]).toMatchObject({ action: 'node.defense_exemption.delete', reason: '验完撤掉' })
  })

  it('a registered source stops counting as uncovered', async () => {
    const before = replayResponse.parse(await json(await call('GET', '/v1/node-defense/replay')))
    const target = before.sources.find((s) => !strict(s.exemption))!
    const prefix = target.source.includes('/') ? target.source : `${target.source}/32`
    expect((await post({ prefix, note: '验覆盖' }, 'e-cover')).status).toBe(201)
    const after = replayResponse.parse(await json(await call('GET', '/v1/node-defense/replay')))
    expect(after.uncovered).toBe(before.uncovered - 1)
    expect(after.sources.find((s) => s.source === target.source)).toMatchObject({ exemption: 'manual' })
  })
})
