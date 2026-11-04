import type { Attention } from './behaviorSchemas'

export const VERDICT_NAME: Record<string, string> = { watch: '关注', would_ban: '建议封禁' }
export const CASE_STATUS: Record<string, string> = { open: '处理中', confirmed: '已确认', false_positive: '误报', closed: '已关闭' }
export const NET_KIND: Record<string, string> = {
  isp: '家宽',
  mobile: '手机网络',
  datacenter: '机房',
  education: '教育网',
  scanner: '扫描器',
  tor: 'Tor 出口',
  private: '内网',
  unknown: '认不出',
}

/** 证据是后端存的 JSON，页面上只读：转成一行文字，过长截断 */
export function evidenceText(e: unknown): string {
  if (e === null || e === undefined) return ''
  const s = typeof e === 'string' ? e : JSON.stringify(e)
  return s.length > 300 ? `${s.slice(0, 300)}…` : s
}

/** 防御模块的待处理数：关注与建议封禁的账号 + 处理中的案件 */
export function attentionTotal(a: Attention): number {
  return a.watch + a.would_ban + a.open_cases
}

export function attentionLabel(a: Attention): string {
  const parts: string[] = []
  if (a.would_ban > 0) parts.push(`建议封禁 ${a.would_ban} 个账号`)
  if (a.watch > 0) parts.push(`关注 ${a.watch} 个账号`)
  if (a.open_cases > 0) parts.push(`处理中案件 ${a.open_cases} 个`)
  return parts.join('；')
}

/** 对比两份快照时，值转成可读文字 */
export function diffValue(v: unknown): string {
  if (v === undefined || v === null) return '（无）'
  return typeof v === 'string' ? v : JSON.stringify(v)
}

/** 粘贴的订阅内容里是否像带了水印标记（提交前的粗检查，真正的提取在后端） */
export function looksMarked(text: string): boolean {
  return /pdwm-[a-z2-7]{16}/.test(text)
}

/** 侧栏「防御」徽标与页签数字：行为判定页签 = 关注 + 建议封禁，案件页签 = 处理中案件，合起来就是侧栏那个数 */
export function guardBadges(a: Attention | undefined): { nav: { count: number; label: string } | null; tabs: Record<string, { count: number; label: string }> } {
  if (!a) return { nav: null, tabs: {} }
  const tabs: Record<string, { count: number; label: string }> = {}
  const accounts = a.watch + a.would_ban
  if (accounts > 0) tabs['defense:behavior'] = { count: accounts, label: `待复核账号 ${accounts} 个（建议封禁 ${a.would_ban}，关注 ${a.watch}）` }
  if (a.open_cases > 0) tabs['defense:cases'] = { count: a.open_cases, label: `处理中案件 ${a.open_cases} 个` }
  const total = attentionTotal(a)
  return { nav: total > 0 ? { count: total, label: attentionLabel(a) } : null, tabs }
}

/** 节点防御层的来源画像档位 */
export const BAND_NAME: Record<string, string> = { low: '低', watch: '观察', elevated: '偏高', high: '高', severe: '严重' }
