// 分销中心「分站」标签：店铺头（开关、分站名、地址）、售价（StorefrontPrices）、最近的分站订单

import { useState } from 'react'
import { SkeletonOf } from '@/components/ui/skeleton-of'
import { cn } from '@/lib/utils'
import { copyText } from '../../../core/clipboard'
import { isApiError } from '../../../core/api-error'
import { formatDate, formatMoney } from '../../../core/format'
import { Empty, Input, Switch, Tag, useToast } from '../../../ui'
import { Btn, Icon, Sheet } from '../../kit'
import { useSiteTimeZone, type ResellerMe } from '../../queries'
import { LoadError } from '../common/Blocks'
import { useSaveStorefront, useStorefront, useStorefrontOrders } from './queries'
import type { Storefront, StorefrontOrder } from './schemas'
import { PlanRow, StorefrontPrices } from './StorefrontPrices'
import { belowCost } from './storefront-logic'

const CARD = 'rounded-2xl border border-border bg-card'
const TITLE_MAX = 40
/** 最近订单先列几单，其余点开再看 */
const ORDERS_SHOWN = 5

const ORDER_STATUS: Record<StorefrontOrder['status'], { text: string; tone: 'ok' | 'info' | 'warn' | 'neutral' }> = {
  pending: { text: '待付款', tone: 'warn' },
  paid: { text: '开通中', tone: 'info' },
  fulfilled: { text: '已开通', tone: 'ok' },
  cancelled: { text: '已取消', tone: 'neutral' },
  expired: { text: '已过期', tone: 'neutral' },
}

export function StorefrontTab({ me }: { me: ResellerMe }) {
  const front = useStorefront()
  if (front.isError) return <LoadError error={front.error} what="分站" onRetry={() => void front.refetch()} />
  if (front.isPending) return <StorefrontSkeleton />
  const active = me.status === 'active'
  return (
    <div data-slot="reseller-storefront" className="mt-4 flex flex-col gap-8">
      {!active && <p className="rounded-xl bg-warn-soft px-4 py-3 text-label text-foreground">分销资格暂停期间，分站对客户关闭，也不能修改。</p>}
      <ShopHead me={me} front={front.data} active={active} />
      <StorefrontPrices items={front.data.items} active={active} />
      <RecentOrders />
    </div>
  )
}

