import { describe, expect, it } from 'vitest'
import { GIB } from '../../../core/format'
import { NO_POOL_HINT } from './basic-form'
import { joinIds, settingsBody, settingsFormFrom } from './settings-form'

const node = {
  pools: [{ id: 'b', name: 'B' }, { id: 'a', name: 'A' }],
  allow_standalone_sale: false,
  relay_only: false,
  speed_limit_kbps: 1500,
  // 输入框只显示两位小数：1.23 GiB，转回字节对不上原值
  traffic: { limit_bytes: Math.round(1.2345 * GIB), reset_day: 1, used_bytes: 0, reset_at: '2026-12-01T00:00:00Z', exceeded_at: null },
  traffic_rate_schedule: [{ start: '00:00', end: '08:00', rate: 0.5 }],
  tags: ['香港', '原生'],
} as unknown as Parameters<typeof settingsFormFrom>[0]
const saved = settingsFormFrom(node)
const body = (patch: Partial<typeof saved>, active = true) => settingsBody({ ...saved, ...patch }, saved, active)

describe('settingsBody', () => {
  it('sends only what changed and leaves an untouched limit alone', () => {
    expect(body({})).toBeNull()
    expect(body({ tags: '香港，新的' })).toEqual({ body: { tags: ['香港', '新的'] } })
    expect(body({ limit: '', resetDay: '31', speed: '2.5', relay_only: true })).toEqual({
      body: { traffic_limit_bytes: null, traffic_reset_day: 31, speed_limit_kbps: 2500, relay_only: true },
    })
  })

  it('treats the same groups in another order as unchanged', () => {
    expect(body({ pools: joinIds(['a', 'b']) })).toBeNull()
    expect(body({ pools: joinIds(['c', 'a']) })).toEqual({ body: { pool_ids: ['a', 'c'] } })
  })

  it('refuses to leave a visible node without a group, allows it for a hidden one', () => {
    expect(body({ pools: '' })).toEqual({ errors: { pool_ids: NO_POOL_HINT } })
    expect(body({ pools: '' }, false)).toEqual({ body: { pool_ids: [] } })
  })

  it('reports every bad field under the name the API uses and sends nothing', () => {
    const r = body({ limit: '-1', resetDay: '32', speed: '0', tags: 'x'.repeat(17), schedule: JSON.stringify([{ start: '22:00', end: '06:00', rate: '1' }]), relay_only: true })
    expect(Object.keys((r as { errors: object }).errors).sort()).toEqual(['speed_limit_kbps', 'tags', 'traffic_limit_bytes', 'traffic_rate_schedule', 'traffic_reset_day'])
  })
})
