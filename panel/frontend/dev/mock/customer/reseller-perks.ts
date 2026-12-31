import { mockNow } from '../clock.ts'
import type { ResellerState } from './reseller.ts'

// 分销权益在假后端里的演示数据与读出口径：折扣额度、每月阶梯、分销等级（同 Go reseller 的 Me）。
// 三样都由 POST /v1/__mock/reseller 的 quota_remaining、tier、level 配，各自演示什么见 reseller.ts 文件头。

const DAY_MS = 86_400_000

// 演示折扣额度：5 折、共 ¥1,000 原价
const DEMO_QUOTA = { id: '0193a000-0000-7000-8000-0000000a0001', discount_bp: 5000, amount: 100_000 }

/** GET /v1/me/reseller 里的三项权益：只给比平时折扣更优惠的，一样都没有就是空（同 Go） */
export function perksView(r: ResellerState, isReseller: boolean, resetsAt: string) {
  const level = r.level
  return {
    discount_quotas: isReseller ? r.quotas.filter((q) => q.remaining > 0 && q.discount_bp > r.discountBP) : [],
    monthly_tier:
      isReseller && r.tier && r.tier.discount_bp > r.discountBP
        ? { ...r.tier, remaining: Math.max(0, r.tier.threshold - r.tier.month_amount), resets_at: resetsAt }
        : null,
    level:
      isReseller && level && level.tiers.some((t) => t.discount_bp > level.base)
        ? {
            tiers: level.tiers.filter((t) => t.discount_bp > level.base),
            base_discount_bp: level.base,
            month_spent: level.month_spent,
            resets_at: resetsAt,
          }
        : null,
  }
}

/** __mock/reseller 的 level、quota_remaining、tier：配好回 null，参数不对回要报的字段错误（什么都不改） */
export function setDemoPerks(r: ResellerState, body: Record<string, unknown>): Record<string, string> | null {
  if (body.level !== undefined) {
    if (typeof body.level !== 'boolean') return { level: '必须是布尔值' }
    if (r.level) r.discountBP = r.level.prevBP
    r.level = null
    if (body.level) {
      // 平时 6.5 折，上月花了 ¥6,707 → 落在「花满 ¥5,000」那一档，这个月整月 6.2 折
      r.level = { tiers: [{ spend: 500_000, discount_bp: 3800 }, { spend: 1_000_000, discount_bp: 4000 }], base: 3500, month_spent: 320_000, prevBP: r.discountBP }
      r.discountBP = 3800
    }
  }
  if (body.quota_remaining !== undefined) {
    const left = body.quota_remaining
    if (typeof left !== 'number' || !Number.isInteger(left) || left < 0 || left > DEMO_QUOTA.amount) {
      return { quota_remaining: `必须是 0 到 ${DEMO_QUOTA.amount} 的整数（分）` }
    }
    r.quotas = left === 0 ? [] : [{ ...DEMO_QUOTA, remaining: left, expires_at: new Date(mockNow() + 9 * DAY_MS).toISOString() }]
  }
  if (body.tier !== undefined) {
    if (typeof body.tier !== 'boolean') return { tier: '必须是布尔值' }
    r.tier = body.tier ? { threshold: 3000, discount_bp: 5000, month_amount: 1500 } : null
  }
  return null
}
