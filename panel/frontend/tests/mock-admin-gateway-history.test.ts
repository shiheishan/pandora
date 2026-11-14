import type { Server } from 'node:http'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { MOCK_ACCOUNTS } from '../dev/mock-api'
import { gatewayHistoryResponse } from '../src/admin/screens/security/gateway-history'
import { bearer, close, loginAs, mockFetch, serve } from './mock-helpers'

describe('mock api · isolated gateway history', () => {
  let server: Server, base: string, auth: Record<string, string>
  beforeAll(async () => {
    ;({ server, base } = await serve('admin'))
    auth = bearer((await loginAs(base, MOCK_ACCOUNTS.admin)).access_token)
  })
  afterAll(() => close(server))
  it('lists and filters the exact Go shape', async () => {
    const call = (query: string) => mockFetch(base, auth, 'GET', `/v1/guard/gateway-history${query}`)
    const all = gatewayHistoryResponse.parse(await (await call('')).json())
    expect(all.total).toBe(9)
    const single = gatewayHistoryResponse.parse(await (await call('?kind=case')).json())
    expect(single.total).toBe(1)
    expect(single.rows[0]!.kind).toBe('case')
    const local = gatewayHistoryResponse.parse(await (await call('?ip=127.0.0.1')).json())
    expect(local.rows[0]!.source_quality).toBe('loopback')
    expect((await call('?kind=invalid')).status).toBe(422)
    expect((await call('?user_id=wrong')).status).toBe(422)
    expect((await call('?limit=no')).status).toBe(422)
  })
})
