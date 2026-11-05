import { useState } from 'react'
import { z } from 'zod'
import { useQuery, keepPreviousData } from '@tanstack/react-query'
import { formatDateTime, formatMoney } from '../../../core/format'
import { navigate, type RouteQuery } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Empty, Pager, QueryView, SearchField, Table, Tag, Toolbar, Button, type TableColumn } from '../../../ui'
import css from './Orders.module.css'

// GET v1/legacy-orders：迁入的旧站（七七云）订单，只读留档
const legacyRowSchema = z.object({
  id: z.string(),
  trade_no: z.string(),
  kind: z.enum(['new', 'renewal', 'upgrade', 'reset_traffic']),
  status: z.enum(['completed', 'cancelled', 'offset']),
  plan_name: z.string().nullable(),
  period: z.string(),
  total_amount: z.number().int(),
  payment_name: z.string().nullable(),
  commission_amount: z.number().int(),
  created_at: z.string(),
  paid_at: z.string().nullable(),
  user_id: z.string(),
  user_email: z.string(),
})
const legacyPageSchema = z.object({ orders: z.array(legacyRowSchema), total: z.number().int() })
type LegacyRow = z.output<typeof legacyRowSchema>

const PAGE = 25
const KINDS: Readonly<Record<LegacyRow['kind'], string>> = { new: '新购', renewal: '续费', upgrade: '变更套餐', reset_traffic: '流量重置' }
const STATUSES: Readonly<Record<LegacyRow['status'], { label: string; tone: 'ok' | 'neutral' }>> = {
  completed: { label: '已完成', tone: 'ok' },
  offset: { label: '已折抵', tone: 'neutral' },
  cancelled: { label: '已取消', tone: 'neutral' },
}
const PERIODS: Readonly<Record<string, string>> = {
  monthly: '月付',
  quarterly: '季付',
  half_yearly: '半年付',
  yearly: '年付',
  two_yearly: '两年付',
  three_yearly: '三年付',
  onetime: '一次性',
  reset_traffic: '—',
}

function useLegacyOrders(q: string, offset: number) {
  const api = useApi()
  return useQuery({
    queryKey: ['admin', 'billing', 'legacy-orders', q, offset],
    queryFn: ({ signal }) => api.get('v1/legacy-orders', legacyPageSchema, { signal, query: { q: q || undefined, limit: PAGE, offset } }),
    placeholderData: keepPreviousData,
  })
}

const columns: TableColumn<LegacyRow>[] = [
  { key: 'no', header: '订单号', width: '220px', mono: true, render: (o) => o.trade_no },
  { key: 'user', header: '用户', hideOnMobile: true, render: (o) => <span className={css.ellipsis}>{o.user_email}</span> },
  { key: 'kind', header: '类型', width: '88px', hideOnMobile: true, render: (o) => <Tag tone="neutral">{KINDS[o.kind]}</Tag> },
  { key: 'plan', header: '套餐', hideOnMobile: true, render: (o) => <span className={css.ellipsis}>{o.plan_name ?? '—'}</span> },
  { key: 'cycle', header: '周期', width: '90px', hideOnMobile: true, render: (o) => <span className={css.muted}>{PERIODS[o.period] ?? o.period}</span> },
  { key: 'amount', header: '金额', width: '110px', align: 'right', mono: true, render: (o) => formatMoney(o.total_amount) },
  { key: 'commission', header: '佣金', width: '90px', align: 'right', mono: true, hideOnMobile: true, render: (o) => (o.commission_amount > 0 ? formatMoney(o.commission_amount) : '—') },
  { key: 'pay', header: '支付方式', width: '110px', hideOnMobile: true, render: (o) => <span className={css.muted}>{o.payment_name ?? '—'}</span> },
  { key: 'status', header: '状态', width: '80px', hideOnMobile: true, render: (o) => <Tag tone={STATUSES[o.status].tone}>{STATUSES[o.status].label}</Tag> },
  { key: 'created', header: '创建时间', width: '150px', align: 'right', hideOnMobile: true, render: (o) => <span className={css.small}>{formatDateTime(o.created_at)}</span> },
]

/** 「迁移前订单」：从七七云迁入的历史订单，只读，不能操作。 */
export function LegacyOrdersList({ back }: { back: RouteQuery }) {
  const [q, setQ] = useState('')
  const [offset, setOffset] = useState(0)
  const orders = useLegacyOrders(q.trim(), offset)
  const total = orders.data?.total ?? 0
  return (
    <div className={css.page}>
      <Toolbar>
        <Button onClick={() => navigate('/billing/orders', { query: back })}>← 回到本站订单</Button>
        <SearchField
          aria-label="搜索迁移前订单"
          placeholder="订单号或用户邮箱"
          value={q}
          onChange={(e) => {
            setQ(e.target.value)
            setOffset(0)
          }}
        />
      </Toolbar>
      <QueryView
        query={orders}
        rows={8}
        isEmpty={(d) => d.orders.length === 0}
        empty={<Empty bare title={q ? '没有符合条件的订单' : '没有迁移前的订单'} description="这里是从七七云迁入的历史订单，只读。" />}
      >
        {(d) => (
          <Table
            label="迁移前订单列表"
            columns={columns}
            rows={d.orders}
            rowKey={(o) => o.id}
            boxed
            footer={
              <>
                <span className={css.footerText}>{`共 ${total.toLocaleString('en-US')} 条 · 只读`}</span>
                <Pager inline total={total} limit={PAGE} offset={offset} onChange={setOffset} />
              </>
            }
          />
        )}
      </QueryView>
    </div>
  )
}
