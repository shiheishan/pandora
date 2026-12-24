import { PlusSignIcon } from '@hugeicons-pro/core-stroke-rounded'
import { useState } from 'react'
import { isApiError } from '../../../core/api-error'
import { formatMoney } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Button, Empty, HoldButton, Input, Modal, QueryView, Table, TextArea, useToast, type TableColumn } from '../../../ui'
import { useFailure, useIntentKey } from '../../actions'
import { PageActions } from '../../kit'
import { adjustmentSchema, useAdjustments, useInvalidateBilling, type Adjustment } from './queries'
import css from './Billing.module.css'
import { adjustBody, adjustEffect, adjustmentView, adjustProblems, emptyAdjust, reverseReason, todayLocal, type AdjustForm } from './adjust'
import { reasonProblem } from './logic'

export function AdjustTab() {
  const list = useAdjustments()
  const [formOpen, setFormOpen] = useState(false)
  const [reversing, setReversing] = useState<Adjustment | null>(null)

  const columns: TableColumn<Adjustment>[] = [
    {
      key: 'reason',
      header: '原因 · 登记人',
      render: (a) => {
        const v = adjustmentView(a)
        return (
          <>
            <span className={css.ellipsis} title={a.reason}>{a.reason}</span>
            <span className={css.sub2}>
              {v.meta}
              <span className="m-only-inline"> · 生效 {a.effective_on}</span>
            </span>
          </>
        )
      },
    },
    {
      key: 'effective_on',
      header: '生效日',
      hideOnMobile: true,
      width: '110px',
      render: (a) => <span className={`${css.muted} num`}>{a.effective_on}</span>,
    },
    {
      key: 'amount',
      header: '金额',
      width: '120px',
      align: 'right',
      render: (a) => {
        const v = adjustmentView(a)
        return <span className={`${css.num} ${css[`tone_${v.tone}`]}`}>{v.amount}</span>
      },
    },
    {
      key: 'act',
      header: '',
      width: '72px',
      align: 'right',
      render: (a) => {
        const v = adjustmentView(a)
        if (v.state === 'open') {
          return (
            <Button variant="text" size="xs" onClick={() => setReversing(a)}>
              冲销
            </Button>
          )
        }
        return <span className={css.small}>{v.state === 'reversal' ? '冲销单' : '已冲销'}</span>
      },
    },
  ]

  return (
    <div className={css.page}>
      <PageActions>
        <Button variant="primary" icon={PlusSignIcon} onClick={() => setFormOpen(true)}>
          登记调整
        </Button>
      </PageActions>
      {formOpen && <AdjustDialog onClose={() => setFormOpen(false)} />}
      <QueryView
        query={list}
        rows={3}
        shape="table"
        isEmpty={(d) => d.length === 0}
        empty={
          <Empty
            bare
            title="还没有收入调整"
            description="渠道手续费返还、线下补录这类不经订单的收入，在这里登记后计入报表。"
          />
        }
      >
        {(rows) => (
          <Table
            label="收入调整列表"
            columns={columns}
            boxed
            rows={rows}
            rowKey={(a) => a.id}
            rowClassName={(a) => (adjustmentView(a).state === 'reversed' ? css.faded : undefined)}
          />
        )}
      </QueryView>
      {reversing && <ReverseDialog key={reversing.id} a={reversing} onClose={() => setReversing(null)} />}
    </div>
  )
}

