import type { TagTone } from '../../../ui'
import type { Exemption, ExemptionKind, ReplayReport, ReplaySource } from './schemas'

// 删豁免要写原因，与规则、策略共用一处校验（rules.ts）
export { buildWriteReason } from './rules'

// ---------------------------------------------------------------------------
// 误判回放与豁免名单
// ---------------------------------------------------------------------------
export const EXEMPT_LABEL: Readonly<Record<ExemptionKind, string>> = {
  '': '未登记',
  manual: '已登记',
  infra: '自家服务器',
  learned: '自动豁免',
}

export function exemptTone(kind: ExemptionKind): TagTone {
  if (kind === '') return 'warn'
  if (kind === 'learned') return 'info'
  return 'ok'
}

export const exemptTitle = (s: ReplaySource): string =>
  s.exemption === 'learned'
    ? '最近 7 天认证成功过，运行期自动不处置；不续期会过期，也不算“有人确认过”，上线前仍要人工登记'
    : s.exemption === ''
      ? '认证成功的真用户来自这个网段，封国内机房会误伤；请确认后登记豁免'
      : s.exempt_note

/** 一个来源对应的豁免网段：IPv4 写成 /32，IPv6 来源本身就是 /64 */
export const prefixOfSource = (source: string): string => (source.includes('/') ? source : `${source}/32`)

export function observedText(r: ReplayReport): string {
  if (r.observed_since === null) return '还没开始'
  return `${r.observed_days} / ${r.min_days} 天`
}

/** 页首一句话：现在能不能启用“封国内机房” */
export function gateSummary(r: ReplayReport): { tone: TagTone; label: string } {
  return r.gate_ok ? { tone: 'ok', label: '可以启用' } : { tone: 'warn', label: '暂不能启用' }
}

export const EXPIRY_OPTIONS: ReadonlyArray<{ value: string; label: string }> = [
  { value: '0', label: '不过期' },
  { value: '7', label: '7 天' },
  { value: '30', label: '30 天' },
  { value: '90', label: '90 天' },
  { value: '365', label: '1 年' },
]

export const NOTE_MAX = 200

export interface ExemptionForm {
  prefix: string
  note: string
  /** EXPIRY_OPTIONS 的 value：天数，0 = 不过期 */
  days: string
}

export const emptyExemptionForm: ExemptionForm = { prefix: '', note: '', days: '0' }

export interface ExemptionBody {
  prefix: string
  note: string
  expires_at: string | null
}

export type BuiltBody = { ok: true; body: ExemptionBody } | { ok: false; errors: Record<string, string> }

/** 前端只挡明显的空值与超长；网段是否合法、是否太宽以服务端为准。
 * 备注必填：豁免会让一段地址一直不被封，事后要说得清为什么。 */
export function buildExemptionBody(form: ExemptionForm, now: Date): BuiltBody {
  const errors: Record<string, string> = {}
  const prefix = form.prefix.trim()
  if (prefix === '') errors.prefix = '必填：网段（如 203.0.113.0/24）或单个地址'
  const note = form.note.trim()
  if (note === '') errors.note = '必填：写明为什么豁免（会进审计）'
  else if ([...note].length > NOTE_MAX) errors.note = `备注最多 ${NOTE_MAX} 字`
  if (Object.keys(errors).length > 0) return { ok: false, errors }
  const days = Number(form.days)
  const expires_at = days > 0 ? new Date(now.getTime() + days * 86_400_000).toISOString() : null
  return { ok: true, body: { prefix, note, expires_at } }
}

/** 到期时间那一列：长期有效 / 某时到期 / 某时已到期 */
export function expiryText(e: Exemption, format: (iso: string) => string): string {
  if (e.expires_at === null) return '长期有效'
  return e.active ? `${format(e.expires_at)} 到期` : `${format(e.expires_at)} 已到期`
}
