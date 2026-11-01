import type { Server } from 'node:http'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { MOCK_ACCOUNTS } from '../dev/mock-api'
import { exemptionsResponse, policySchema, replayResponse, ruleSchema, rulesResponse } from '../src/admin/screens/defense/schemas'
import { bearer, close, loginAs, mockFetch, serve } from './mock-helpers'

describe('mock api · admin node defense rules and policy', () => {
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
  const overview = async () => rulesResponse.parse(await json(await call('GET', '/v1/node-defense/rules')))
  const post = (body: unknown, key: string) => call('POST', '/v1/node-defense/rules', body, key)
  const errorOf = async (res: Response) => ((await json(res)) as { error: { code: string; fields?: Record<string, string> } }).error

  it('serves an overview the page schema accepts: pending proposals first, node rows from the server list', async () => {
    const o = await overview()
    expect(o.signer_ready).toBe(true)
    expect(o.policy.mode).toBe('monitor')
    expect(o.pending).toBe(o.rules.filter((r) => r.status === 'pending').length)
    expect(o.pending).toBeGreaterThan(0)
    expect(o.rules[0]?.status).toBe('pending')
    expect(o.rules.some((r) => r.origin === 'auto' && r.evidence.length > 0)).toBe(true)
    expect(o.nodes.length).toBeGreaterThan(0)
    const bundle = o.bundle
    expect(bundle?.rules).toBe((bundle?.manual ?? 0) + (bundle?.auto ?? 0) + (bundle?.policy ?? 0) + o.greylist.rules)
    expect(o.greylist.lists.length).toBeGreaterThan(0)
    expect(o.nodes.every((n) => n.grey_applied === 0 || n.would_grey === 0)).toBe(true)
  })

  it('needs reauth and an idempotency key for writes and rejects bad input like the Go handler', async () => {
    await fetch(`${base}/__mock/expire-reauth`, { method: 'POST' })
    expect((await errorOf(await post({ prefix: '198.18.0.9', level: 4, ttl_seconds: 600 }, 'r-0'))).code).toBe('reauth_required')
    const reauth = await call('POST', '/v1/auth/reauth', { password: MOCK_ACCOUNTS.admin.password })
    auth = bearer(((await reauth.json()) as { access_token: string }).access_token)

    expect((await call('POST', '/v1/node-defense/rules', { prefix: '198.18.0.9', level: 4, ttl_seconds: 600 })).status).toBe(400)
    expect((await post({ prefix: '198.18.0.9', level: 4, ttl_seconds: 600, note: '验必填', bogus: 1 }, 'r-1')).status).toBe(400)
    const bad = ['', 'abc', '0.0.0.0/0', '198.0.0.0/15', '2001:db8::/31', '10.1.2.3', '127.0.0.1', 'fe80::1']
    for (const [i, prefix] of bad.entries()) {
      const e = await errorOf(await post({ prefix, level: 4, ttl_seconds: 600, note: '验必填' }, `r-bad-${i}`))
      expect([prefix, e.code, Object.keys(e.fields ?? {})]).toEqual([prefix, 'validation_failed', ['prefix']])
    }
    expect(Object.keys((await errorOf(await post({ prefix: '198.18.0.9', level: 3, ttl_seconds: 600, note: '验必填' }, 'r-lv'))).fields ?? {})).toEqual(['level'])
    expect(Object.keys((await errorOf(await post({ prefix: '198.18.0.9', level: 4, ttl_seconds: 86401, note: '验必填' }, 'r-ttl4'))).fields ?? {})).toEqual(['ttl'])
    expect(Object.keys((await errorOf(await post({ prefix: '198.18.0.9', level: 5, ttl_seconds: 59, note: '验必填' }, 'r-ttl5'))).fields ?? {})).toEqual(['ttl'])
    const both = await errorOf(await post({ prefix: 'x', level: 4, ttl_seconds: 600, note: 'a'.repeat(201) }, 'r-both'))
    expect(Object.keys(both.fields ?? {}).sort()).toEqual(['note', 'prefix'])
    // 原因必填：手工封一个来源会影响真实用户
    for (const blank of [undefined, '', '   ']) {
      const e = await errorOf(await post({ prefix: '198.18.0.9', level: 4, ttl_seconds: 600, note: blank }, `r-nonote-${String(blank).length}`))
      expect([Object.keys(e.fields ?? {}), e.fields!.note]).toEqual([['note'], expect.stringContaining('必填')])
    }
  })

  it('refuses to block own servers or exempted networks', async () => {
    const infra = exemptionsResponse.parse(await json(await call('GET', '/v1/node-defense/exemptions'))).infra[0]!
    const own = await errorOf(await post({ prefix: infra, level: 4, ttl_seconds: 600, note: '验必填' }, 'r-own'))
    expect(own.fields?.prefix).toContain('豁免')
    const manual = exemptionsResponse.parse(await json(await call('GET', '/v1/node-defense/exemptions'))).manual.find((m) => m.active)!
    const hit = await errorOf(await post({ prefix: manual.prefix, level: 4, ttl_seconds: 600, note: '验必填' }, 'r-man'))
    expect(hit.fields?.prefix).toContain('豁免')
  })

  it('creates a manual rule, bumps the bundle, replays by key, rejects duplicates, audits, and revokes', async () => {
    const before = (await overview()).bundle!.seq
    const body = { prefix: '198.18.7.9', level: 4, ttl_seconds: 3600, note: ' 爆破源 ' }
    const res = await post(body, 'r-ok')
    expect(res.status).toBe(201)
    const created = ruleSchema.parse(await json(res))
    expect(created).toMatchObject({ prefix: '198.18.7.9/32', level: 4, origin: 'manual', status: 'active', note: '爆破源' })
    expect(ruleSchema.parse(await json(await post(body, 'r-ok'))).id).toBe(created.id)
    expect((await errorOf(await post(body, 'r-dup'))).code).toBe('conflict')
    const o = await overview()
    expect(o.bundle!.seq).toBe(before + 1)
    expect(o.rules.find((r) => r.id === created.id)?.status).toBe('active')

    const audit = (await json(await call('GET', '/v1/audit?action=node.defense_rule.create'))) as { events: Array<{ action: string; resource_type: string }> }
    expect(audit.events[0]).toMatchObject({ action: 'node.defense_rule.create', resource_type: 'node_defense_rule' })

    // 撤销与驳回都要写原因：不写 422 指到 note，写了才动
    expect((await call('DELETE', `/v1/node-defense/rules/${created.id}`)).status).toBe(400)
    expect((await errorOf(await call('DELETE', `/v1/node-defense/rules/${created.id}`, {}, 'r-nonote'))).fields).toHaveProperty('note')
    expect((await call('DELETE', `/v1/node-defense/rules/${created.id}`, { note: '  ' }, 'r-blank')).status).toBe(422)
    expect((await call('DELETE', `/v1/node-defense/rules/${created.id}`, { note: '联调结束' }, 'r-del')).status).toBe(204)
    expect((await call('DELETE', `/v1/node-defense/rules/${created.id}`, { note: '联调结束' }, 'r-del2')).status).toBe(404)
    expect((await call('DELETE', '/v1/node-defense/rules/abc', { note: '联调结束' }, 'r-del3')).status).toBe(404)
    expect((await overview()).rules.find((r) => r.id === created.id)?.status).toBe('revoked')
    const revoked = (await json(await call('GET', '/v1/audit?action=node.defense_rule.revoke'))) as { events: Array<{ action: string; reason: string | null }> }
    expect(revoked.events[0]).toMatchObject({ action: 'node.defense_rule.revoke', reason: '联调结束' })
  })

  it('confirms a pending L5 proposal once, with an optional ttl and a required reason, and refuses a second time', async () => {
    const pending = (await overview()).rules.find((r) => r.status === 'pending')!
    expect((await errorOf(await call('POST', `/v1/node-defense/rules/${pending.id}/confirm`, { ttl_seconds: 10, note: '确认' }, 'c-bad'))).fields).toHaveProperty('ttl')
    expect((await errorOf(await call('POST', `/v1/node-defense/rules/${pending.id}/confirm`, { ttl_seconds: 7 * 86400 }, 'c-nonote'))).fields).toHaveProperty('note')
    const ok = await call('POST', `/v1/node-defense/rules/${pending.id}/confirm`, { ttl_seconds: 7 * 86400, note: '持续爆破，确认封一周' }, 'c-ok')
    expect(ok.status).toBe(200)
    expect(ruleSchema.parse(await json(ok))).toMatchObject({ id: pending.id, status: 'active', ttl_seconds: 7 * 86400 })
    expect((await errorOf(await call('POST', `/v1/node-defense/rules/${pending.id}/confirm`, { note: '再来一次' }, 'c-again'))).code).toBe('conflict')
    expect((await call('POST', '/v1/node-defense/rules/99999/confirm', { note: '确认' }, 'c-404')).status).toBe(404)
    const confirmed = (await json(await call('GET', '/v1/audit?action=node.defense_rule.confirm'))) as { events: Array<{ action: string; reason: string | null }> }
    expect(confirmed.events[0]).toMatchObject({ action: 'node.defense_rule.confirm', reason: '持续爆破，确认封一周' })
  })

  it('changes the policy only with a reason and only passes enforce through the replay gate', async () => {
    const put = (body: unknown, key: string) => call('PUT', '/v1/node-defense/policy', body, key)
    expect((await errorOf(await put({ mode: 'monitor' }, 'p-1'))).fields).toHaveProperty('note')
    expect((await errorOf(await put({ mode: 'nope', note: 'x' }, 'p-2'))).fields).toHaveProperty('mode')
    expect((await put({ mode: 'monitor', note: 'x', bogus: 1 }, 'p-3')).status).toBe(400)

    const gate = replayResponse.parse(await json(await call('GET', '/v1/node-defense/replay')))
    const enforce = await put({ mode: 'enforce', note: '准备启用' }, 'p-4')
    if (gate.gate_ok) expect(enforce.status).toBe(200)
    else expect((await errorOf(enforce)).code).toBe('conflict')

    const before = await overview()
    const off = await put({ mode: 'off', note: '先关掉' }, 'p-5')
    expect(off.status).toBe(200)
    expect(policySchema.parse(await json(off)).mode).toBe('off')
    const after = await overview()
    expect(after.policy.mode).toBe('off')
    expect(after.policy.revision).toBe(before.policy.revision + 1)
    expect(after.bundle!.policy).toBe(0)
    expect(after.bundle!.seq).toBe(before.bundle!.seq + 1)

    const audit = (await json(await call('GET', '/v1/audit?action=node.defense_policy.update'))) as { events: Array<{ action: string }> }
    expect(audit.events[0]?.action).toBe('node.defense_policy.update')
  })

  it('the greylist policy is a separate key: validated like the Go handler, no replay gate, bundle bumped, cn policy untouched', async () => {
    const put = (body: unknown, key: string) => call('PUT', '/v1/node-defense/policy', body, key)
    expect((await errorOf(await put({ key: 'nope', mode: 'monitor', note: 'x' }, 'g-1'))).fields).toHaveProperty('key')
    expect((await errorOf(await put({ key: 'greylist', mode: 'monitor' }, 'g-2'))).fields).toHaveProperty('note')
    expect((await errorOf(await put({ key: 'greylist', mode: 'nope', note: 'x' }, 'g-3'))).fields).toHaveProperty('mode')

    const before = await overview()
    const res = await put({ key: 'greylist', mode: 'enforce', note: '节点都升级了' }, 'g-4')
    expect(res.status).toBe(200)
    expect(policySchema.parse(await json(res))).toMatchObject({ key: 'greylist', mode: 'enforce', revision: before.greylist.revision + 1, note: '节点都升级了' })
    const after = await overview()
    expect(after.greylist).toMatchObject({ mode: 'enforce', revision: before.greylist.revision + 1, note: '节点都升级了' })
    expect(after.policy).toEqual(before.policy)
    expect(after.bundle!.seq).toBe(before.bundle!.seq + 1)
    expect(after.nodes.some((n) => n.grey_applied > 0)).toBe(true)

    const same = await put({ key: 'greylist', mode: 'enforce', note: '没变化' }, 'g-5')
    expect(policySchema.parse(await json(same)).revision).toBe(after.greylist.revision)
    expect((await overview()).bundle!.seq).toBe(after.bundle!.seq)

    expect((await put({ key: 'greylist', mode: 'off', note: '先关' }, 'g-6')).status).toBe(200)
    const off = await overview()
    expect(off.greylist.rules).toBe(0)
    expect(off.bundle!.rules).toBe(off.bundle!.manual + off.bundle!.auto + off.bundle!.policy)
  })
})
