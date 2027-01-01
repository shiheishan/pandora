import type { ResellerState } from './reseller.ts'

// 分销等级在假后端里的演示数据与读出口径（同 Go reseller 的 Me）。由 POST /v1/__mock/reseller 的 level 配，演示什么见 reseller.ts 文件头。

/** GET /v1/me/reseller 里的等级：只给比平时折扣更优惠的档，一档都没有就是 null（同 Go） */
export function perksView(r: ResellerState, isReseller: boolean, resetsAt: string) {
  const level = r.level
  return {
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

/** __mock/reseller 的 level：配好回 null，参数不对回要报的字段错误（什么都不改） */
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
  return null
}
