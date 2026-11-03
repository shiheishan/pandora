import { z } from 'zod'

// ---------------------------------------------------------------------------
// 防御中心（guard/handler/handler.go 的 DTO，键逐个对照）
// ---------------------------------------------------------------------------
export const GUARD_MODES = ['monitor', 'enforce'] as const
export type GuardMode = (typeof GUARD_MODES)[number]

export const RULE_KINDS = ['ip', 'ua', 'token'] as const
export type RuleKind = (typeof RULE_KINDS)[number]
export const RULE_ACTIONS = ['deny', 'allow'] as const
export type RuleAction = (typeof RULE_ACTIONS)[number]
export const RULE_SCOPES = ['subscription', 'site', 'all'] as const
export type RuleScope = (typeof RULE_SCOPES)[number]

export const settingsSchema = z.object({
  mode: z.enum(GUARD_MODES),
  sub_ip_per_minute: z.number().int(),
  block_datacenter: z.boolean(),
  block_scanner: z.boolean(),
  updated_at: z.string(),
})
export type GuardSettings = z.output<typeof settingsSchema>

const ruleSchema = z.object({
  id: z.string(),
  kind: z.enum(RULE_KINDS),
  action: z.enum(RULE_ACTIONS),
  scope: z.enum(RULE_SCOPES),
  value: z.string(),
  note: z.string(),
  created_at: z.string(),
})
export type GuardRule = z.output<typeof ruleSchema>
export const rulesResponse = z.object({ rules: z.array(ruleSchema), total: z.number().int() })

export const addRulesResponse = z.object({ added: z.number().int(), existing: z.number().int(), invalid: z.array(z.string()) })

const eventSchema = z.object({
  id: z.string(),
  at: z.string(),
  scope: z.enum(['subscription', 'site']),
  verdict: z.enum(['would_block', 'blocked']),
  reason: z.string(),
  ip: z.string(),
  user_agent: z.string(),
  token_hash: z.string(),
  /** 按来源网络判的写 AS 名，其余为空串 */
  detail: z.string(),
})
export type GuardEvent = z.output<typeof eventSchema>
export const eventsResponse = z.object({ events: z.array(eventSchema), total: z.number().int() })

const totalsSchema = z.object({ pass: z.number().int(), would_block: z.number().int(), blocked: z.number().int() })
const trendSchema = z.object({ hour: z.string(), pass: z.number().int(), would_block: z.number().int(), blocked: z.number().int() })
const scopeStatsSchema = z.object({ totals: totalsSchema, trend: z.array(trendSchema), reasons: z.record(z.string(), z.number().int()) })
export type ScopeStats = z.output<typeof scopeStatsSchema>
export const overviewResponse = z.object({
  mode: z.enum(GUARD_MODES),
  hours: z.number().int(),
  scope: z.object({ subscription: scopeStatsSchema, site: scopeStatsSchema }),
})
