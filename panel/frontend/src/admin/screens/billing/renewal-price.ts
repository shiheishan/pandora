import type { RenewalPriceSettings } from './schemas'

// 续费保持原价（v1/settings/renewal-price）：保留天数 1–30，与后端 settings/service/renewal_price.go 一致
const RENEWAL_KEEP_DAYS_MAX = 30

/** 天数存输入框原文：清空时不悄悄变成 0 */
export interface RenewalPriceForm {
  keep_price: boolean
  keep_days: string
}

export function renewalPriceFormFrom(v: RenewalPriceSettings): RenewalPriceForm {
  return { keep_price: v.keep_price, keep_days: String(v.keep_days) }
}

/** 文案与后端 fields.keep_days 同字 */
export function renewalPriceErrors(form: RenewalPriceForm): Record<string, string> {
  const text = form.keep_days.trim()
  if (text === '') return { keep_days: '必填' }
  if (!/^\d+$/.test(text) || Number(text) < 1 || Number(text) > RENEWAL_KEEP_DAYS_MAX) return { keep_days: '保留天数要在 1 到 30 之间' }
  return {}
}

/** 校验通过后转成请求体（两个键整份提交） */
export function renewalPriceBody(form: RenewalPriceForm): RenewalPriceSettings {
  return { keep_price: form.keep_price, keep_days: Number(form.keep_days.trim()) }
}

/** 套餐改价处的提示：开着时说清老用户怎么算，关着时为空 */
export function repriceHint(v: RenewalPriceSettings | undefined): string {
  return v?.keep_price ? `改价后新购按新价；老用户在到期后 ${v.keep_days} 天内续费仍按原价` : ''
}
