import { describe, expect, it } from 'vitest'
import {
  buildPolicyBody,
  buildRuleBody,
  canEnforce,
  defaultTTL,
  emptyRuleForm,
  evidenceBrief,
  nodeRulesSync,
  originText,
  policySummary,
  reasonText,
  rejectedNote,
  ruleExpiryText,
  statusTone,
  ttlOptions,
  ttlText,
} from './rules'
import type { DefensePolicy, DefenseRule, RulesBundle, RulesNode } from './schemas'

const rule = (over: Partial<DefenseRule> = {}): DefenseRule => ({
  id: 1,
  prefix: '203.0.113.9/32',
  level: 4,
  reason: 2,
  origin: 'auto',
  status: 'active',
  note: '',
  evidence: [
    { code: 'score', points: 90, detail: 'severe' },
    { code: 'multi_port', points: 35, detail: '同一来源碰了本机多个端口' },
    { code: 'auth_attack', points: 15, detail: '认证失败或重放' },
    { code: 'probe_traffic', points: 10, detail: '握手异常' },
    { code: 'sustained', points: 10, detail: '连续 6 小时都有活动' },
  ],
  strikes: 1,
  ttl_seconds: 600,
  created_at: '2026-10-30T08:00:00Z',
  expires_at: '2026-10-30T08:10:00Z',
  activated_at: '2026-10-30T08:00:00Z',
  confirmed_at: null,
  revoked_at: null,
  ...over,
})

const policy = (over: Partial<DefensePolicy> = {}): DefensePolicy => ({
  key: 'cn_datacenter',
  mode: 'monitor',
  revision: 1,
  note: '',
  updated_at: '2026-10-30T08:00:00Z',
  intel_loaded: true,
  gate_ok: false,
  gate_reasons: [],
  ...over,
})

const bundle = (over: Partial<RulesBundle> = {}): RulesBundle => ({
  seq: 5, key_id: '0123456789abcdef', issued_at: '2026-10-30T08:00:00Z', rules: 3412, manual: 1, auto: 2, policy: 3409, skipped: 0, policy_mode: 'monitor', notes: [], ...over,
})

const node = (over: Partial<RulesNode> = {}): RulesNode => ({
  server_id: 's1', name: 'hk', reported_at: '2026-10-30T08:00:00Z', rules_seq: 5, rules_active: 3412, rules_rejected: 0, breaker_trips: 0, rule_drops: 0, would_rule_drop: 0, ...over,
})

const fmt = (iso: string) => `<${iso.slice(11, 16)}>`

describe('labels', () => {
  it('reason codes map to Chinese and unknown ones stay visible', () => {
    expect([1, 2, 3, 4].map(reasonText)).toEqual(['手工', '画像评分', '国内机房策略', '重犯升级'])
    expect(reasonText(99)).toBe('原因 99')
  })
  it('status tones: only pending draws attention', () => {
    expect(statusTone('pending')).toBe('warn')
    expect(statusTone('active')).toBe('ok')
    expect(statusTone('revoked')).toBe('neutral')
    expect(statusTone('expired')).toBe('neutral')
  })
  it('origin text', () => {
    expect(originText(rule({ origin: 'auto' }))).toBe('自动')
    expect(originText(rule({ origin: 'manual' }))).toBe('手工')
  })
  it('ttlText picks the largest whole unit', () => {
    expect([600, 3600, 6 * 3600, 86400, 7 * 86400, 90].map(ttlText)).toEqual(['10 分钟', '1 小时', '6 小时', '1 天', '7 天', '90 秒'])
  })
})

describe('ttl options mirror the server bounds', () => {
  it('L4 stays within 1 minute..24 hours, L5 within 1 hour..30 days', () => {
    const l4 = ttlOptions(4).map((o) => Number(o.value))
    const l5 = ttlOptions(5).map((o) => Number(o.value))
    expect(Math.min(...l4)).toBeGreaterThanOrEqual(60)
    expect(Math.max(...l4)).toBeLessThanOrEqual(24 * 3600)
    expect(Math.min(...l5)).toBeGreaterThanOrEqual(3600)
    expect(Math.max(...l5)).toBeLessThanOrEqual(30 * 86400)
  })
  it('the default is always one of the options', () => {
    for (const level of [4, 5] as const) expect(ttlOptions(level).map((o) => o.value)).toContain(defaultTTL(level))
  })
})

describe('ruleExpiryText', () => {
  it('describes each status', () => {
    expect(ruleExpiryText(rule({ status: 'pending' }), fmt)).toBe('提议有效至 <08:10>')
    expect(ruleExpiryText(rule({ status: 'active' }), fmt)).toBe('<08:10> 到期')
    expect(ruleExpiryText(rule({ status: 'expired' }), fmt)).toBe('<08:10> 已到期')
    expect(ruleExpiryText(rule({ status: 'revoked', revoked_at: '2026-10-30T08:05:00Z' }), fmt)).toBe('<08:05> 撤销')
    expect(ruleExpiryText(rule({ status: 'revoked', revoked_at: null }), fmt)).toBe('已撤销')
  })
})

