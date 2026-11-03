import { useState } from 'react'
import { isApiError } from '../../../core/api'
import { formatDateTime, formatMoney } from '../../../core/format'
import { href, navigate, useHashLocation } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Button, Empty, FilterTabs, Modal, Pager, QueryView, Table, Tag, TextArea, Toolbar, useToast, type TableColumn } from '../../../ui'
import { useFailure, useIntentKey } from '../../actions'
import { useInvalidateUsers } from '../users/api'
import { LATE_PAGE, lateAppliedSchema, useInvalidateBilling, useLatePayments, type LateCase } from './api'
import css from './Billing.module.css'
import { ageDays, lateFilterOf, lateFilterQuery, LATE_FILTERS, LATE_STATUS_VIEW, lateKindLabel, lateReason, reasonProblem, type LateFilter } from './model'

export function ArrearsTab({ now }: { now: Date }) {
  const location = useHashLocation()
  const filter: LateFilter = lateFilterOf(location.query.get('s'))
  const offset = Math.max(0, Number.parseInt(location.query.get('o') ?? '', 10) || 0)
  const status = LATE_FILTERS.find(([k]) => k === filter)![2]
  const late = useLatePayments(status, offset)
  const [applying, setApplying] = useState<LateCase | null>(null)
  const go = (next: { filter?: LateFilter; offset?: number }) => {
    const f = next.filter ?? filter
    const o = next.offset ?? offset
    navigate('/billing/arrears', { replace: true, query: { s: lateFilterQuery(f), o: o || undefined } })
  }

  const columns: TableColumn<LateCase>[] = [
    {
      // 设计稿用户与原因分两列；960 宽放不下两列不换行的邮箱与单号，上下叠成一格
      key: 'who',
      header: '用户 · 原因',
      render: (c) => (
        <span className={css.stack}>
          <a className={css.link} href={href(`/users/list/${encodeURIComponent(c.user_id)}`)}>
            {c.user_email}
          </a>
          <span className={css.sub2}>{lateReason(c)}</span>
        </span>
      ),
    },
    { key: 'amount', header: '金额', width: '110px', align: 'right', mono: true, render: (c) => formatMoney(c.amount) },
    {
      key: 'age',
      header: '账龄',
      hideOnMobile: true,
      width: '72px',
      align: 'right',
      render: (c) => {
        const days = ageDays(c.received_at, now)
        return (
          <span className={c.status === 'suspense' && days > 30 ? css.tone_danger : css.muted} title={`到账于 ${formatDateTime(c.received_at)}`}>
            {days} 天
          </span>
        )
      },
    },
    {
      key: 'status',
      header: '状态',
      hideOnMobile: true,
      width: '100px',
      render: (c) => {
        const v = LATE_STATUS_VIEW[c.status]
        return (
          <span title={c.resolution_reason ? `${c.resolved_at ? formatDateTime(c.resolved_at) : ''} ${c.resolution_reason}` : undefined}>
            <Tag tone={v.tone}>{v.label}</Tag>
          </span>
        )
      },
    },
    {
      key: 'act',
      header: '',
      width: '100px',
      align: 'right',
      render: (c) =>
        c.status === 'suspense' ? (
          <Button size="sm" onClick={() => setApplying(c)}>
            转入余额
          </Button>
        ) : null,
    },
  ]

  return (
    <div className={css.page}>
      <Toolbar
        end={
          <span className={css.tsum}>
            待处理合计 <b className={css.num}>{late.data ? formatMoney(late.data.pending_amount) : '…'}</b>
          </span>
        }
      >
        <FilterTabs
          label="到账状态"
          items={LATE_FILTERS.map(([value, label]) => ({ value, label }))}
          value={filter}
          onChange={(f) => go({ filter: f, offset: 0 })}
        />
      </Toolbar>
      <QueryView
        query={late}
        rows={4}
        isEmpty={(d) => d.cases.length === 0}
        empty={
          <Empty
            bare
            title={filter === 'suspense' ? '没有待处理的到账' : filter === 'applied' ? '还没有转入余额的记录' : '没有待处理到账'}
            description="这里空着是好事：只有「钱已经到账、却找不到可以对应的订单」才会出现，例如订单取消后才到账、续费时订阅已结束。出现后点「转入余额」，这笔钱记给用户。"
          />
        }
      >
        {(d) => {
          const total = d.total
          const showCount = total <= LATE_PAGE
          return (
            <Table
              label="待处理到账列表"
              columns={columns}
              rows={d.cases}
              rowKey={(c) => c.id}
              boxed
              footer={
                <>
                  {showCount && <span>共 {total} 条</span>}
                  <Pager inline total={total} limit={LATE_PAGE} offset={offset} onChange={(o) => go({ offset: o })} />
                </>
              }
            />
          )
        }}
      </QueryView>
      {applying && <ApplyDialog key={applying.id} c={applying} onClose={() => setApplying(null)} />}
    </div>
  )
}

/** POST v1/late-payments/{id}/apply-to-balance：设计确认框本来就标了 reauth，契约补必填的处理原因 */
function ApplyDialog({ c, onClose }: { c: LateCase; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateBilling()
  const invalidateUsers = useInvalidateUsers()
  const [reason, setReason] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async () => {
    const problem = reasonProblem(reason, '处理原因')
    if (problem) return setError(problem)
    const body = { reason: reason.trim() }
    setBusy(true)
    try {
      await api.post(`v1/late-payments/${encodeURIComponent(c.id)}/apply-to-balance`, lateAppliedSchema, { body, idempotencyKey: intent.keyFor([c.id, body]) })
      intent.reset()
      toast(`已转入 ${c.user_email} 的余额`)
      onClose()
    } catch (e) {
      fail(e, { fields: (f) => setError(f.reason ?? Object.values(f).join('；')), intent })
      // 409「已经处理过了」：关框，列表按最新状态重画；断网与 5xx 留着框，用同一把键重试
      if (isApiError(e, 'conflict')) onClose()
    } finally {
      setBusy(false)
      void invalidate()
      void invalidateUsers()
    }
  }
  return (
    <Modal
      open
      onClose={onClose}
      dismissible={!busy}
      title="转入余额？"
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={() => void submit()}>
            转入余额
          </Button>
        </>
      }
    >
      <div className={css.dialogBody}>
        <p className={css.dialogText}>
          {c.user_email} 的余额将增加 {formatMoney(c.amount)}，这笔待处理到账关闭。（{lateKindLabel(c.case_kind)}）
        </p>
        <TextArea
          label="处理原因（写入审计）"
          rows={3}
          value={reason}
          onChange={(e) => {
            setReason(e.target.value)
            setError('')
          }}
          error={error}
          data-autofocus=""
        />
      </div>
    </Modal>
  )
}
