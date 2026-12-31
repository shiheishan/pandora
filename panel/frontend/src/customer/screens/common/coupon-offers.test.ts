import { describe, expect, it } from 'vitest'
import { markOfferSeen, offerFits, offerLeft, offerRule, offerValue, unseenOffer, withCoupon, type CouponOffer } from './coupon-offers'

const offer = (o: Partial<CouponOffer> = {}): CouponOffer => ({
  code: 'NY2027',
  name: '元旦券',
  discount_type: 'percent',
  discount_value: 2000,
  max_discount: null,
  min_order_amount: 2500,
  applicable_plan_ids: [],
  valid_until: null,
  ...o,
})

describe('展示券', () => {
  it('券面：打折写「几折」，定额写「立减」', () => {
    expect(offerValue(offer())).toBe('8 折')
    expect(offerValue(offer({ discount_value: 1500 }))).toBe('8.5 折')
    expect(offerValue(offer({ discount_value: 1250 }))).toBe('8.75 折')
    expect(offerValue(offer({ discount_value: 10000 }))).toBe('免单')
    expect(offerValue(offer({ discount_type: 'fixed', discount_value: 500 }))).toBe('立减 ¥5')
    expect(offerValue(offer({ discount_type: 'fixed', discount_value: 1250 }))).toBe('立减 ¥12.50')
  })

  it('条件：门槛、封顶、限套餐', () => {
    expect(offerRule(offer())).toBe('满 ¥25 可用')
    expect(offerRule(offer({ min_order_amount: 0 }))).toBe('无门槛')
    expect(offerRule(offer({ max_discount: 3000, applicable_plan_ids: ['p1'] }))).toBe('满 ¥25 可用 · 最多减 ¥30 · 部分套餐可用')
  })

  it('倒计时：一天以上到小时，一天以内到分钟，最后一分钟不写 0', () => {
    const now = new Date('2027-01-01T00:00:00Z')
    expect(offerLeft(null, now)).toBeNull()
    expect(offerLeft('2027-01-04T05:10:00Z', now)).toBe('还剩 3 天 5 小时')
    expect(offerLeft('2027-01-03T00:20:00Z', now)).toBe('还剩 2 天')
    expect(offerLeft('2027-01-01T05:12:00Z', now)).toBe('还剩 5 小时 12 分')
    expect(offerLeft('2027-01-01T05:00:30Z', now)).toBe('还剩 5 小时')
    expect(offerLeft('2027-01-01T00:12:59Z', now)).toBe('还剩 12 分钟')
    expect(offerLeft('2027-01-01T00:00:20Z', now)).toBe('还剩 1 分钟')
    expect(offerLeft('2027-01-01T00:00:00Z', now)).toBe('已结束')
    expect(offerLeft('2026-12-31T23:00:00Z', now)).toBe('已结束')
  })

  it('带券进确认页：接在已有参数后面，没有券原样', () => {
    expect(withCoupon('#/checkout?new=p1&price=x', 'NY2027')).toBe('#/checkout?new=p1&price=x&coupon=NY2027')
    expect(withCoupon('#/checkout', 'A_B-1')).toBe('#/checkout?coupon=A_B-1')
    expect(withCoupon('#/checkout?new=p1', null)).toBe('#/checkout?new=p1')
    // 限定了套餐的券只带给那些套餐
    expect(offerFits(offer(), 'p1')).toBe(true)
    expect(offerFits(offer({ applicable_plan_ids: ['p2'] }), 'p1')).toBe(false)
    expect(offerFits(offer({ applicable_plan_ids: ['p2', 'p1'] }), 'p1')).toBe(true)
  })

  it('每张券只弹一次：弹第一张没弹过的，记下后轮到下一张', () => {
    const a = offer({ code: 'A' })
    const b = offer({ code: 'B' })
    expect(unseenOffer([], [])).toBeNull()
    expect(unseenOffer([a, b], [])).toBe(a)
    const seen = markOfferSeen([], 'A')
    expect(seen).toEqual(['A'])
    expect(unseenOffer([a, b], seen)).toBe(b)
    expect(unseenOffer([a, b], markOfferSeen(seen, 'B'))).toBeNull()
    // 再记一次不重复；只留最近 20 个
    expect(markOfferSeen(['A', 'B'], 'A')).toEqual(['B', 'A'])
    const many = Array.from({ length: 25 }, (_, i) => `C${i}`).reduce<string[]>((acc, c) => markOfferSeen(acc, c), [])
    expect(many).toHaveLength(20)
    expect(many[0]).toBe('C5')
  })
})
