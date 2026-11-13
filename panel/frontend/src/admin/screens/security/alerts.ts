import { z } from 'zod'

// ---------------------------------------------------------------------------
// 告警中心（notify/handler/alerts.go 的 DTO，键逐个对照）。纯数据与文案，组件在 AlertsTab.tsx。
// 外框（侧栏徽标、工作台抽屉）也用这里的 schema，所以这个文件只放 zod 与纯函数，不 import 组件。
// ---------------------------------------------------------------------------

export const ALERT_SOURCES = ['node_defense', 'sub_defense', 'access', 'integrity', 'system'] as const
export const ALERT_SEVERITIES = ['info', 'warn', 'critical'] as const

export const alertSchema = z.object({
  id: z.string(),
  source: z.enum(ALERT_SOURCES),
  severity: z.enum(ALERT_SEVERITIES),
  title: z.string(),
  server: z.string(),
  detail: z.string(),
  advice: z.string(),
  trace: z.string(),
  hits: z.number().int(),
  first_at: z.string(),
  last_at: z.string(),
  acked_at: z.string().nullable(),
})
export type AdminAlert = z.output<typeof alertSchema>
export type AlertSource = AdminAlert['source']
export type AlertSeverity = AdminAlert['severity']

export const alertsResponse = z.object({ alerts: z.array(alertSchema), total: z.number().int(), open: z.number().int() })
export const ackAllResponse = z.object({ acked: z.number().int() })

export type AlertState = 'open' | 'all'

export const ALERT_SOURCE_LABEL: Record<AlertSource, string> = {
  node_defense: '节点防御',
  sub_defense: '订阅防御',
  access: '访问记录',
  integrity: '数据巡检',
  system: '系统组件',
}

export const ALERT_SEVERITY_LABEL: Record<AlertSeverity, string> = { info: '提示', warn: '警告', critical: '严重' }
export const ALERT_SEVERITY_TONE: Record<AlertSeverity, 'info' | 'warn' | 'danger'> = { info: 'info', warn: 'warn', critical: 'danger' }

/** 地址上的筛选：只认 all，其余（含没给）都是待处理 */
export function alertStateFromQuery(q: URLSearchParams): AlertState {
  return q.get('state') === 'all' ? 'all' : 'open'
}

/** 「来源 · 节点 · 第 N 次」：节点为空、只触发一次的不写 */
export function alertMeta(a: Pick<AdminAlert, 'source' | 'server' | 'hits'>): string {
  const parts: string[] = [ALERT_SOURCE_LABEL[a.source]]
  if (a.server) parts.push(a.server)
  if (a.hits > 1) parts.push(`已触发 ${a.hits} 次`)
  return parts.join(' · ')
}

/**
 * 告警的「溯源」链接：后端只给 account=<用户 id> 或 ip=<地址>（notify 的 traceOf），这里再按同样两种形状认一遍，
 * 认不出就不给链接，免得把别的东西拼进地址。
 */
export function alertTraceQuery(trace: string): { account: string } | { ip: string } | null {
  const m = /^(account|ip)=([0-9a-fA-F:.-]{2,64})$/.exec(trace)
  const key = m?.[1]
  const value = m?.[2]
  if (!value) return null
  return key === 'account' ? { account: value } : { ip: value }
}

/** 侧栏徽标与页签数字的悬停口径 */
export function alertBadgeLabel(open: number): string {
  return `待确认告警 ${open} 条`
}
