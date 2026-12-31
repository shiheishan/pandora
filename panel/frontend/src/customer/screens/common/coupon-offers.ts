import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { useApi } from '../../../shell/runtime'
import { moneyShort } from './purchase'

// 展示券（GET v1/me/coupon-offers，Go promo/handler/offers.go 的 couponOffersResponse）：
// 管理员勾了展示对象、当前登录用户此刻用得了的券。发布开关对这个账号关着时是空数组，页面就和没有这个功能一样。
// 外框弹一次（CouponPopup），选购页顶部常驻（plans/OfferBar）；点「使用」后地址带上 ?coupon=，确认页原有的逻辑接着填好。
const offerSchema = z.object({
  code: z.string(),
  name: z.string(),
  discount_type: z.enum(['percent', 'fixed']),
  /** 百分比券是万分比，定额券是分 */
  discount_value: z.number().int(),
  max_discount: z.number().int().nullable(),
  min_order_amount: z.number().int(),
  /** 空数组 = 全部套餐 */
  applicable_plan_ids: z.array(z.string()),
  valid_until: z.string().nullable(),
})
export const couponOffersSchema = z.object({ offers: z.array(offerSchema) })
export type CouponOffer = z.output<typeof offerSchema>

export function useCouponOffers() {
  const api = useApi()
  return useQuery({
    queryKey: ['customer', 'coupon-offers'],
    queryFn: ({ signal }) => api.get('v1/me/coupon-offers', couponOffersSchema, { signal }),
    select: (d) => d.offers,
    staleTime: 60_000,
  })
}

/** 券面的大字：「8 折」「8.5 折」「立减 ¥5」 */
export function offerValue(o: Pick<CouponOffer, 'discount_type' | 'discount_value'>): string {
  if (o.discount_type === 'fixed') return `立减 ${moneyShort(o.discount_value)}`
  if (o.discount_value >= 10000) return '免单'
  return `${(10000 - o.discount_value) / 1000} 折`
}

/** 券面下的一行条件：门槛、封顶、限套餐 */
export function offerRule(o: Pick<CouponOffer, 'min_order_amount' | 'max_discount' | 'applicable_plan_ids'>): string {
  const parts = [o.min_order_amount > 0 ? `满 ${moneyShort(o.min_order_amount)} 可用` : '无门槛']
  if (o.max_discount !== null) parts.push(`最多减 ${moneyShort(o.max_discount)}`)
  if (o.applicable_plan_ids.length > 0) parts.push('部分套餐可用')
  return parts.join(' · ')
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/** 倒计时：一天以上到小时，一天以内到分钟；不限期为 null，已过为「已结束」 */
export function offerLeft(validUntil: string | null, now: Date): string | null {
  if (validUntil === null) return null
  const left = new Date(validUntil).getTime() - now.getTime()
  if (left <= 0) return '已结束'
  const days = Math.floor(left / DAY)
  const hours = Math.floor((left % DAY) / HOUR)
  const minutes = Math.floor((left % HOUR) / MINUTE)
  if (days > 0) return hours > 0 ? `还剩 ${days} 天 ${hours} 小时` : `还剩 ${days} 天`
  if (hours > 0) return minutes > 0 ? `还剩 ${hours} 小时 ${minutes} 分` : `还剩 ${hours} 小时`
  return `还剩 ${Math.max(1, minutes)} 分钟`
}

/** 这张券能不能用在这个套餐上（只看限定套餐；门槛到确认页由报价说） */
export const offerFits = (o: Pick<CouponOffer, 'applicable_plan_ids'>, planId: string) =>
  o.applicable_plan_ids.length === 0 || o.applicable_plan_ids.includes(planId)

/** 给去确认页的链接带上券码（href() 拼出来的 #/checkout?…）；没有券原样返回 */
export function withCoupon(link: string, code: string | null): string {
  if (!code) return link
  return `${link}${link.includes('?') ? '&' : '?'}coupon=${encodeURIComponent(code)}`
}

// 弹过的券记在本机：每张券每人只弹一次，之后只在选购页顶部
const SEEN_KEY = 'pandora-customer-seen-offers'

export function readSeenOffers(): string[] {
  try {
    const v: unknown = JSON.parse(window.localStorage.getItem(SEEN_KEY) ?? '[]')
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

/** 记下这张券弹过了，返回新的名单（只留最近 20 个，够认出还没过期的券） */
export function markOfferSeen(seen: readonly string[], code: string): string[] {
  const next = [...seen.filter((c) => c !== code), code].slice(-20)
  try {
    window.localStorage.setItem(SEEN_KEY, JSON.stringify(next))
  } catch {
    // 存储不可用时只在本页内存里记
  }
  return next
}

/** 该弹的那一张：第一张没弹过的 */
export const unseenOffer = (offers: readonly CouponOffer[], seen: readonly string[]) => offers.find((o) => !seen.includes(o.code)) ?? null
