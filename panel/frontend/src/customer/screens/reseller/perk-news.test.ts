import { describe, expect, it } from 'vitest'
import { markPerksSeen, perkNews, perkRule } from './perk-news'

const quota = (id: string) => ({ id, discount_bp: 5000, amount: 100_000, remaining: 60_000, expires_at: '2027-01-31T16:00:00Z' })
const me = (over: Partial<Parameters<typeof perkNews>[0] & object> = {}) => ({ enabled: true, status: 'active' as const, discount_bp: 3500, discount_quotas: [quota('a'), quota('b')], ...over })

describe('分销权益弹窗', () => {
  it('有一笔没弹过就弹，给出生效中的全部；都弹过、没有额度、总览没回来都不弹', () => {
    expect(perkNews(me(), [])).toEqual([quota('a'), quota('b')])
    // 第一笔弹过、后来又发了一笔：还要弹，仍从先用的那笔写起
    expect(perkNews(me(), ['a'])?.map((q) => q.id)).toEqual(['a', 'b'])
    expect(perkNews(me(), ['b', 'a'])).toBeNull()
    expect(perkNews(me({ discount_quotas: [] }), [])).toBeNull()
    expect(perkNews(undefined, [])).toBeNull()
  })

  it('资格暂停、还不是分销商、站点停了分销时不弹（用不上）', () => {
    expect(perkNews(me({ status: 'suspended' }), [])).toBeNull()
    expect(perkNews(me({ status: '' }), [])).toBeNull()
    expect(perkNews(me({ enabled: false }), [])).toBeNull()
  })

  it('关掉时把这次列出的几笔都记成弹过', () => {
    const seen = markPerksSeen(['x'], [quota('a'), quota('b')])
    expect(seen).toEqual(['x', 'a', 'b'])
    expect(perkNews(me(), seen)).toBeNull()
  })

  it('说明写额度几折、用完回到平时几折；平时没有折扣写按零售价', () => {
    expect(perkRule(5000, 3500)).toBe('已经生效，不用领取。开订阅、续费、兑换码和分站的单都先按 5 折算，用完或到期后回到平时的 6.5 折。')
    expect(perkRule(2000, 0)).toContain('先按 8 折算，用完或到期后按零售价算。')
  })
})
