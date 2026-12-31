import { useMemo, useState } from 'react'
import { href, navigate, useHashLocation } from '../../../core/router'
import { Segmented, type SegmentedOption } from '@/components/ui/segmented'
import { SkeletonOf } from '@/components/ui/skeleton-of'
import { Empty } from '../../../ui'
import { pickPrimary } from '../../queries'
import { Icon } from '../../kit'
import { LoadError, Slot } from '../common/Blocks'
import { boostRow } from '../common/card-text'
import { listable, usePlans, type PeriodKey, type PlanKind } from '../common/catalog'
import { offerFits, useCouponOffers } from '../common/coupon-offers'
import { useHoldings, type Holdings } from '../common/holdings'
import { useNodeShop } from '../common/node-shop'
import { SampleOffers } from '../common/OfferCard'
import { moneyShort } from '../common/purchase'
import { periodName } from '../common/PlanCard'
import { useSubscriptionUsage } from '../common/subscriptions'
import { defaultPeriod, onceFrom, periodChoices, withPeriod } from './labels'
import { NodeList } from './NodeList'
import { OfferBar } from './OfferBar'
import { OnceList } from './OnceList'
import { TimeList } from './TimeList'

// ---------------------------------------------------------------------------
// 选购：按时间 / 一次性两类套餐，另加「独立节点」（有可买的节点商品时才有）；?kind= 指定，缺省按时间（只持有一次性时缺省一次性）。
// 内容区顶上一行工具栏：左边页签分段，右边是按时间页签的付款时长分段。三个页签下面是同一种选购卡（common/OfferCard）。
// 页签下不写说明（12-24）：每类和别的不同在哪已经在卡的要点上，独立节点流量怎么算的完整规则在确认页。
// 12-24 营收方案：「一次性」页签上带起价，停在按时间页签时也看得到一次性多少钱。
// ---------------------------------------------------------------------------

/** 页签：两类套餐，加独立节点（不是套餐的一类，单独买一个节点放进自己的一份订阅） */
type ListKind = PlanKind | 'node'

const KIND_OPTIONS: readonly SegmentedOption<ListKind>[] = [
  { value: 'subscription', label: '按时间' },
  { value: 'one_time', label: '一次性' },
  { value: 'node', label: '独立节点' },
]

const isListKind = (v: string | null): v is ListKind => v === 'subscription' || v === 'one_time' || v === 'node'

function defaultKind(held: Holdings['held'], kinds: ReadonlySet<ListKind>): ListKind {
  if (kinds.size === 1) return kinds.values().next().value!
  if (held.length > 0 && held.every((s) => s.plan_kind === 'one_time') && kinds.has('one_time')) return 'one_time'
  return kinds.has('subscription') || !kinds.has('one_time') ? 'subscription' : 'one_time'
}

/** 卡片下的加油包入口（#156）：手上有能买加油包的订阅才有，去确认页给那一份加（多份时取到期最晚的那份） */
function BoostEntry({ held }: { held: Holdings['held'] }) {
  const target = pickPrimary(held.filter((s) => boostRow(s) !== null))
  const row = target ? boostRow(target) : null
  if (!target || !row) return null
  return (
    <a
      data-slot="boost"
      href={href('/checkout', { boost: target.id })}
      className="flex items-center gap-3 rounded-2xl border border-dashed border-border px-5 py-4 text-sm transition-colors hover:border-primary/40 hover:bg-card"
    >
      <span className="grid size-9 flex-none place-items-center rounded-full bg-brand/10 text-brand">
        <Icon name="plus" size={18} />
      </span>
      <span className="min-w-0 flex-1">
        <b className="font-semibold">{row.title}</b>
        <span className="ml-2 text-muted-foreground">只在本期有效</span>
      </span>
      <span className="flex flex-none items-center gap-0.5 font-semibold text-brand">
        {row.price}
        <Icon name="chev" size={16} />
      </span>
    </a>
  )
}

/** 首次加载的骨架：工具栏两块占位，下面三张样例选购卡，由 SkeletonOf 量出灰条 */
function PlansSkeleton() {
  return (
    <SkeletonOf label="套餐加载中">
      <div className="mb-6 flex flex-col gap-3 sm:flex-row sm:justify-between">
        <div className="h-11 rounded-xl bg-foreground/[0.06] sm:w-72" />
        <div className="h-11 rounded-xl bg-foreground/[0.06] sm:w-64" />
      </div>
      <SampleOffers />
    </SkeletonOf>
  )
}

