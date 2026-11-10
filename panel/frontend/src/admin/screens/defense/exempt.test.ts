import { describe, expect, it } from 'vitest'
import { buildExemptionBody, emptyExemptionForm, exemptTone, expiryText, gateSummary, observedText, prefixOfSource } from './exempt'
import type { Exemption, ReplayReport } from './schemas'

const NOW = new Date('2026-10-30T12:00:00Z')

const report = (over: Partial<ReplayReport> = {}): ReplayReport => ({
  observed_since: '2026-10-18T12:00:00Z',
  observed_days: 12,
  min_days: 30,
  domestic_total: 0,
  uncovered: 0,
  high_uncovered: 0,
  overseas_datacenter: 0,
  gate_ok: false,
  gate_reasons: [],
  sources: [],
  ...over,
})

describe('prefixOfSource', () => {
  it('turns an IPv4 source into a /32 and leaves an IPv6 /64 source alone', () => {
    expect(prefixOfSource('203.0.113.7')).toBe('203.0.113.7/32')
    expect(prefixOfSource('2001:db8:77::/64')).toBe('2001:db8:77::/64')
  })
})

describe('gate wording', () => {
  it('says not started, then progress, and mirrors the server verdict', () => {
    expect(observedText(report({ observed_since: null, observed_days: 0 }))).toBe('还没开始')
    expect(observedText(report())).toBe('12 / 30 天')
    expect(gateSummary(report({ gate_ok: true }))).toEqual({ tone: 'ok', label: '可以启用' })
    expect(gateSummary(report())).toEqual({ tone: 'warn', label: '暂不能启用' })
  })
  it('flags an unregistered source as needing attention and a registered one as fine', () => {
    expect(exemptTone('')).toBe('warn')
    expect(exemptTone('manual')).toBe('ok')
    expect(exemptTone('infra')).toBe('ok')
    expect(exemptTone('learned')).toBe('info')
  })
})

describe('buildExemptionBody', () => {
  it('requires a prefix and caps the note by characters, not bytes', () => {
    expect(buildExemptionBody(emptyExemptionForm, NOW)).toMatchObject({ ok: false, errors: { prefix: expect.any(String) } })
    const long = buildExemptionBody({ prefix: '203.0.113.0/24', note: '字'.repeat(201), days: '0' }, NOW)
    expect(long).toMatchObject({ ok: false, errors: { note: expect.any(String) } })
    expect(buildExemptionBody({ prefix: '203.0.113.0/24', note: '字'.repeat(200), days: '0' }, NOW).ok).toBe(true)
  })
  it('trims, and turns the lifetime in days into an absolute expiry (null = no expiry)', () => {
    const forever = buildExemptionBody({ prefix: ' 203.0.113.0/24 ', note: ' 探针 ', days: '0' }, NOW)
    expect(forever).toEqual({ ok: true, body: { prefix: '203.0.113.0/24', note: '探针', expires_at: null } })
    const week = buildExemptionBody({ prefix: '203.0.113.7', note: '临时放行', days: '7' }, NOW)
    expect(week).toEqual({ ok: true, body: { prefix: '203.0.113.7', note: '临时放行', expires_at: '2026-11-06T12:00:00.000Z' } })
  })
  it('keeps the note optional (stored empty) but caps its length', () => {
    for (const blank of ['', '   ']) {
      const out = buildExemptionBody({ prefix: '203.0.113.0/24', note: blank, days: '0' }, NOW)
      expect(out).toMatchObject({ ok: true, body: { note: '' } })
    }
    expect(buildExemptionBody({ prefix: '203.0.113.0/24', note: '字'.repeat(201), days: '0' }, NOW)).toMatchObject({ ok: false, errors: { note: expect.any(String) } })
  })
})

describe('expiryText', () => {
  const base: Exemption = { id: 'x', prefix: '203.0.113.0/24', note: '', created_at: '2026-10-01T00:00:00Z', expires_at: null, active: true }
  const fmt = (iso: string) => iso.slice(0, 10)
  it('distinguishes permanent, upcoming and lapsed', () => {
    expect(expiryText(base, fmt)).toBe('长期有效')
    expect(expiryText({ ...base, expires_at: '2026-12-01T00:00:00Z' }, fmt)).toBe('2026-12-01 到期')
    expect(expiryText({ ...base, expires_at: '2026-10-02T00:00:00Z', active: false }, fmt)).toBe('2026-10-02 已到期')
  })
})
