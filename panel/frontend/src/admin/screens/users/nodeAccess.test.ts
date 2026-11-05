import { describe, expect, it } from 'vitest'
import { accessRange, accessSourceText, accessTarget, gapLines, gapReasonText } from './nodeAccess'

describe('节点访问页签的纯函数', () => {
  it('区间按 UTC 日算，含今天', () => {
    const now = new Date('2026-11-05T01:30:00+08:00') // UTC 还是 11-04
    expect(accessRange('1', now)).toEqual({ from: '2026-11-04', to: '2026-11-04' })
    expect(accessRange('7', now)).toEqual({ from: '2026-10-29', to: '2026-11-04' })
    expect(accessRange('31', new Date('2026-11-05T12:00:00Z'))).toEqual({ from: '2026-10-06', to: '2026-11-05' })
  })

  it('缺口原因翻成人话，不认识的原样显示', () => {
    expect(gapReasonText('queue_full')).toContain('队列')
    expect(gapReasonText('weird')).toBe('weird')
  })

  it('同一天同原因的缺口合并成一行，新的在前', () => {
    const lines = gapLines([
      { server_id: 'a', day: '2026-11-03', reason: 'queue_full', windows: 1, lost: 3 },
      { server_id: 'b', day: '2026-11-03', reason: 'queue_full', windows: 2, lost: 4 },
      { server_id: 'a', day: '2026-11-04', reason: 'disk_full', windows: 1, lost: 0 },
    ])
    expect(lines).toHaveLength(2)
    expect(lines[0]).toContain('2026-11-04')
    expect(lines[1]).toContain('2 台服务器')
    expect(lines[1]).toContain('3 个时间窗')
    expect(lines[1]).toContain('约 7 条')
    expect(lines[0]).not.toContain('约')
  })

  it('目标与来源文案', () => {
    expect(accessTarget({ dst: 'example.com', port: 443, network: 'tcp' })).toBe('example.com:443 · TCP')
    expect(accessTarget({ dst: '203.0.113.9', port: 0, network: 'udp' })).toBe('203.0.113.9 · UDP')
    expect(accessSourceText({ src_masked: '203.0.113.*', geo: '', network_kind: '' })).toBe('203.0.113.*')
    expect(accessSourceText({ src_masked: '203.0.113.*', geo: '香港', network_kind: 'datacenter' })).toBe('203.0.113.*（香港 · 机房）')
  })
})
