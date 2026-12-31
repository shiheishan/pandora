import { moneyInput } from '../../../core/format'
import { money } from '../../shop/logic'
import type { Storefront, StorefrontItem } from './schemas'

// 分销中心「分站」标签的纯逻辑：售价输入框（元）与接口（分）互转、按拿货价加价、按套餐分组与筛选、改一个套餐的草稿、统一调价选中哪些档、保存的请求体。

/** 分 → 输入框里的元：整元不带小数；没上架为空串 */
export const yuanText = (cents: number | null) => (cents === null ? '' : cents % 100 === 0 ? String(cents / 100) : moneyInput(cents))

/** 输入框里的元 → 分：空 = 不上架（null）；最多两位小数 */
export function parseYuan(raw: string): { cents: number | null } | { error: string } {
  const s = raw.trim().replace(/^¥/, '')
  if (s === '') return { cents: null }
  if (!/^\d{1,9}(\.\d{1,2})?$/.test(s)) return { error: '最多两位小数' }
  const [int, frac = ''] = s.split('.')
  return { cents: Number(int) * 100 + Number(frac.padEnd(2, '0')) }
}

/** 分站售价上限（分），与服务端同值 */
const PRICE_MAX = 1_000_000

/** 一档的售价框：填好了给分，否则给要显示的原因 */
export function checkPrice(item: Pick<StorefrontItem, 'cost'>, raw: string): { cents: number } | { error: string } {
  const p = parseYuan(raw)
  if ('error' in p) return p
  if (!p.cents) return { error: '填一个价格' }
  if (p.cents < item.cost) return { error: '低于拿货价' }
  if (p.cents > PRICE_MAX) return { error: '最多 ¥10000' }
  return { cents: p.cents }
}

/** 拿货价加 pct%，零头进到整元（进位保证不低于拿货价） */
export const markedUp = (cost: number, pct: number): number => Math.ceil((cost * (100 + pct)) / 10_000) * 100

/** 标了价却低于现在的拿货价（零售价或折扣变过）：客户那边已经不显示这一档 */
export const belowCost = (i: Pick<StorefrontItem, 'cost' | 'amount'>): boolean => i.amount !== null && i.amount < i.cost

/** 要改的部分：prices 是 price_id → 分，null = 下架 */
export interface StorefrontChange {
  enabled?: boolean
  title?: string
  prices?: Record<string, number | null>
}

/**
 * 保存的请求体（全量：没列的档 = 下架）：没提到的照现状。
 * 低于拿货价的档服务端整份拒收，会挡住别的档和开关，而它对客户本来就不显示，所以没提到时不带上（变成没上架）。
 */
export function saveBody(front: Storefront, change: StorefrontChange): { enabled: boolean; title: string; prices: { price_id: string; amount: number }[] } {
  const prices = front.items.flatMap((i) => {
    const next = change.prices?.[i.price_id]
    const amount = next !== undefined ? next : belowCost(i) ? null : i.amount
    return amount === null ? [] : [{ price_id: i.price_id, amount }]
  })
  return { enabled: change.enabled ?? front.enabled, title: (change.title ?? front.title).trim(), prices }
}

export interface PlanGroup {
  plan_id: string
  plan_name: string
  items: StorefrontItem[]
}

/** 按套餐分组，保持接口给的顺序 */
export function byPlan(items: readonly StorefrontItem[]): PlanGroup[] {
  const groups: PlanGroup[] = []
  for (const i of items) {
    const g = groups.find((x) => x.plan_id === i.plan_id)
    if (g) g.items.push(i)
    else groups.push({ plan_id: i.plan_id, plan_name: i.plan_name, items: [i] })
  }
  return groups
}

/** 售价列表的筛选：上架了任何一档就算已上架；low 是有档低于拿货价、已经停卖的 */
export const PLAN_FILTERS = ['', 'on', 'off', 'low'] as const
export type PlanFilter = (typeof PLAN_FILTERS)[number]

export function planMatches(g: PlanGroup, filter: PlanFilter): boolean {
  if (filter === '') return true
  if (filter === 'low') return g.items.some(belowCost)
  return g.items.some((i) => i.amount !== null) === (filter === 'on')
}

/** 没上架的档第一次勾上时先填好的加价，也是统一调价的起点 */
export const DEFAULT_PCT = 50

/** 弹层里一档的草稿：勾没勾（= 上架）与输入框里的字 */
export interface PriceDraft {
  on: boolean
  text: string
}
export type PlanDraft = Readonly<Record<string, PriceDraft>>

/** 打开一个套餐时的草稿：照现状；一档都没上架的全勾上、按缺省加价填好，点一下就能上架 */
export function planDraft(items: readonly StorefrontItem[]): PlanDraft {
  const fresh = items.every((i) => i.amount === null)
  return Object.fromEntries(items.map((i) => [i.price_id, { on: fresh || i.amount !== null, text: yuanText(fresh ? markedUp(i.cost, DEFAULT_PCT) : i.amount) }]))
}

/** 草稿里真正改了的档。改了但填得不对的让 bad 为真；没动过的不看（本来就低于拿货价的不挡别的档保存） */
export function draftChanges(items: readonly StorefrontItem[], draft: PlanDraft): { prices: Record<string, number | null>; bad: boolean } {
  const prices: Record<string, number | null> = {}
  let bad = false
  for (const i of items) {
    const row = draft[i.price_id]
    if (!row) continue
    if (!row.on) {
      if (i.amount !== null) prices[i.price_id] = null
      continue
    }
    if (i.amount !== null && row.text === yuanText(i.amount)) continue
    const checked = checkPrice(i, row.text)
    if ('error' in checked) bad = true
    else if (checked.cents !== i.amount) prices[i.price_id] = checked.cents
  }
  return { prices, bad }
}

/**
 * 统一调价改哪些：on 是已上架的档；off 是一档都没上架的套餐，整个上架。
 * 只上架了一部分的套餐，没上架的档是故意不卖的，两种都不碰它们（到那个套餐里单独改）。
 */
export type BatchScope = 'on' | 'off'

export function batchPlans(items: readonly StorefrontItem[], scope: BatchScope): PlanGroup[] {
  const plans = byPlan(items).filter((g) => planMatches(g, scope))
  return scope === 'off' ? plans : plans.map((g) => ({ ...g, items: g.items.filter((i) => i.amount !== null) }))
}

/** 一组价的范围：「¥35 – ¥349」，只有一个价就写一个 */
export function rangeText(amounts: readonly number[]): string {
  const low = Math.min(...amounts)
  const high = Math.max(...amounts)
  return low === high ? money(low) : `${money(low)} – ${money(high)}`
}
