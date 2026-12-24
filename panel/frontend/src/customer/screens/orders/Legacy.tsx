import { useState } from 'react'
import { cn } from '@/lib/utils'
import { formatDateTime, formatMoney } from '../../../core/format'
import { Reveal, Tag } from '../../../ui'
import { Icon } from '../../kit'
import { LoadError } from '../common/Blocks'
import { LEGACY_BADGE, LEGACY_ICON, legacyLines, legacyTitle, useLegacyOrders, type LegacyOrder } from './legacy-data'
import { CHEVRON, LIST, ListTitle, MoreButton, ORDER_ROW, RowContent, useSteadyRow } from './Parts'
import { ReceiptView } from './Receipt'

/**
 * 迁移前的订单：从旧站迁过来的本人订单，只读。没有就整块不画（新装的站点、迁移后才注册的人）；
 * 读失败时只在这块里给重试，不影响上面的订单。展开不走地址（`#/orders/<id>` 只认新订单）。
 */
export function LegacyOrders() {
  const pages = useLegacyOrders()
  const [open, setOpen] = useState<string | null>(null)
  const hold = useSteadyRow(open)

  if (pages.isError) {
    return (
      <section>
        <ListTitle>迁移前的订单</ListTitle>
        <LoadError error={pages.error} onRetry={() => void pages.refetch()} what="迁移前的订单" />
      </section>
    )
  }
  const rows = pages.data?.pages.flatMap((p) => p.orders) ?? []
  const total = pages.data?.pages[0]?.total ?? 0
  if (rows.length === 0) return null

  return (
    <section>
      <ListTitle aside={`${total} 笔`}>迁移前的订单</ListTitle>
      <div className={LIST}>
        {rows.map((o) => (
          <LegacyLine
            key={o.id}
            order={o}
            open={o.id === open}
            onToggle={(row) => {
              hold(row)
              setOpen(o.id === open ? null : o.id)
            }}
          />
        ))}
      </div>
      {pages.hasNextPage && (
        <MoreButton busy={pages.isFetchingNextPage} onClick={() => void pages.fetchNextPage()}>
          显示更早的订单（还有 {total - rows.length} 笔）
        </MoreButton>
      )}
    </section>
  )
}

function LegacyLine({ order, open, onToggle }: { order: LegacyOrder; open: boolean; onToggle: (row: HTMLElement) => void }) {
  const badge = LEGACY_BADGE[order.status]
  return (
    <div>
      <button type="button" className={ORDER_ROW} aria-expanded={open} onClick={(e) => onToggle(e.currentTarget)}>
        <RowContent
          icon={LEGACY_ICON[order.kind]}
          iconClass="max-sm:hidden"
          title={legacyTitle(order)}
          // 不按月分组，日期带年份
          sub={formatDateTime(order.created_at).slice(0, 10)}
          amount={formatMoney(order.total_amount)}
          tag={<Tag tone={badge.tone}>{badge.label}</Tag>}
          muted={badge.tone === 'neutral'}
        />
        <Icon name="chev" size={18} className={cn(CHEVRON, open && 'rotate-90')} />
      </button>
      <Reveal open={open}>
        <LegacyReceipt order={order} />
      </Reveal>
    </div>
  )
}

function LegacyReceipt({ order }: { order: LegacyOrder }) {
  const paid = order.status !== 'cancelled'
  const at = order.paid_at ? `${formatDateTime(order.paid_at)} ` : ''
  return (
    <ReceiptView
      ok={paid}
      result={paid ? `${at}已支付${order.status === 'offset' ? '，后来换套餐时算进了新套餐的价钱' : ''}` : '已取消，没有付款'}
      lines={legacyLines(order)}
      payments={paid && order.payment_name ? [{ name: order.payment_name }] : []}
      orderNo={order.trade_no}
    />
  )
}