export default function Plans() {
  const { query } = useHashLocation()
  const h = useHoldings()
  const plans = usePlans()
  const shop = useNodeShop()
  // 展示券：读失败、没有（含发布开关关着）都当作没有，不挡套餐
  const offers = useCouponOffers()
  // 日期按切日时区显示（screens-customer.md「日期显示」），取第一份的按日用量（我的套餐已拉过，同键共用缓存）
  const tz = useSubscriptionUsage(h.held[0]?.id).data?.timezone
  // 总是写明 kind：缺省值随持有变（只持有一次性时缺省是一次性），省掉就切不回「按时间」
  const setKind = (kind: ListKind) => navigate('/plans', { query: { ...Object.fromEntries(query), kind }, replace: true })
  // 付款时长只在本页记着；选的那档不在当前选项里（套餐变了）时退回缺省
  const [picked, setPicked] = useState<PeriodKey | null>(null)

  const heldIds = useMemo(() => new Set(h.held.map((s) => s.plan_id)), [h.held])
  const shown = useMemo(() => (plans.data ?? []).filter((p) => listable(p, heldIds)), [plans.data, heldIds])
  const nodes = shop.data ?? []
  // 商品列表读失败不挡套餐：当作没有独立节点
  const catalogKinds = useMemo(() => new Set<ListKind>([...shown.map((p) => p.kind), ...(nodes.length > 0 ? (['node'] as const) : [])]), [shown, nodes.length])
  const periods = useMemo(() => periodChoices(shown), [shown])
  const period = picked !== null && periods.includes(picked) ? picked : defaultPeriod(periods)
  const onceMin = onceFrom(shown)
  const asked = query.get('kind')
  const showTabs = catalogKinds.size > 1
  // 只有一类时忽略地址里的 kind，直接列那一类
  const kind: ListKind = showTabs && isListKind(asked) && catalogKinds.has(asked) ? asked : defaultKind(h.held, catalogKinds)

  // 等展示券回来再画：晚到的横条会把卡片往下推（设计规范第 16 节）
  if (h.subs.isPending || plans.isPending || offers.isPending) return <PlansSkeleton />
  if (h.subs.isError) return <LoadError error={h.subs.error} onRetry={() => void h.subs.refetch()} what="套餐" />
  if (plans.isError) return <LoadError error={plans.error} onRetry={() => void plans.refetch()} what="套餐" />

  const list = shown.filter((p) => p.kind === kind)
  // 按时间页签按所选时长筛：没有这一档的套餐不列
  const timed = withPeriod(list, period)
  const shownPlans = kind === 'subscription' ? timed : list
  // 选用的券记在地址里（?coupon=），卡片上的按钮带着它进确认页；只认还在展示的券，限定了套餐的只带给那些套餐
  const shownOffers = offers.data ?? []
  const pickedOffer = shownOffers.find((o) => o.code === query.get('coupon')) ?? null
  const pickOffer = (code: string | null) => navigate('/plans', { query: { ...Object.fromEntries(query), coupon: code }, replace: true })
  const couponFor = (planId: string) => (pickedOffer && offerFits(pickedOffer, planId) ? pickedOffer.code : null)
  return (
    <div>
      <Slot name="customer.plans.notice" />
      {kind !== 'node' && <OfferBar offers={shownOffers} picked={pickedOffer?.code ?? null} onPick={pickOffer} />}
      <div data-slot="plans-toolbar" className="mb-6 flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
        {showTabs && (
          <Segmented
            label="套餐类型"
            value={kind}
            onChange={setKind}
            options={KIND_OPTIONS.filter((o) => catalogKinds.has(o.value)).map((o) =>
              o.value === 'one_time' && onceMin !== null ? { ...o, label: `${o.label} ${moneyShort(onceMin)} 起` } : o,
            )}
          />
        )}
        {kind === 'subscription' && period !== null && periods.length > 1 && (
          <Segmented label="买多久" className="sm:ml-auto" value={period} onChange={setPicked} options={periods.map((p) => ({ value: p, label: periodName(p) }))} />
        )}
      </div>
      {/* 每个页签一个 key：换页签时卡片整组重挂、依次进场；切付款时长不重挂，只有价格数字换 */}
      {kind === 'node' ? (
        <NodeList key="node" items={nodes} timeZone={tz} />
      ) : shownPlans.length === 0 ? (
        <Empty title="暂时没有可买的套餐" description="新套餐上架后会出现在这里。" />
      ) : kind === 'subscription' ? (
        <div key="subscription">
          <TimeList plans={timed} h={h} period={period} couponFor={couponFor} />
          <BoostEntry held={h.held} />
        </div>
      ) : (
        <OnceList key="one_time" plans={list} h={h} couponFor={couponFor} />
      )}
    </div>
  )
}
