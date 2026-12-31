// 分销中心「分站」的售价：一个套餐一行，十个一页；套餐多时能搜、能按上没上架筛。
// 点一行改这个套餐的全部时长（StorefrontPlanSheet），「统一调价」按拿货价加价一次改多个套餐（StorefrontBatchSheet）。
// 每次保存当场生效，提示条里能撤销，页面上没有要另存的草稿。

import { useRef, useState } from 'react'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { isApiError } from '../../../core/api-error'
import { navigate, useHashLocation } from '../../../core/router'
import { Empty, FilterTabs, IconClose, Pager, Tag, useToast } from '../../../ui'
import { Btn, Icon } from '../../kit'
import { periodLabel } from '../../shop/logic'
import { useSaveStorefront } from './queries'
import type { StorefrontItem } from './schemas'
import { BatchSheet, type Batch } from './StorefrontBatchSheet'
import { PlanSheet, type Editing } from './StorefrontPlanSheet'
import { belowCost, byPlan, DEFAULT_PCT, PLAN_FILTERS, planDraft, planMatches, rangeText, type PlanFilter, type PlanGroup } from './storefront-logic'

const PAGE = 10
const FILTER_TEXT: Record<PlanFilter, string> = { '': '全部', on: '已上架', off: '没上架', low: '低于拿货价' }

/** 撤销时写回去的价：低于拿货价的写不回去（服务端拒收，客户本来也看不到），按没上架 */
const restorable = (i: StorefrontItem) => (belowCost(i) ? null : i.amount)

export function StorefrontPrices({ items, active }: { items: readonly StorefrontItem[]; active: boolean }) {
  const toast = useToast()
  const save = useSaveStorefront()
  const { query } = useHashLocation()
  const top = useRef<HTMLDivElement>(null)
  const [q, setQ] = useState('')
  const [editing, setEditing] = useState<Editing | null>(null)
  const [batch, setBatch] = useState<Batch | null>(null)

  const plans = byPlan(items)
  // 一页放得下就不画搜索与筛选
  const tools = plans.length > PAGE
  const filter = (tools && PLAN_FILTERS.find((f) => f === query.get('price'))) || ''
  const word = q.trim().toLowerCase()
  const found = plans.filter((g) => planMatches(g, filter) && g.plan_name.toLowerCase().includes(word))
  const pages = Math.max(1, Math.ceil(found.length / PAGE))
  const page = Math.min(Math.max(1, Math.trunc(Number(query.get('price_page'))) || 1), pages)
  const shown = found.slice((page - 1) * PAGE, page * PAGE)
  const listed = items.filter((i) => i.amount !== null).length

  const go = (next: { price?: PlanFilter; price_page?: number }) =>
    navigate('/reseller', { query: { ...Object.fromEntries(query), price: next.price ?? filter, price_page: next.price_page && next.price_page > 1 ? String(next.price_page) : '' }, replace: true })
  const search = (next: string) => {
    setQ(next)
    if (page > 1) go({})
  }

  /** 保存这几档；成功给带「撤销」的提示，失败把原因交给弹层显示 */
  async function apply(prices: Record<string, number | null>, done: string, onError: (message: string) => void) {
    const before = Object.fromEntries(items.filter((i) => i.price_id in prices).map((i) => [i.price_id, restorable(i)]))
    try {
      await save.mutateAsync({ prices })
    } catch (e) {
      return onError(errorText(e, items))
    }
    setEditing(null)
    setBatch(null)
    toast(done, 'ok', {
      action: {
        label: '撤销',
        onClick: () =>
          void save.mutateAsync({ prices: before }).then(
            () => toast('已撤销'),
            (e: unknown) => toast(errorText(e, items), 'danger'),
          ),
      },
    })
  }

  return (
    <section aria-label="分站售价">
      <div ref={top} className="flex scroll-mt-3 items-center justify-between gap-3 px-1">
        <div>
          <h2 className="text-heading font-semibold">售价</h2>
          <p className="text-label text-muted-foreground tabular-nums">
            {plans.length} 个套餐，已上架 {listed} / {items.length} 档
          </p>
        </div>
        {items.length > 0 && (
          <Btn size="sm" tone="soft" disabled={!active} onClick={() => setBatch({ pct: String(DEFAULT_PCT), scope: listed === 0 || filter === 'off' ? 'off' : 'on', skipped: new Set() })}>
            统一调价
          </Btn>
        )}
      </div>

      {tools && (
        <div className="mt-3 flex flex-col gap-2 sm:flex-row-reverse sm:items-center sm:justify-between">
          <div className="relative sm:w-64" role="search">
            <span aria-hidden="true" className="absolute top-0 left-0 grid size-10 place-items-center text-muted-foreground">
              <Icon name="search" size={18} />
            </span>
            <Input enterKeyHint="search" autoComplete="off" aria-label="按套餐名搜索" placeholder="套餐名" className={cn('h-10 rounded-xl bg-card pl-10 text-body sm:text-label', q !== '' && 'pr-10')} value={q} onChange={(e) => search(e.target.value)} />
            {q !== '' && (
              <button type="button" aria-label="清除搜索" className="absolute top-0 right-0 grid size-10 cursor-pointer place-items-center text-muted-foreground hover:text-foreground" onClick={() => search('')}>
                <IconClose size={14} />
              </button>
            )}
          </div>
          {/* 搜索时各项的数和列表对不上，藏起来但留着位置 */}
          <div className={cn('min-w-0 overflow-x-auto no-scrollbar', word && '[&_[role=radio]>span+span]:invisible')}>
            <FilterTabs
              label="按上架筛选"
              value={filter}
              onChange={(price) => go({ price })}
              items={PLAN_FILTERS.map((f) => ({ value: f, label: FILTER_TEXT[f], count: plans.filter((g) => planMatches(g, f)).length })).filter((t) => t.value !== 'low' || t.count > 0 || filter === 'low')}
            />
          </div>
        </div>
      )}

      {shown.length > 0 ? (
        <ul key={`${filter}/${page}`} className="mt-3 animate-enter divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card">
          {shown.map((g) => (
            <PlanRow key={g.plan_id} plan={g} disabled={!active} onClick={() => setEditing({ plan: g, draft: planDraft(g.items) })} />
          ))}
        </ul>
      ) : (
        <Empty
          className="mt-3 py-8"
          title={plans.length === 0 ? '主站暂时没有在卖的套餐' : word ? `没有名字带「${q.trim()}」的套餐` : `没有${FILTER_TEXT[filter]}的套餐`}
          action={
            plans.length > 0 ? (
              <Btn
                tone="soft"
                size="sm"
                onClick={() => {
                  setQ('')
                  go({ price: '' })
                }}
              >
                看全部套餐
              </Btn>
            ) : undefined
          }
        />
      )}
      <Pager
        total={found.length}
        limit={PAGE}
        offset={(page - 1) * PAGE}
        onChange={(offset) => {
          go({ price_page: offset / PAGE + 1 })
          top.current?.scrollIntoView({ block: 'nearest' })
        }}
      />

      <PlanSheet
        editing={editing}
        busy={save.isPending}
        onChange={setEditing}
        onClose={() => setEditing(null)}
        onSave={(plan, prices) => void apply(prices, savedText(plan, prices), (error) => setEditing((cur) => cur && { ...cur, error }))}
      />
      <BatchSheet
        batch={batch}
        items={items}
        busy={save.isPending}
        onChange={setBatch}
        onClose={() => setBatch(null)}
        onSave={(prices) => void apply(prices, `已${batch?.scope === 'off' ? '上架' : '改'} ${Object.keys(prices).length} 档`, (error) => setBatch((cur) => cur && { ...cur, error }))}
      />
    </section>
  )
}

