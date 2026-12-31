import { describe, expect, it } from 'vitest'
import { markPerksSeen, perkNews, perkRule, tierOnlyRule, tierProgress, tierRule } from './perk-news'

const quota = (id: string) => ({ id, discount_bp: 5000, amount: 100_000, remaining: 60_000, expires_at: '2027-01-31T16:00:00Z' })
const tier = { threshold: 930_000, discount_bp: 5000, month_amount: 120_000, remaining: 810_000, resets_at: '2027-01-31T16:00:00Z' }
const me = (over: Partial<Parameters<typeof perkNews>[0] & object> = {}) => ({
  enabled: true,
  status: 'active' as const,
  discount_bp: 3500,
  discount_quotas: [quota('a'), quota('b')],
  monthly_tier: null,
  ...over,
})

describe('分销权益弹窗', () => {
  it('有一笔额度没弹过就弹，给出生效中的全部；都弹过、没有权益、总览没回来都不弹', () => {
    expect(perkNews(me(), [])).toEqual({ lead: 'quota', quotas: [quota('a'), quota('b')], tier: null, ids: ['a', 'b'] })
    // 第一笔弹过、后来又发了一笔：还要弹，仍从先用的那笔写起
    expect(perkNews(me(), ['a'])?.quotas.map((q) => q.id)).toEqual(['a', 'b'])
    expect(perkNews(me(), ['b', 'a'])).toBeNull()
    expect(perkNews(me({ discount_quotas: [] }), [])).toBeNull()
    expect(perkNews(undefined, [])).toBeNull()
  })

  it('额度弹过、后来才配的阶梯单独再弹一次，这次只说阶梯；门槛或折扣改了算新的一档，每月进度变了不算', () => {
    // 额度和阶梯都是新的：主要说额度，阶梯跟在后面，两样一起记成弹过
    expect(perkNews(me({ monthly_tier: tier }), [])).toMatchObject({ lead: 'quota', tier, ids: ['a', 'b', 'tier:930000:5000'] })
    const seenQuotas = ['a', 'b']
    expect(perkNews(me({ monthly_tier: tier }), seenQuotas)).toMatchObject({ lead: 'tier', tier })
    expect(perkNews(me({ monthly_tier: tier, discount_quotas: [] }), [])).toMatchObject({ lead: 'tier', quotas: [] })
    const seenAll = markPerksSeen(seenQuotas, perkNews(me({ monthly_tier: tier }), seenQuotas)!.ids)
    expect(perkNews(me({ monthly_tier: tier }), seenAll)).toBeNull()
    expect(perkNews(me({ monthly_tier: { ...tier, month_amount: 0, remaining: 930_000, resets_at: '2027-02-28T16:00:00Z' } }), seenAll)).toBeNull()
    expect(perkNews(me({ monthly_tier: { ...tier, threshold: 800_000 } }), seenAll)).toMatchObject({ lead: 'tier' })
    expect(perkNews(me({ monthly_tier: { ...tier, discount_bp: 5500 } }), seenAll)).toMatchObject({ lead: 'tier' })
  })

  it('资格暂停、还不是分销商、站点停了分销时不弹（用不上）', () => {
    expect(perkNews(me({ status: 'suspended', monthly_tier: tier }), [])).toBeNull()
    expect(perkNews(me({ status: '' }), [])).toBeNull()
    expect(perkNews(me({ enabled: false }), [])).toBeNull()
  })

  it('关掉时把这次看到的几样都记成弹过', () => {
    const seen = markPerksSeen(['x'], ['a', 'b'])
    expect(seen).toEqual(['x', 'a', 'b'])
    expect(perkNews(me(), seen)).toBeNull()
  })

  it('额度的说明写几折、用完按平时几折；平时没有折扣写零售价', () => {
    expect(perkRule(5000, 3500)).toBe('已经生效，不用领取。开订阅、续费、兑换码和分站的单都先按 5 折算，用完或到期后按平时的 6.5 折算。')
    expect(perkRule(2000, 0)).toContain('先按 8 折算，用完或到期后按零售价算。')
  })

  it('阶梯的说明写门槛与折扣，进度分没到与已到', () => {
    expect(tierRule(tier)).toBe('每个月开的原价累计超过 ¥9,300.00 后，超出的部分按 5 折算，每月 1 号重新累计。')
    expect(tierProgress(tier)).toBe('本月已开 ¥1,200.00，再开 ¥8,100.00 到 5 折')
    expect(tierProgress({ ...tier, month_amount: 1_000_000, remaining: 0 })).toBe('本月已到，现在开的按 5 折算')
    expect(tierOnlyRule(3500)).toContain('没超过的部分按平时的 6.5 折算')
    expect(tierOnlyRule(0)).toContain('没超过的部分按零售价算')
  })
})
