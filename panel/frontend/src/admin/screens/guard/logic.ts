import { formatCount } from '../../../core/format'
import type { GuardMode, GuardRule, RuleAction, RuleKind, RuleScope, ScopeStats } from './schemas'

export const MODE_LABEL: Record<GuardMode, string> = { monitor: '只记录，不拦', enforce: '开始拦截' }

export const KIND_LABEL: Record<RuleKind, string> = { ip: 'IP 或网段', ua: '客户端标识（UA）', token: '订阅令牌' }
export const ACTION_LABEL: Record<RuleAction, string> = { deny: '拦截', allow: '放行' }
export const SCOPE_LABEL: Record<RuleScope, string> = { subscription: '订阅', site: '网站', all: '订阅与网站' }

export const REASON_LABEL: Record<string, string> = {
  ip_deny: 'IP 在拦截名单里',
  ua_deny: '客户端标识在拦截名单里',
  token_deny: '令牌在拦截名单里',
  rate_ip: '同一来源 IP 拉得太频繁',
  datacenter_ip: '来源是机房或云厂商',
  scanner_ip: '来源是公开的扫描器',
}
export const reasonLabel = (r: string): string => REASON_LABEL[r] ?? r

export const VERDICT_LABEL = { would_block: '本应拦', blocked: '已拦' } as const

/** 名单值怎么显示：令牌只给哈希的前 12 位（名单里存的本来就是哈希，不是令牌） */
export function ruleValueText(r: Pick<GuardRule, 'kind' | 'value'>): string {
  return r.kind === 'token' ? `${r.value.slice(0, 12)}…` : r.value
}

export interface Rates {
  total: number
  /** 被拦或本应被拦的占比，0–100，保留一位小数 */
  hitPct: number
}

export function rates(s: ScopeStats): Rates {
  const hit = s.totals.would_block + s.totals.blocked
  const total = s.totals.pass + hit
  return { total, hitPct: total === 0 ? 0 : Math.round((hit / total) * 1000) / 10 }
}

export function rateText(r: Rates): string {
  return r.total === 0 ? '—' : `${r.hitPct}%`
}

export interface Bar {
  hour: string
  total: number
  hit: number
  /** 柱高占最高柱的百分比，有数据时至少 4% */
  pct: number
  /** 命中部分占这根柱的百分比 */
  hitPct: number
}

/** 趋势柱：每小时一根；最高的那根当 100% */
export function trendBars(s: ScopeStats): Bar[] {
  const rows = s.trend.map((p) => ({ hour: p.hour, total: p.pass + p.would_block + p.blocked, hit: p.would_block + p.blocked }))
  const top = rows.reduce((m, r) => Math.max(m, r.total), 0)
  return rows.map((r) => ({
    ...r,
    pct: top === 0 || r.total === 0 ? 0 : Math.max(4, Math.round((r.total / top) * 100)),
    hitPct: r.total === 0 ? 0 : Math.round((r.hit / r.total) * 100),
  }))
}

/** 拦截原因按次数从多到少 */
export function reasonRows(s: ScopeStats): Array<{ reason: string; label: string; n: number }> {
  return Object.entries(s.reasons)
    .map(([reason, n]) => ({ reason, label: reasonLabel(reason), n }))
    .sort((a, b) => b.n - a.n || a.reason.localeCompare(b.reason))
}

export function countText(n: number): string {
  return formatCount(n)
}

/** 模式横幅：监控模式要一句话讲清「现在不拦、只记」 */
export function modeBanner(mode: GuardMode, wouldBlock: number): { tone: 'warn' | 'ok'; title: string; body: string } {
  if (mode === 'enforce') {
    return { tone: 'ok', title: '防御已开启拦截', body: '命中名单的请求会收到和「不存在」一样的页面。拦错了到「名单」里删掉那条或加一条放行。' }
  }
  return {
    tone: 'warn',
    title: '现在只记录，不拦截',
    body:
      wouldBlock > 0
        ? `这段时间有 ${formatCount(wouldBlock)} 次请求本该被拦下。先看「订阅防御」里的事件，确认里面没有付费用户，再到「防御设置」切到拦截。`
        : '还没有请求命中规则。加好名单后，先观察几天再切到拦截。',
  }
}

export interface AddForm {
  kind: RuleKind
  action: RuleAction
  scope: RuleScope
  values: string
  note: string
}

export function emptyAddForm(): AddForm {
  return { kind: 'ip', action: 'deny', scope: 'subscription', values: '', note: '' }
}

export const MAX_VALUES = 1000

/** 多行输入拆成值：按换行、逗号、空白分隔，去空行 */
export function splitValues(raw: string): string[] {
  return raw
    .split(/[\n,，;；]+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

export function addProblems(f: AddForm): Record<string, string> {
  const out: Record<string, string> = {}
  const n = splitValues(f.values).length
  if (n === 0) out.values = '至少填一条'
  else if (n > MAX_VALUES) out.values = `一次最多 ${MAX_VALUES} 条`
  if ([...f.note.trim()].length > 200) out.note = '备注最多 200 个字'
  return out
}

export function addBody(f: AddForm) {
  return { kind: f.kind, action: f.action, scope: f.scope, values: splitValues(f.values), note: f.note.trim() }
}

export function addResultText(r: { added: number; existing: number; invalid: readonly string[] }): { text: string; tone: 'ok' | 'danger' } {
  const parts = [`新增 ${r.added} 条`]
  if (r.existing > 0) parts.push(`已存在 ${r.existing} 条`)
  if (r.invalid.length > 0) parts.push(`${r.invalid.length} 条看不懂（${r.invalid.slice(0, 2).join('、')}${r.invalid.length > 2 ? '…' : ''}）`)
  return { text: parts.join('，'), tone: r.invalid.length > 0 ? 'danger' : 'ok' }
}

export interface SettingsForm {
  mode: GuardMode
  perMinute: string
  blockDatacenter: boolean
  blockScanner: boolean
}

export function settingsProblems(f: SettingsForm): Record<string, string> {
  const n = Number(f.perMinute)
  if (f.perMinute.trim() === '' || !Number.isInteger(n) || n < 0 || n > 100000) return { sub_ip_per_minute: '填 0 到 100000 的整数，0 表示不额外限制' }
  return {}
}