/** 提示条：只有上架或只有下架时说清楚，混着改的写改了几档 */
function savedText(plan: PlanGroup, prices: Record<string, number | null>): string {
  const changed = plan.items.filter((i) => i.price_id in prices)
  const what = changed.every((i) => prices[i.price_id] === null) ? '下架' : changed.every((i) => i.amount === null) ? '上架' : '改'
  return `「${plan.plan_name}」已${what} ${changed.length} 档`
}

/** 服务端把原因标在 prices.<price_id> 上：写出是哪一档 */
function errorText(e: unknown, items: readonly StorefrontItem[]): string {
  const [key, text] = isApiError(e) ? (Object.entries(e.fields)[0] ?? []) : []
  const item = items.find((i) => key === `prices.${i.price_id}`)
  if (text) return item ? `${item.plan_name} ${periodLabel(item)}：${text}` : text
  return (e instanceof Error && e.message) || '保存失败，请稍后重试'
}

/** 一个套餐：名字、上架几档、价格范围。手机上后两样在名字下面 */
export function PlanRow({ plan, disabled, onClick }: { plan: PlanGroup; disabled: boolean; onClick: () => void }) {
  const on = plan.items.filter((i) => i.amount !== null)
  // 停卖的档客户看不到，价格范围不算它
  const selling = on.filter((i) => !belowCost(i))
  const low = on.length - selling.length
  const total = plan.items.length
  return (
    <li>
      <button type="button" disabled={disabled} onClick={onClick} className="flex min-h-14 w-full cursor-pointer items-center gap-3 px-4 py-2 text-left outline-none transition-colors hover:bg-sunken focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset disabled:pointer-events-none disabled:opacity-60 sm:px-6">
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-4 gap-y-0.5 text-label text-muted-foreground tabular-nums">
          <span className="w-full min-w-0 text-body font-semibold wrap-anywhere text-foreground sm:w-auto sm:flex-1">{plan.plan_name}</span>
          <span className="flex items-center gap-2 sm:w-44">
            {on.length === 0 ? '没上架' : on.length === total ? `已上架 ${total} 档` : `已上架 ${on.length} / ${total} 档`}
            {low > 0 && <Tag tone="danger">{low} 档停卖</Tag>}
          </span>
          <span className={cn('sm:w-36 sm:text-right', selling.length > 0 && 'text-foreground')}>{selling.length > 0 ? rangeText(selling.map((i) => i.amount!)) : `拿货 ${rangeText(plan.items.map((i) => i.cost))}`}</span>
        </span>
        <Icon name="chev" size={18} className="flex-none text-muted-foreground" />
      </button>
    </li>
  )
}
