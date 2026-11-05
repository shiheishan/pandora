import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { useApi } from '../../../shell/runtime'

// ---------------------------------------------------------------------------
// GET v1/me/node-shop：独立节点商品列表（V-84 二期）。买了加进自己的订阅线路，不能赠送。
// 字段与 Go node/handler 的 shopResponse 一一对应；不回节点名与地址，只有商品名、说明、在售价格档与自己的持有情况。
// ---------------------------------------------------------------------------
const shopPriceSchema = z.object({
  id: z.string(),
  interval: z.string(),
  interval_count: z.number().int(),
  amount: z.number().int(),
})

const shopItemSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  prices: z.array(shopPriceSchema),
  /** 此刻持有；held_until 为空且 held 为真是长期有效（后台赠的），不用买 */
  held: z.boolean(),
  held_until: z.string().nullable(),
  can_buy: z.boolean(),
  can_renew: z.boolean(),
})
export type NodeShopItem = z.output<typeof shopItemSchema>
export const nodeShopSchema = z.object({ items: z.array(shopItemSchema) })

export function useNodeShop() {
  const api = useApi()
  return useQuery({
    queryKey: ['portal', 'node-shop'],
    queryFn: ({ signal }) => api.get('v1/me/node-shop', nodeShopSchema, { signal }),
    select: (d) => d.items,
    meta: { topics: ['orders.changed', 'subscriptions.changed'] },
  })
}

export interface NodeShopView {
  /** 状态一行：「还没买」「用到 2026-12-05」「长期有效」 */
  status: string
  /** 主按钮：买 / 续费 / null（长期有效或暂停销售时不给） */
  action: { label: string } | null
  /** 没按钮时的原因，写在旁边 */
  note: string | null
}

const END_YEAR_SENTINEL = 2090

/** 商品卡的状态与按钮：持有且有到期日 → 续费（关了续费就不给）；没持有 → 买（关了新购就不给） */
export function nodeShopView(item: NodeShopItem, hasLiveSub: boolean): NodeShopView {
  if (item.held) {
    if (item.held_until === null || new Date(item.held_until).getUTCFullYear() >= END_YEAR_SENTINEL) {
      return { status: '长期有效', action: null, note: '这个节点已经长期属于你，不用再买' }
    }
    const day = new Date(item.held_until)
    const text = `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`
    return item.can_renew
      ? { status: `用到 ${text}`, action: { label: '续费' }, note: hasLiveSub ? null : '需要先有一份生效的套餐，节点才会出现在你的套餐里' }
      : { status: `用到 ${text}`, action: null, note: '暂时不能续费' }
  }
  if (!item.can_buy) return { status: '暂不销售', action: null, note: null }
  return { status: '还没买', action: { label: '购买' }, note: hasLiveSub ? null : '需要先有一份生效的套餐' }
}
