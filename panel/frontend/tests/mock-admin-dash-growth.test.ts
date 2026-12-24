import type { Server } from 'node:http'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { MOCK_ACCOUNTS } from '../dev/mock-api'
import { renewalsSchema, salesSchema, sourcesSchema } from '../src/admin/screens/dash/queries'
import { bearer, close, loginAs, serve } from './mock-helpers'

// 仪表盘「销售与续费」「来源与续费」三个读接口：假后端的回包按页面的 schema 解得开，参数校验与 Go 同口径。
describe('mock api · admin dashboard sales and growth', () => {
  let server: Server
  let base: string
  let auth: Record<string, string>
  beforeAll(async () => {
    ;({ server, base } = await serve('admin'))
    auth = bearer((await loginAs(base, MOCK_ACCOUNTS.admin)).access_token)
  })
  afterAll(() => close(server))

  const get = (path: string) => fetch(`${base}${path}`, { headers: auth })

  it('销售接口带零售与分销两个渠道', async () => {
    const s = salesSchema.parse(await (await get('/v1/dashboard/sales?days=30')).json())
    expect(s.channels.map((c) => c.channel)).toEqual(['retail', 'reseller'])
  })

  it('按来源三个维度都解得开，按邀请码看带打开次数；不认识的维度 422', async () => {
    for (const by of ['channel', 'referrer', 'invite'] as const) {
      const s = sourcesSchema.parse(await (await get(`/v1/dashboard/sources?days=7&by=${by}`)).json())
      expect(s.by).toBe(by)
      expect(s.total.signups).toBe(s.rows.reduce((n, r) => n + r.signups, 0))
      if (by === 'invite') expect(s.total.visits).toBeGreaterThan(0)
    }
    expect((await get('/v1/dashboard/sources?by=ip')).status).toBe(422)
  })

  it('续费批次给 12 周、周一起、最后两周观察中', async () => {
    const r = renewalsSchema.parse(await (await get('/v1/dashboard/renewals')).json())
    expect(r.batches).toHaveLength(12)
    expect(new Date(`${r.batches[0]!.week_start}T00:00:00Z`).getUTCDay()).toBe(1)
    expect(r.batches.map((b) => b.observing).slice(-3)).toEqual([false, true, true])
  })
})
