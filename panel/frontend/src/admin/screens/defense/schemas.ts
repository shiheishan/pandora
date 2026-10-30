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
})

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
