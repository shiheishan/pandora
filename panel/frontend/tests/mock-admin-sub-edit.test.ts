import type { Server } from 'node:http'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { MOCK_ACCOUNTS } from '../dev/mock-api'
import { userDetailSchema, type SubscriptionRow } from '../src/admin/screens/users/schemas'
import { bearer, close, loginAs, mockFetch, serve } from './mock-helpers'

describe('mock api · admin subscription period-end and quota', () => {
  let server: Server
  let base: string
  let auth: Record<string, string>
  beforeAll(async () => {
    ;({ server, base } = await serve('admin'))
    auth = bearer((await loginAs(base, MOCK_ACCOUNTS.admin)).access_token)
  })
  afterAll(() => close(server))

  const get = (path: string) => mockFetch(base, auth, 'GET', path)
  const send = (method: string, path: string, body: unknown) => mockFetch(base, auth, method, path, body)
  type SubRow = {
    id: string
    status: string
    current_period_end: string | null
    quotas: Array<{ metric: string; period: string; limit: number | null }>
  }
  const subsOf = async (userId: string) => ((await (await get(`/v1/users/${userId}`)).json()) as { subscriptions: SubRow[] }).subscriptions


  async function pickUserWithLiveSub(): Promise<{ userId: string; sub: SubRow }> {
    const list = (await (await get('/v1/users?limit=100')).json()) as { users: Array<{ id: string }> }
    for (const u of list.users) {
      const sub = (await subsOf(u.id)).find((s) => s.status === 'active' && s.current_period_end)
      if (sub) return { userId: u.id, sub }
    }
    throw new Error('no live subscription in seed')
  }

  async function pickExpiredSub(): Promise<string> {
    const list = (await (await get('/v1/users?limit=100')).json()) as { users: Array<{ id: string }> }
    for (const u of list.users) {
      const sub = (await subsOf(u.id)).find((s) => s.status === 'expired')
      if (sub) return sub.id
    }
    throw new Error('no expired subscription in seed')
  }

  it('sets period-end and reflects in user detail; past time is 422', async () => {
    const { userId, sub } = await pickUserWithLiveSub()
    const path = `/v1/subscriptions/${sub.id}/period-end`
    const reason = '调整到期以对齐合同'

    const past = new Date(Date.now() - 86_400_000).toISOString()
    const bad = await send('POST', path, { period_end: past, reason })
    expect(bad.status).toBe(422)
    expect(await bad.json()).toMatchObject({ error: { fields: { period_end: expect.any(String) } } })

    const newEnd = new Date(Date.now() + 60 * 86_400_000).toISOString()
    const done = await send('POST', path, { period_end: newEnd, reason })
    expect(done.status).toBe(200)
    const body = (await done.json()) as { period_end: string; subscription_id: string }
    expect(body).toMatchObject({ subscription_id: sub.id, period_end: newEnd })
    const after = await subsOf(userId)
    expect(after.find((s) => s.id === sub.id)!.current_period_end).toBe(newEnd)
  })

  it('sets quota limit to 50 GiB or null and rejects bad metric; expired sub gets 409', async () => {
    const { userId, sub } = await pickUserWithLiveSub()
    const path = `/v1/subscriptions/${sub.id}/quota`
    const reason = '调整流量上限以对齐合同'
    const fifty = 50 * 1024 ** 3

    const done = await send('POST', path, { metric: 'traffic.bytes', period: 'cycle', limit_bytes: fifty, reason })
    expect(done.status).toBe(200)
    expect(await done.json()).toEqual({ ok: true })
    const q = (await subsOf(userId)).find((s) => s.id === sub.id)!.quotas.find((x) => x.metric === 'traffic.bytes')!
    expect(q.limit).toBe(fifty)

    expect((await send('POST', path, { metric: 'traffic.bytes', period: 'cycle', limit_bytes: null, reason })).status).toBe(200)
    const q2 = (await subsOf(userId)).find((s) => s.id === sub.id)!.quotas.find((x) => x.metric === 'traffic.bytes')!
    expect(q2.limit).toBeNull()

    const badMetric = await send('POST', path, { metric: 'x', period: 'cycle', limit_bytes: fifty, reason })
    expect(badMetric.status).toBe(422)
    expect(await badMetric.json()).toMatchObject({ error: { fields: { metric: '这一份没有这个配额' } } })

    const expiredId = await pickExpiredSub()
    const refused = await send('POST', `/v1/subscriptions/${expiredId}/quota`, { metric: 'traffic.bytes', period: 'cycle', limit_bytes: fifty, reason })
    expect(refused.status).toBe(409)
  })

  it('changes plan only: same shape required, period and traffic kept, device count frozen', async () => {
    type Plan = { id: string; name: string; status: string; kind: string; traffic_reset: string }
    const plans = ((await (await get('/v1/plans')).json()) as { plans: Plan[] }).plans
    const list = (await (await get('/v1/users?limit=100')).json()) as { users: Array<{ id: string }> }
    let hit: { userId: string; sub: SubscriptionRow; to: Plan } | null = null
    for (const u of list.users) {
      const detail = userDetailSchema.parse(await (await get(`/v1/users/${u.id}`)).json())
      for (const s of detail.subscriptions.filter((x) => x.status === 'active')) {
        // 同 detail.ts 的 changePlanCandidates（它 import 带 React 的 api.ts，node 侧用例不引）
        const from = plans.find((p) => p.id === s.plan_id)
        const to = plans.find((p) => from && p.status === 'active' && p.id !== from.id && p.kind === from.kind && p.traffic_reset === from.traffic_reset)
        if (to) hit = { userId: u.id, sub: s, to }
        if (hit) break
      }
      if (hit) break
    }
    if (!hit) throw new Error('no live subscription with a same-shape plan in seed')
    const { userId, sub, to } = hit
    const path = `/v1/subscriptions/${sub.id}/change-plan`

    expect((await send('POST', path, { plan_id: 'x' })).status).toBe(422)
    expect((await send('POST', path, { plan_id: to.id, reason: 'x' })).status).toBe(400)
    const same = await send('POST', path, { plan_id: sub.plan_id })
    expect(same.status).toBe(409)
    const other = plans.find((p) => p.status === 'active' && (p.kind !== to.kind || p.traffic_reset !== to.traffic_reset))
    if (other) {
      const bad = await send('POST', path, { plan_id: other.id })
      expect(bad.status).toBe(422)
      expect(await bad.json()).toMatchObject({ error: { fields: { plan_id: expect.stringContaining('同类型') } } })
    }

    const done = await send('POST', path, { plan_id: to.id })
    expect(done.status).toBe(200)
    const body = (await done.json()) as Record<string, unknown>
    expect(body).toMatchObject({ subscription_id: sub.id, user_id: userId, from_plan_id: sub.plan_id, plan_id: to.id })
    expect(Object.keys(body).sort()).toEqual(['device_limit', 'from_plan_id', 'plan_id', 'plan_version_id', 'price_id', 'subscription_id', 'user_id'])

    const after = userDetailSchema.parse(await (await get(`/v1/users/${userId}`)).json()).subscriptions.find((s) => s.id === sub.id)!
    expect(after.plan_id).toBe(to.id)
    expect(after.plan_name).toBe(to.name)
    expect(after.current_period_end).toBe(sub.current_period_end)
    expect(after.quotas).toEqual(sub.quotas)
    // 生效设备数不变：原来跟随套餐而新套餐不同时写成覆盖
    const eff = (s: SubscriptionRow) => s.device_limit_override ?? s.plan_max_devices ?? 0
    expect(eff(after)).toBe(eff(sub))
  })

  it('sets and clears long-term traffic and speed overrides', async () => {
    const list = (await (await get('/v1/users?limit=100')).json()) as { users: Array<{ id: string }> }
    let hit: { userId: string; sub: SubscriptionRow } | null = null
    for (const u of list.users) {
      const detail = userDetailSchema.parse(await (await get(`/v1/users/${u.id}`)).json())
      const s = detail.subscriptions.find((x) => x.status === 'active' && x.quotas.some((q) => q.metric === 'traffic.bytes' && q.period !== 'total'))
      if (s) hit = { userId: u.id, sub: s }
      if (hit) break
    }
    if (!hit) throw new Error('no live subscription-plan sub in seed')
    const { userId, sub } = hit
    const reread = async () => userDetailSchema.parse(await (await get(`/v1/users/${userId}`)).json()).subscriptions.find((s) => s.id === sub.id)!
    const tpath = `/v1/subscriptions/${sub.id}/traffic-override`
    const spath = `/v1/subscriptions/${sub.id}/speed-override`

    // 校验：模式不认、limit 缺失、跟随套餐还带 limit、多余字段
    expect(await (await send('POST', tpath, { mode: 'x' })).json()).toMatchObject({ error: { fields: { mode: expect.any(String) } } })
    expect((await send('POST', tpath, { mode: 'limit' })).status).toBe(422)
    expect((await send('POST', tpath, { mode: 'plan', limit_bytes: 1 })).status).toBe(422)
    expect((await send('POST', tpath, { mode: 'plan', reason: 'x' })).status).toBe(400)
    expect((await send('POST', spath, { throttle_kbps: -1 })).status).toBe(422)

    const gib30 = 30 * 2 ** 30
    expect((await send('POST', tpath, { mode: 'limit', limit_bytes: gib30 })).status).toBe(200)
    let after = await reread()
    expect(after.traffic_override).toBe('limit')
    expect(after.traffic_override_bytes).toBe(gib30)
    expect((await send('POST', tpath, { mode: 'unlimited' })).status).toBe(200)
    after = await reread()
    expect(after.traffic_override).toBe('unlimited')
    expect(after.traffic_override_bytes).toBeNull()
    expect((await send('POST', tpath, { mode: 'plan' })).status).toBe(200)
    after = await reread()
    expect(after.traffic_override).toBe('plan')

    expect((await send('POST', spath, { throttle_kbps: 2048 })).status).toBe(200)
    expect((await reread()).throttle_override_kbps).toBe(2048)
    expect((await send('POST', spath, { throttle_kbps: null })).status).toBe(200)
    expect((await reread()).throttle_override_kbps).toBeNull()

    // 「调整」表单：多项一次交，任一项失败整笔还原，字段错误收成表单键
    const apath = `/v1/subscriptions/${sub.id}/adjust`
    expect((await send('POST', apath, {})).status).toBe(422)
    expect((await send('POST', apath, { reason: 'x' })).status).toBe(400)
    const past = new Date(Date.now() - 3_600_000).toISOString()
    const failed = await send('POST', apath, { traffic: { mode: 'limit', limit_bytes: gib30 }, period_end: past })
    expect(failed.status).toBe(422)
    expect(await failed.json()).toMatchObject({ error: { fields: { period_end: expect.any(String) } } })
    expect((await reread()).traffic_override).toBe('plan')
    const ok = await send('POST', apath, { traffic: { mode: 'limit', limit_bytes: gib30 }, used_bytes: 2 ** 30, speed: { throttle_kbps: 512 }, devices: { limit: 4 }, admin_note: '调整备注' })
    expect(ok.status).toBe(200)
    expect(await ok.json()).toEqual({ applied: ['admin_note', 'traffic', 'used_bytes', 'throttle_kbps', 'device_limit'] })
    after = await reread()
    expect(after.traffic_override_bytes).toBe(gib30)
    expect(after.quotas.find((q) => q.metric === 'traffic.bytes')!.consumed).toBe(2 ** 30)
    expect(after.throttle_override_kbps).toBe(512)
    expect(after.device_limit_override).toBe(4)
    expect(userDetailSchema.parse(await (await get(`/v1/users/${userId}`)).json()).admin_note).toBe('调整备注')
  })
})
