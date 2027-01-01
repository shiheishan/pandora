import { describe, expect, it } from 'vitest'
import { levelAhead, levelMonths } from './logic'
import { discountExample, markPerksSeen, perkNews } from './perk-news'

// 等级表：花满 ¥5,000 → 6.2 折、花满 ¥10,000 → 6 折；平时 6.5 折，本月已花 ¥3,200（resets_at 是北京时间 2 月 1 日零点）
const level = {
  tiers: [
    { spend: 500_000, discount_bp: 3800 },
    { spend: 1_000_000, discount_bp: 4000 },
  ],
  base_discount_bp: 3500,
  month_spent: 320_000,
  resets_at: '2027-01-31T16:00:00Z',
}
const me = (over: Partial<Parameters<typeof perkNews>[0] & object> = {}) => ({
  enabled: true,
  status: 'active' as const,
  discount_bp: 3800,
  level,
  ...over,
})

describe('分销权益弹窗', () => {
  it('配了等级表：每个月说一次这个月几折，月中折扣变了再说一次', () => {
    const first = perkNews(me(), [])
    expect(first).toEqual({ level, ids: ['level:2027-01-31T16:00:00Z:3800'] })
    const seen = markPerksSeen([], first!.ids)
    expect(perkNews(me(), seen)).toBeNull()
    // 本月花的在涨不算新的
    expect(perkNews(me({ level: { ...level, month_spent: 900_000 } }), seen)).toBeNull()
    // 下个月（哪怕还是 6.2 折）、月中掉回 6.5 折，各说一次
    expect(perkNews(me({ level: { ...level, resets_at: '2027-02-28T16:00:00Z' } }), seen)).not.toBeNull()
    expect(perkNews(me({ discount_bp: 3500 }), seen)).toMatchObject({ ids: ['level:2027-01-31T16:00:00Z:3500'] })
  })

  it('没配等级表、资格暂停、还不是分销商、站点停了分销、总览没回来时不弹', () => {
    expect(perkNews(me({ level: null }), [])).toBeNull()
    expect(perkNews(me({ status: 'suspended' }), [])).toBeNull()
    expect(perkNews(me({ status: '' }), [])).toBeNull()
    expect(perkNews(me({ enabled: false }), [])).toBeNull()
    expect(perkNews(undefined, [])).toBeNull()
  })

  it('等级的几句话：几折换成零售价 ¥100 付多少，下个月够几折、再花多少（都是实际花的钱）', () => {
    expect(discountExample(3800)).toBe('零售价 ¥100.00 的订阅付 ¥62.00')
    expect(levelAhead(level, 'Asia/Shanghai')).toBe('再花 ¥1,800.00，2 月整月 6.2 折')
    expect(levelAhead({ ...level, month_spent: 499_999 }, 'Asia/Shanghai')).toBe('再花 ¥0.01，2 月整月 6.2 折')
    expect(levelAhead({ ...level, month_spent: 500_000 }, 'Asia/Shanghai')).toBe('2 月已够 6.2 折，再花 ¥5,000.00 到 6 折')
    expect(levelAhead({ ...level, month_spent: 1_200_000 }, 'Asia/Shanghai')).toBe('2 月已够 6 折')
    // 跨年：resets_at 是北京时间 1 月 1 日零点，这个月是 12 月
    expect(levelMonths('2026-12-31T16:00:00Z', 'Asia/Shanghai')).toEqual({ now: 12, next: 1 })
  })

  it('关掉时把这次看到的记成弹过，原来记的留着', () => {
    const seen = markPerksSeen(['x'], ['level:2027-01-31T16:00:00Z:3800'])
    expect(seen).toEqual(['x', 'level:2027-01-31T16:00:00Z:3800'])
    expect(perkNews(me(), seen)).toBeNull()
  })
})