/** 登记收入调整：一个弹窗填完，长按登记（登记后不能改，只能冲销）。金额下面随填随写「收入增加 / 减少多少」，正负号填反当场看得出来 */
function AdjustDialog({ onClose }: { onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateBilling()
  const [form, setForm] = useState<AdjustForm>(emptyAdjust)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const today = todayLocal()
  const set = <K extends keyof AdjustForm>(key: K, value: AdjustForm[K]) => {
    setForm((f) => ({ ...f, [key]: value }))
    setErrors((e) => ({ ...e, [key === 'effectiveOn' ? 'effective_on' : key]: '' }))
  }
  const submit = async () => {
    const problems = adjustProblems(form, today)
    if (Object.keys(problems).length) {
      setErrors(problems)
      throw new Error('invalid adjustment')
    }
    const body = adjustBody(form)
    setBusy(true)
    try {
      await api.post('v1/revenue/adjustments', adjustmentSchema, { body, idempotencyKey: intent.keyFor(body) })
      intent.reset()
      toast('已登记收入调整')
      onClose()
    } catch (e) {
      fail(e, { fields: setErrors, intent })
      // 抛出让长按键复原，可以改了再按（HoldButton：resolve 才算完成）
      throw e
    } finally {
      setBusy(false)
      void invalidate()
    }
  }
  return (
    <Modal
      open
      onClose={onClose}
      dismissible={!busy}
      title="登记收入调整"
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          {/* 动报表、改不了：长按确认（xiaobai 12-06 定） */}
          <HoldButton size="dialog" variant="primary" busy={busy} onConfirm={submit}>
            按住登记
          </HoldButton>
        </>
      }
    >
      <div className={css.dialogBody}>
        <p className={css.dialogText}>只计入收入报表，不动用户余额。登记后不能修改，只能冲销。</p>
        <Input
          label="金额"
          suffix="元"
          inputMode="decimal"
          value={form.amount}
          onChange={(e) => set('amount', e.target.value)}
          error={errors.amount}
          hint={adjustEffect(form.amount)}
          data-autofocus=""
        />
        <TextArea label="原因（写入审计）" rows={2} value={form.reason} onChange={(e) => set('reason', e.target.value)} error={errors.reason} />
        <Input label="生效日" type="date" max={today} value={form.effectiveOn} onChange={(e) => set('effectiveOn', e.target.value)} error={errors.effective_on} hint="留空为今天" />
      </div>
    </Modal>
  )
}

/** POST v1/revenue/adjustments/{id}/reverse：设计缺原因输入，契约补必填（默认「冲销：原因」） */
function ReverseDialog({ a, onClose }: { a: Adjustment; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateBilling()
  const [reason, setReason] = useState(() => reverseReason(a))
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async () => {
    const problem = reasonProblem(reason, '冲销原因')
    if (problem) {
      setError(problem)
      throw new Error(problem)
    }
    const body = { reason: reason.trim() }
    setBusy(true)
    try {
      await api.post(`v1/revenue/adjustments/${encodeURIComponent(a.id)}/reverse`, adjustmentSchema, { body, idempotencyKey: intent.keyFor([a.id, body]) })
      intent.reset()
      toast('已追加冲销记录')
      onClose()
    } catch (e) {
      fail(e, { fields: (f) => setError(f.reason ?? Object.values(f).join('；')), intent })
      // 409 已冲销 / 反向记录不能再冲销：关框，列表按最新状态重画
      if (isApiError(e, 'conflict')) onClose()
      // 抛出让长按键复原，可以改了再按（HoldButton：resolve 才算完成）
      throw e
    } finally {
      setBusy(false)
      void invalidate()
    }
  }
  const v = adjustmentView(a)
  return (
    <Modal
      open
      onClose={onClose}
      dismissible={!busy}
      title="冲销这条调整？"
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          {/* 撤不回：长按确认（xiaobai 12-06 定） */}
          <HoldButton size="dialog" variant="danger" busy={busy} onConfirm={() => submit()}>
            按住冲销
          </HoldButton>
        </>
      }
    >
      <div className={css.dialogBody}>
        <p className={css.dialogText}>
          系统会追加一条金额相反的记录（{v.amount.startsWith('+') ? '−' : '+'}
          {formatMoney(Math.abs(a.amount))}，生效日同为 {a.effective_on}），原记录保留。
        </p>
        <TextArea
          label="冲销原因（写入审计）"
          rows={2}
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
