import { describe, expect, it } from 'vitest'
import { nodeShopView, type NodeShopItem } from './nodeShop'
import { orderTitle } from './orders'

function item(over: Partial<NodeShopItem> = {}): NodeShopItem {
  return {
    id: 'p1',
    name: '日本专线',
    description: '',
    prices: [{ id: 'a', interval: 'month', interval_count: 1, amount: 1000 }],
    held: false,
    held_until: null,
    can_buy: true,
    can_renew: true,
    ...over,
  }
}

describe('nodeShopView', () => {
  it('没买过：给购买按钮，没有订阅时写原因', () => {
    expect(nodeShopView(item(), true)).toEqual({ status: '还没买', action: { label: '购买' }, note: null })
    expect(nodeShopView(item(), false).note).toContain('套餐')
  })
  it('关了新购：不给按钮', () => {
    expect(nodeShopView(item({ can_buy: false }), true)).toEqual({ status: '暂不销售', action: null, note: null })
  })
  it('持有且有到期日：给续费按钮，写到期日', () => {
    const v = nodeShopView(item({ held: true, held_until: '2026-12-05T12:00:00Z' }), true)
    expect(v.action).toEqual({ label: '续费' })
    expect(v.status).toMatch(/^用到 2026-12-0[56]$/)
  })
  it('持有但关了续费：不给按钮', () => {
    const v = nodeShopView(item({ held: true, held_until: '2026-12-05T12:00:00Z', can_renew: false }), true)
    expect(v.action).toBeNull()
    expect(v.note).toBe('暂时不能续费')
  })
  it('长期有效（后台赠的）：不用买', () => {
    const v = nodeShopView(item({ held: true, held_until: null }), true)
    expect(v).toMatchObject({ status: '长期有效', action: null })
  })
})

describe('订单标题', () => {
  it('节点购买写商品名与周期', () => {
    const t = orderTitle({ kind: 'node', plan_name: undefined, item_name: '日本专线', interval: 'month', interval_count: 1 })
    expect(t.startsWith('节点购买 · 日本专线')).toBe(true)
  })
})
