import { z } from 'zod'

export const HISTORY_KINDS = [
  ['request', '订阅请求'], ['alert', '告警'], ['case', '案件'], ['snapshot', '证据快照'],
  ['case_event', '案件记录'], ['verdict', '历史判定'], ['rule_hit', '规则线索'], ['token_history', '换链记录'], ['daily', '每日汇总'],
] as const

export const gatewayHistoryResponse = z.object({
  rows: z.array(z.object({
    source_id: z.string(), batch_id: z.string(), kind: z.string(), at: z.string(),
    user_id: z.string().nullable(), email: z.string(), ip: z.string(),
    source_quality: z.enum(['recorded', 'loopback', 'private', 'unknown']),
    summary: z.string(), evidence: z.record(z.string(), z.unknown()), sha256: z.string(),
  })),
  total: z.number().int(),
})
export type GatewayHistoryRow = z.output<typeof gatewayHistoryResponse>['rows'][number]

/** 回环和未记录的来源不能用于认人或一键加名单。IPv4 映射 IPv6 同样处理。 */
export function sourceQuality(ip: string): 'recorded' | 'loopback' | 'unknown' {
  const v = ip.trim().toLowerCase().replace(/^::ffff:/, '')
  if (!v) return 'unknown'
  if (v === '::1' || v === '0:0:0:0:0:0:0:1' || /^127\.\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(v)) return 'loopback'
  return 'recorded'
}

export function sourceText(ip: string, quality: 'recorded' | 'loopback' | 'private' | 'unknown' = sourceQuality(ip)): string {
  if (quality === 'loopback') return `${ip} · 回环，真实来源未记录`
  if (!ip) return '真实来源未记录'
  return ip
}