describe('evidenceBrief', () => {
  it('leads with the score and keeps at most three reasons', () => {
    expect(evidenceBrief(rule())).toBe('评分 90；同一来源碰了本机多个端口；认证失败或重放；握手异常')
    expect(evidenceBrief(rule(), 1)).toBe('评分 90；同一来源碰了本机多个端口')
  })
  it('manual rules have nothing to show', () => {
    expect(evidenceBrief(rule({ evidence: [] }))).toBe('')
  })
})

describe('buildRuleBody', () => {
  it('requires a prefix and trims input', () => {
    const bad = buildRuleBody(emptyRuleForm)
    expect(bad.ok).toBe(false)
    if (!bad.ok) expect(bad.errors.prefix).toBeTruthy()
    const ok = buildRuleBody({ ...emptyRuleForm, prefix: ' 203.0.113.9 ', note: ' 手工 ', level: 5, ttl: String(7 * 86400) })
    expect(ok).toEqual({ ok: true, body: { prefix: '203.0.113.9', level: 5, ttl_seconds: 604800, note: '手工' } })
  })
  it('rejects overlong notes by characters, not bytes', () => {
    expect(buildRuleBody({ ...emptyRuleForm, prefix: '1.2.3.4', note: '字'.repeat(200) }).ok).toBe(true)
    const bad = buildRuleBody({ ...emptyRuleForm, prefix: '1.2.3.4', note: '字'.repeat(201) })
    expect(bad.ok).toBe(false)
  })
})

describe('buildPolicyBody', () => {
  it('needs a reason and an actual change', () => {
    const cur = policy()
    const noNote = buildPolicyBody({ mode: 'off', note: '  ' }, cur)
    expect(noNote.ok).toBe(false)
    if (!noNote.ok) expect(noNote.errors.note).toBeTruthy()
    const same = buildPolicyBody({ mode: 'monitor', note: '理由' }, cur)
    expect(same.ok).toBe(false)
    if (!same.ok) expect(same.errors.mode).toBeTruthy()
    expect(buildPolicyBody({ mode: 'off', note: ' 先关掉 ' }, cur)).toEqual({ ok: true, body: { mode: 'off', note: '先关掉' } })
  })
  it('enforce is gated on the replay result', () => {
    expect(canEnforce(policy({ gate_ok: false }))).toBe(false)
    expect(canEnforce(policy({ gate_ok: true }))).toBe(true)
  })
})

describe('policySummary', () => {
  it('explains each mode in terms of what nodes do', () => {
    expect(policySummary(policy({ mode: 'off' }), null)).toContain('关闭')
    expect(policySummary(policy({ intel_loaded: false }), null)).toContain('ASN 数据还没加载')
    expect(policySummary(policy({ mode: 'monitor' }), bundle())).toContain('3409 条')
    expect(policySummary(policy({ mode: 'monitor' }), bundle())).toContain('只记账')
    expect(policySummary(policy({ mode: 'enforce' }), bundle())).toContain('强制执行')
    expect(policySummary(policy({ mode: 'monitor' }), null)).toContain('0 条')
  })
})

describe('nodeRulesSync', () => {
  const now = new Date('2026-10-30T08:02:00Z')
  it('stale beats everything else', () => {
    expect(nodeRulesSync(node({ reported_at: '2026-10-30T07:00:00Z' }), bundle(), now).kind).toBe('stale')
  })
  it('no bundle yet', () => {
    expect(nodeRulesSync(node({ rules_seq: 0 }), null, now).kind).toBe('idle')
  })
  it('never received a bundle', () => {
    expect(nodeRulesSync(node({ rules_seq: 0 }), bundle(), now).kind).toBe('none')
  })
  it('behind and synced', () => {
    const behind = nodeRulesSync(node({ rules_seq: 3 }), bundle({ seq: 5 }), now)
    expect(behind.kind).toBe('behind')
    expect(behind.detail).toContain('第 5 版')
    expect(behind.detail).toContain('第 3 版')
    expect(nodeRulesSync(node({ rules_seq: 5 }), bundle({ seq: 5 }), now).kind).toBe('synced')
  })
  it('15 minutes is the stale boundary', () => {
    expect(nodeRulesSync(node({ reported_at: '2026-10-30T07:47:00Z' }), bundle(), now).kind).toBe('synced') // 15 分钟整
    expect(nodeRulesSync(node({ reported_at: '2026-10-30T07:46:59Z' }), bundle(), now).kind).toBe('stale')
  })
})

describe('rejectedNote', () => {
  it('stays empty until something was rejected', () => {
    expect(rejectedNote(node())).toBe('')
    expect(rejectedNote(node({ rules_rejected: 2 }))).toBe('拒收 2 次')
    expect(rejectedNote(node({ rules_rejected: 2, breaker_trips: 1 }))).toContain('断路器触发 1 次')
  })
})
