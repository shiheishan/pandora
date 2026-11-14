import { describe, expect, it } from 'vitest'
import { gatewayHistoryResponse, sourceQuality, sourceText } from './gateway-history'

describe('gateway history source evidence', () => {
  it('marks loopback including mapped IPv6 without trusting it', () => {
    for (const ip of ['127.0.0.1', '127.99.144.44', '::1', '::ffff:127.0.0.1']) {
      expect(sourceQuality(ip)).toBe('loopback')
      expect(sourceText(ip)).toContain('真实来源未记录')
    }
    expect(sourceQuality('198.51.100.2')).toBe('recorded')
    expect(sourceText('')).toBe('真实来源未记录')
  })
  it('accepts empty history but not missing contract fields', () => {
    expect(gatewayHistoryResponse.parse({ rows: [], total: 0 })).toEqual({ rows: [], total: 0 })
    expect(() => gatewayHistoryResponse.parse({ rows: [{}], total: 1 })).toThrow()
  })
})