/** 店铺头：名字、开没开、地址，右边是开关。开关当场生效（提示条能撤销），名字在弹层里改 */
function ShopHead({ me, front, active }: { me: ResellerMe; front: Storefront; active: boolean }) {
  const toast = useToast()
  const save = useSaveStorefront()
  const [naming, setNaming] = useState(false)
  // 保存还没回来时先照点的画，不等一下才动
  const enabled = save.isPending ? (save.variables.enabled ?? front.enabled) : front.enabled
  const listed = front.items.some((i) => i.amount !== null && !belowCost(i))

  const turn = (next: boolean, undo = true) =>
    save.mutate(
      { enabled: next },
      {
        onSuccess: () => toast(next ? '分站已开启' : '分站已关闭', 'ok', undo ? { action: { label: '撤销', onClick: () => turn(!next, false) } } : undefined),
        onError: (e) => toast(e.message || '保存失败，请稍后重试', 'danger'),
      },
    )

  return (
    <section className={cn(CARD, 'p-4 sm:p-6')} aria-label="分站设置">
      <div className="flex items-center gap-3 sm:gap-4">
        <span aria-hidden="true" className={cn('grid size-12 flex-none place-items-center rounded-xl transition-colors', enabled && active ? 'bg-brand-soft text-brand' : 'bg-sunken-2 text-muted-foreground')}>
          <Icon name="store" size={24} />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2">
            <h2 className="text-heading font-semibold wrap-anywhere">{front.title || me.brand_name || '订阅商店'}</h2>
            {/* 资格暂停时开关还开着，但客户打不开，不写「已开启」 */}
            <Tag tone={!enabled ? 'neutral' : active ? 'ok' : 'warn'}>{!enabled ? '未开启' : active ? '已开启' : '已暂停'}</Tag>
          </div>
          <p className={cn('mt-0.5 text-label', enabled && !listed ? 'text-warn' : 'text-muted-foreground')}>{enabled && !listed ? '还没有上架套餐，客户打开是空的' : !enabled && front.url ? '客户打不开，售价都留着' : '客户自己买、续费、兑换'}</p>
        </div>
        <Switch aria-label="开启分站" checked={enabled} disabled={!active || save.isPending} onChange={(e) => turn(e.target.checked)} />
      </div>
      <div className="mt-4 flex flex-col gap-3 border-t border-border pt-4 sm:flex-row sm:items-center">
        <p className={cn('min-w-0 flex-1 text-label break-all', front.url ? 'font-mono text-foreground' : 'text-muted-foreground')}>{front.url.replace(/^https:\/\//, '') || '开启后分配分站地址'}</p>
        <div className="flex gap-2">
          <Btn size="sm" tone="soft" disabled={!active} onClick={() => setNaming(true)}>
            改分站名
          </Btn>
          {front.url && (
            <Btn size="sm" tone="soft" onClick={() => void copyText(front.url).then((ok) => toast(ok ? '已复制分站地址' : '请手动选中复制', ok ? undefined : 'danger'))}>
              复制地址
            </Btn>
          )}
          {/* 关着时客户那边是 404，不给打开 */}
          {front.url && front.enabled && active && (
            <Btn size="sm" tone="soft" href={front.url} target="_blank" rel="noopener noreferrer">
              打开
            </Btn>
          )}
        </div>
      </div>
      <NameSheet open={naming} current={front.title} fallback={me.brand_name} onClose={() => setNaming(false)} />
    </section>
  )
}

const NAME_FORM = 'storefront-name-form'

function NameSheet({ open, current, fallback, onClose }: { open: boolean; current: string; fallback: string; onClose: () => void }) {
  const toast = useToast()
  const save = useSaveStorefront()
  const [draft, setDraft] = useState<string | null>(null)
  const [error, setError] = useState('')
  const title = draft ?? current
  const close = () => {
    setDraft(null)
    setError('')
    onClose()
  }

  function submit() {
    if ([...title.trim()].length > TITLE_MAX) return setError(`分站名最多 ${TITLE_MAX} 个字`)
    setError('')
    save.mutate(
      { title },
      {
        onSuccess: () => {
          close()
          toast('分站名已保存')
        },
        onError: (e) => setError((isApiError(e) && Object.values(e.fields)[0]) || e.message || '保存失败，请稍后重试'),
      },
    )
  }

  return (
    <Sheet
      open={open}
      onClose={close}
      title="分站名"
      dismissible={!save.isPending}
      actions={
        <Btn type="submit" form={NAME_FORM} busy={save.isPending} disabled={title.trim() === current}>
          保存
        </Btn>
      }
    >
      <form
        id={NAME_FORM}
        onSubmit={(e) => {
          e.preventDefault()
          if (!save.isPending && title.trim() !== current) submit()
        }}
      >
        <Input aria-label="分站名" placeholder={fallback || '订阅商店'} hint={fallback ? '留空用品牌名' : undefined} value={title} maxLength={TITLE_MAX} onChange={(e) => setDraft(e.target.value)} error={error} data-autofocus />
      </form>
    </Sheet>
  )
}

function RecentOrders() {
  const orders = useStorefrontOrders()
  const tz = useSiteTimeZone()
  const [all, setAll] = useState(false)
  const list = orders.data?.items ?? []
  return (
    <section aria-label="最近的分站订单">
      <h2 className="px-1 text-heading font-semibold">最近的分站订单</h2>
      <p className="px-1 text-label text-muted-foreground">利润记进佣金，冻结期过后在邀请返利里提现或转入余额</p>
      <div className={cn(CARD, 'mt-3 overflow-hidden')}>
      {orders.isError ? (
        <div className="p-4">
          <LoadError error={orders.error} what="分站订单" onRetry={() => void orders.refetch()} />
        </div>
      ) : !orders.data ? (
        <p className="px-4 py-6 text-label text-muted-foreground sm:px-6">加载中…</p>
      ) : list.length === 0 ? (
        <Empty className="py-8" icon={<Icon name="store" />} title="还没有分站订单" description="把分站地址发给客户，他们付款后这里就有记录。" />
      ) : (
        <ul className="divide-y divide-border">
          {(all ? list : list.slice(0, ORDERS_SHOWN)).map((o) => (
            <li key={o.order_no} className="flex items-center gap-3 px-4 py-3 sm:px-6">
              <div className="min-w-0 flex-1">
                <span className="flex flex-wrap items-center gap-x-2">
                  <b className="font-semibold">
                    {o.kind === 'renewal' ? '续费 ' : ''}
                    {o.plan_name}
                  </b>
                  <Tag tone={ORDER_STATUS[o.status].tone}>{ORDER_STATUS[o.status].text}</Tag>
                </span>
                <span className="block text-label text-muted-foreground tabular-nums">
                  {formatDate(o.created_at, tz)} · <span className="font-mono">{o.order_no}</span>
                </span>
              </div>
              <span className="text-right tabular-nums">
                <b className="block font-semibold">{formatMoney(o.amount)}</b>
                <span className={cn('text-label', o.status === 'fulfilled' || o.status === 'paid' ? 'text-success' : 'text-muted-foreground')}>{profitText(o)}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
      {!all && list.length > ORDERS_SHOWN && (
        <button type="button" className="min-h-11 w-full cursor-pointer border-t border-border text-label font-semibold text-brand hover:bg-sunken" onClick={() => setAll(true)}>
          再看 {list.length - ORDERS_SHOWN} 单
        </button>
      )}
      </div>
    </section>
  )
}

/** 订单行的利润：付了的是赚到的，待付款的是付了才有，没成交的没有 */
function profitText(o: StorefrontOrder): string {
  if (o.status === 'fulfilled' || o.status === 'paid') return `利润 ${formatMoney(o.profit)}`
  if (o.status === 'pending') return `付款后赚 ${formatMoney(o.profit)}`
  return '没有成交'
}

const SAMPLE = ['a', 'b', 'c', 'd', 'e'].map((id) => ({
  plan_id: id,
  plan_name: '标准版套餐',
  items: [{ plan_id: id, plan_name: '标准版套餐', kind: 'subscription' as const, price_id: id, interval: 'month' as const, interval_count: 1, validity_days: null, list_amount: 3000, cost: 2400, amount: 3500 }],
}))

function StorefrontSkeleton() {
  return (
    <SkeletonOf label="分站加载中">
      <div className="mt-4 flex flex-col gap-8">
        <div className={cn(CARD, 'p-4 sm:p-6')}>
          <div className="flex items-center gap-4">
            <span className="size-12 rounded-xl bg-foreground/[0.06]" />
            <div>
              <p className="text-heading">我的分站</p>
              <p className="mt-0.5 text-label">客户自己买、续费、兑换</p>
            </div>
          </div>
          <p className="mt-4 border-t border-border pt-4 text-label leading-8">https://example.com/shop?s=00000000</p>
        </div>
        <div>
          <p className="px-1 text-heading">售价</p>
          <p className="px-1 text-label">10 个套餐，已上架 10 / 20 档</p>
          <ul className={cn(CARD, 'mt-3 divide-y divide-border')}>
            {SAMPLE.map((g) => (
              <PlanRow key={g.plan_id} plan={g} disabled={false} onClick={() => undefined} />
            ))}
          </ul>
        </div>
      </div>
    </SkeletonOf>
  )
}
