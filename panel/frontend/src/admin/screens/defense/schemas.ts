import { z } from 'zod'

// ---------------------------------------------------------------------------
// 节点防御（node/handler/defense.go：defenseOverviewResponse、defenseSettingsDTO）
// ---------------------------------------------------------------------------
export const DEFENSE_MODES = ['off', 'monitor', 'enforce'] as const
export type DefenseMode = (typeof DEFENSE_MODES)[number]

const totalsSchema = z.object({
  events: z.number().int(),
  sources: z.number().int(),
  authenticated_events: z.number().int(),
  authenticated_sources: z.number().int(),
  observe_only_events: z.number().int(),
  level1_sources: z.number().int(),
  level2_sources: z.number().int(),
  level3_sources: z.number().int(),
})

const scenarioSchema = z.object({ code: z.number().int(), name: z.string(), events: z.number().int(), sources: z.number().int() })

const hourSchema = z.object({ hour: z.string(), events: z.number().int(), sources: z.number().int() })

export const NETWORK_KINDS = ['datacenter', 'scanner', 'education', 'mobile', 'isp', 'private', 'unknown'] as const
export type NetworkKind = (typeof NETWORK_KINDS)[number]

const classSchema = z.object({
  kind: z.enum(NETWORK_KINDS),
  /** unknown 时为空串 */
  confidence: z.enum(['high', 'medium', 'low', '']),
  /** 中国大陆（港澳台不算） */
  domestic: z.boolean(),
  /** 0 = ASN 表里没有这个地址 */
  asn: z.number().int(),
  as_name: z.string(),
  country: z.string(),
  /** 稳定短码，如 asn_vendor:ALIBABA、geo:datacenter */
  evidence: z.array(z.string()),
})
export type SourceClass = z.output<typeof classSchema>

const sourceSchema = z.object({
  /** IPv4 原样，IPv6 带 /64 */
  source: z.string(),
  events: z.number().int(),
  max_level: z.number().int(),
  scenarios: z.array(z.string()),
  servers: z.number().int(),
  first_seen: z.string(),
  last_seen: z.string(),
  observe_only: z.boolean(),
  class: classSchema,
})

const intelSchema = z.object({
  loaded: z.boolean(),
  fetched_at: z.string().nullable(),
  rows4: z.number().int(),
  rows6: z.number().int(),
  asns: z.number().int(),
  last_success_at: z.string().nullable(),
  last_error: z.string(),
  last_error_at: z.string().nullable(),
  failures: z.number().int(),
  /** 生效的数据集读不出来，已退回上一版 */
  fell_back: z.boolean(),
  /** 超过 48 小时没有成功更新 */
  stale: z.boolean(),
})
export type DefenseIntel = z.output<typeof intelSchema>

const serverSchema = z.object({
  server_id: z.string(),
  name: z.string(),
  reported_at: z.string(),
  mode: z.string(),
  tripped: z.boolean(),
  tracked_sources: z.number().int(),
  throttled_handshakes: z.number().int(),
  refused_fallbacks: z.number().int(),
  tarpitted: z.number().int(),
  udp_observed: z.number().int(),
  would_degrade: z.number().int(),
  would_tarpit: z.number().int(),
  degraded_events: z.number().int(),
  panics: z.number().int(),
  dropped_buckets: z.number().int(),
  /** 节点实际生效的各级状态，形如 "L2=enforce,L3=monitor,L4=monitor,L5=monitor"；旧节点为空串 */
  effective_levels: z.string(),
  /** 节点已应用的开关修订号；0 = 还没应用过 */
  applied_revision: z.number().int(),
})
export type DefenseServer = z.output<typeof serverSchema>

export const overviewResponse = z.object({
  window_hours: z.number().int(),
  generated_at: z.string(),
  totals: totalsSchema,
  scenarios: z.array(scenarioSchema),
  hours: z.array(hourSchema),
  top_sources: z.array(sourceSchema),
  servers: z.array(serverSchema),
  /** ASN 数据集状态；读不到时为 null */
  ip_intel: intelSchema.nullable(),
})
export type DefenseOverview = z.output<typeof overviewResponse>
export type DefenseScenario = z.output<typeof scenarioSchema>
export type DefenseHour = z.output<typeof hourSchema>
export type DefenseSource = z.output<typeof sourceSchema>

export const settingsResponse = z.object({
  mode: z.enum(DEFENSE_MODES),
  level2: z.enum(DEFENSE_MODES),
  level3: z.enum(DEFENSE_MODES),
  level4: z.enum(DEFENSE_MODES),
  level5: z.enum(DEFENSE_MODES),
  revision: z.number().int(),
  updated_at: z.string(),
})
export type DefenseSettings = z.output<typeof settingsResponse>
