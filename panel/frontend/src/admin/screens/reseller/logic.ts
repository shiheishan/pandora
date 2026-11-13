import type { Application, Reseller, ResellerSettings } from './api'

// 校验口径与 settings/service/reseller.go 同字：折扣 0–9000 万分比（最多打一折），每日上限 1–2000 份。
export const DISCOUNT_BP_MAX = 9000
export const DAILY_LIMIT_MAX = 2000
const REJECT_MAX = 200
const NOTE_MAX = 200

export const APPLICATION_STATUS: Readonly<Record<Application['status'], { label: string; tone: 'warn' | 'ok' | 'neutral' }>> = {
  pending: { label: '待审核', tone: 'warn' },
  approved: { label: '已通过', tone: 'ok' },
  rejected: { label: '已驳回', tone: 'neutral' },
}

export const RESELLER_STATUS: Readonly<Record<Reseller['status'], { label: string; tone: 'ok' | 'danger' }>> = {
  active: { label: '正常', tone: 'ok' },
  suspended: { label: '已暂停', tone: 'danger' },
}

/** 万分比 → 编辑框里的百分数文字（2000 → "20"，1250 → "12.5"） */
export function bpToPercent(bp: number): string {
  return String(bp / 100)
}

/** 「打几折」的说法：0 → 不打折，2000 → 打 8 折，1250 → 打 8.75 折 */
export function discountText(bp: number): string {
  if (bp <= 0) return '不打折'
  const zhe = (10000 - bp) / 1000
  return `打 ${Number(zhe.toFixed(2))} 折`
}

export interface SettingsForm {
  enabled: boolean
  discount: string
  dailyLimit: string
}

export function settingsToForm(s: ResellerSettings): SettingsForm {
  return { enabled: s.enabled, discount: bpToPercent(s.discount_bp), dailyLimit: String(s.daily_limit) }
}

/** 表单 → 整份请求体；不合法的项回字段错误（键与后端 422 同名） */
export function settingsBody(f: SettingsForm): { body: ResellerSettings } | { errors: Record<string, string> } {
  const errors: Record<string, string> = {}
  const pct = f.discount.trim()
  const bp = /^\d+(\.\d{1,2})?$/.test(pct) ? Math.round(Number(pct) * 100) : NaN
  if (!Number.isFinite(bp) || bp < 0 || bp > DISCOUNT_BP_MAX) errors.discount_bp = `折扣要在 0 到 ${DISCOUNT_BP_MAX / 100}% 之间`
  const limitText = f.dailyLimit.trim()
  const limit = /^\d+$/.test(limitText) ? Number(limitText) : NaN
  if (!Number.isInteger(limit) || limit < 1 || limit > DAILY_LIMIT_MAX) errors.daily_limit = `每天上限要在 1 到 ${DAILY_LIMIT_MAX} 份之间`
  if (Object.keys(errors).length > 0) return { errors }
  return { body: { enabled: f.enabled, discount_bp: bp, daily_limit: limit } }
}

/** 驳回原因：选填，最多 200 字（同 Go） */
export function rejectReasonProblem(reason: string): string | undefined {
  return [...reason.trim()].length > REJECT_MAX ? `原因最多 ${REJECT_MAX} 个字` : undefined
}

/** 后台备注：选填，最多 200 字（同 Go） */
export function noteProblem(note: string): string | undefined {
  return [...note.trim()].length > NOTE_MAX ? `备注最多 ${NOTE_MAX} 个字` : undefined
}

/** 地址里的筛选值：认不出的回空串（= 全部） */
export function parseFilter<T extends string>(raw: string | null, allowed: readonly T[]): T | '' {
  return raw !== null && (allowed as readonly string[]).includes(raw) ? (raw as T) : ''
}
