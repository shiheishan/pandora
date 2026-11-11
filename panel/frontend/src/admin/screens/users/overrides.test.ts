import { describe, expect, it } from 'vitest'
import { cycleTrafficView, parseSpeedKbps, parseTrafficGiB, speedView } from './overrides'
import { GiB } from './subEdit'

describe('长期覆盖的显示与输入', () => {
  it('每期流量：跟随套餐、单独设置、不限', () => {
    expect(cycleTrafficView({ traffic_override: 'plan', traffic_override_bytes: null, plan_traffic_bytes: 100 * GiB })).toMatchObject({ source: 'plan', planText: '100 GB' })
    expect(cycleTrafficView({ traffic_override: 'limit', traffic_override_bytes: 30 * GiB, plan_traffic_bytes: 100 * GiB })).toMatchObject({ source: 'override', text: '30.0 GB' })
    expect(cycleTrafficView({ traffic_override: 'unlimited', traffic_override_bytes: null, plan_traffic_bytes: null })).toEqual({ source: 'override', text: '不限', planText: '不限' })
  })

  it('限速：0 与 null 都是不限速，kbps 显示成 Mbps', () => {
    expect(speedView({ throttle_override_kbps: null, plan_throttle_kbps: 10000 })).toEqual({ source: 'plan', text: '10 Mbps', planText: '10 Mbps' })
    expect(speedView({ throttle_override_kbps: 0, plan_throttle_kbps: 10000 })).toMatchObject({ source: 'override', text: '不限速' })
    expect(speedView({ throttle_override_kbps: 2048, plan_throttle_kbps: null })).toEqual({ source: 'override', text: '2.048 Mbps', planText: '不限速' })
  })

  it('每期流量输入：GiB 转字节，越界或乱写报错', () => {
    expect(parseTrafficGiB(' 30 ')).toEqual({ bytes: 30 * GiB })
    expect(parseTrafficGiB('0')).toEqual({ bytes: 0 })
    expect(parseTrafficGiB('1.5')).toEqual({ bytes: 1.5 * GiB })
    expect(parseTrafficGiB('10240')).toEqual({ bytes: 10240 * GiB })
    for (const bad of ['', '-1', 'abc', '10240.01', '1e3']) expect(parseTrafficGiB(bad)).toHaveProperty('error')
  })

  it('限速输入：Mbps 转 kbps，必须大于 0、不超过 10000 Mbps', () => {
    expect(parseSpeedKbps('2')).toEqual({ kbps: 2000 })
    expect(parseSpeedKbps('0.001')).toEqual({ kbps: 1 })
    expect(parseSpeedKbps('10000')).toEqual({ kbps: 10_000_000 })
    for (const bad of ['', '0', '0.0004', '10000.001', 'x']) expect(parseSpeedKbps(bad)).toHaveProperty('error')
  })
})
