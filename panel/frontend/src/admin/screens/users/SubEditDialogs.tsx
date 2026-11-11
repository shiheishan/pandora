import { useState } from 'react'
import { isApiError } from '../../../core/api'
import { formatBytes, formatDateTime } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Input, Select, useToast } from '../../../ui'
import { endsIntent, useFailure, useIntentKey } from '../../actions'
import { okSchema, periodEndSetSchema, planChangedSchema, resetDoneSchema, useInvalidateUsers, usePlanOptions, type SubscriptionRow } from './api'
import { changePlanCandidates } from './detail'
import { ActionModal } from './dialogs'
import { subName, trafficQuota } from './model'
import { GiB, isoToLocalInput, localToRFC3339, parseLimitGiB, periodEndProblem } from './subEdit'
import css from './Users.module.css'

// 改到期、改上限、重置流量的原因 11-10 起选填且不再在界面上填（后端 ≤500 字，审计照写）；请求体不带 reason / note。

// ---------------------------------------------------------------------------
// 改到期：POST v1/subscriptions/{id}/period-end（reauth）
// ---------------------------------------------------------------------------
export function PeriodEndDialog({
  subscription,
  open,
  onClose,
  onDone,
  now,
}: {
  subscription: SubscriptionRow | null
  open: boolean
  onClose: () => void
  onDone: () => void
  now: Date
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  // null 表示还没动过：显示当前到期（对话框常驻挂载，换一份订阅打开时自然取那一份的到期）
  const [draftEnd, setDraftEnd] = useState<string | null>(null)
  const localEnd = draftEnd ?? (subscription?.current_period_end ? isoToLocalInput(subscription.current_period_end) : '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const close = () => {
    setDraftEnd(null)
    setErrors({})
    onClose()
  }

  const submit = async () => {
    if (!subscription) return
    const iso = localToRFC3339(localEnd)
    const problem = iso ? periodEndProblem(iso, now) : '时间格式不正确'
    if (problem) return setErrors({ period_end: problem })

    setBusy(true)
    try {
      const out = await api.post(`v1/subscriptions/${encodeURIComponent(subscription.id)}/period-end`, periodEndSetSchema, {
        body: { period_end: iso! },
      })
      toast(`到期时间已改为 ${formatDateTime(out.period_end)}`)
      close()
      onDone()
    } catch (e) {
      fail(e, { fields: setErrors })
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal open={open} title="改到期时间" busy={busy} confirm="确认修改" disabled={!subscription} onCancel={close} onConfirm={() => void submit()}>
      {subscription?.current_period_end && <p className={css.dialogText}>当前到期：{formatDateTime(subscription.current_period_end)}</p>}
      <p className={css.dialogText}>可提前也可延后；只改到期时刻，不折算流量、不改状态。已过期的请用「加时长」救回。</p>
      <Input
        label="新到期时间"
        type="datetime-local"
        value={localEnd}
        onChange={(e) => {
          setDraftEnd(e.target.value)
          setErrors((f) => ({ ...f, period_end: '' }))
        }}
        error={errors.period_end || undefined}
        data-autofocus=""
      />
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 改流量上限：POST v1/subscriptions/{id}/quota（reauth）
// ---------------------------------------------------------------------------
export function QuotaLimitDialog({
  subscription,
  open,
  onClose,
  onDone,
}: {
  subscription: SubscriptionRow | null
  open: boolean
  onClose: () => void
  onDone: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const q = subscription ? trafficQuota(subscription.quotas) : undefined
  // null 表示还没动过：显示当前上限（GiB）
  const [draftGiB, setDraftGiB] = useState<string | null>(null)
  const limitGiB = draftGiB ?? (q && q.limit !== null ? String(Number((q.limit / GiB).toFixed(3))) : '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const close = () => {
    setDraftGiB(null)
    setErrors({})
    onClose()
  }

  const submit = async () => {
    if (!subscription || !q) return
    const parsed = parseLimitGiB(limitGiB)
    if ('error' in parsed) return setErrors({ limit_bytes: parsed.error })

    const limit_bytes = parsed.bytes
    setBusy(true)
    try {
      await api.post(`v1/subscriptions/${encodeURIComponent(subscription.id)}/quota`, okSchema, {
        body: { metric: q.metric, period: q.period, limit_bytes },
      })
      toast('流量上限已更新')
      close()
      onDone()
    } catch (e) {
      fail(e, { fields: setErrors })
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal open={open} title="改流量上限" busy={busy} confirm="确认修改" disabled={!subscription || !q} onCancel={close} onConfirm={() => void submit()}>
      {subscription && q && (
        <>
          <p className={css.dialogText}>订阅：{subName(subscription)}</p>
          <p className={css.dialogText}>
            当前上限：{q.limit === null ? '不限' : formatBytes(q.limit)} · 本期已用：{formatBytes(q.consumed)}
          </p>
          <Input
            label="新上限（GiB，留空为不限）"
            inputMode="decimal"
            mono
            value={limitGiB}
            onChange={(e) => {
              setDraftGiB(e.target.value)
              setErrors((f) => ({ ...f, limit_bytes: '' }))
            }}
            error={errors.limit_bytes || undefined}
            data-autofocus=""
          />
        </>
      )}
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 重置流量：POST v1/subscriptions/{id}/traffic-reset（reauth + 幂等 traffic_manual_reset）
// ---------------------------------------------------------------------------
export function ResetTrafficDialog({
  user,
  subscription,
  onClose,
  onDone,
}: {
  user: { id: string; email: string }
  subscription: SubscriptionRow | null
  onClose: () => void
  onDone: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateUsers()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const quota = subscription ? trafficQuota(subscription.quotas) : undefined
  const used = quota?.consumed

  const close = () => {
    setError(null)
    intent.reset()
    onClose()
  }

  const submit = async () => {
    if (!subscription) return
    const body = {}
    setBusy(true)
    try {
      const r = await api.post(`v1/subscriptions/${encodeURIComponent(subscription.id)}/traffic-reset`, resetDoneSchema, {
        body,
        idempotencyKey: intent.keyFor([subscription.id, body]),
      })
      intent.reset()
      toast(`已重置 ${user.email} 的${subName(subscription)}的本期流量，清零 ${formatBytes(r.freed_bytes)}`)
      void invalidate()
      close()
      onDone()
    } catch (e) {
      if (endsIntent(e)) intent.reset()
      // 422（订阅不在生效中）没有 fields，把话显示在框里
      if (isApiError(e, 'validation_failed') && Object.keys(e.fields).length === 0) setError(e.message)
      else fail(e, (f) => setError(Object.values(f)[0] ?? null))
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal
      open={subscription !== null}
      title="立即重置已用流量？"
      busy={busy}
      confirm="重置"
      tone="danger"
      disabled={!subscription}
      onCancel={close}
      onConfirm={() => void submit()}
    >
      {subscription && (
        <p className={css.dialogText}>
          {user.email} 的「{subName(subscription)}」已用{used !== undefined ? ` ${formatBytes(used)} ` : '的流量'}将清零。只重置这一份，会写进审计。
        </p>
      )}
      {error && (
        <p className={css.dialogText} role="alert">
          {error}
        </p>
      )}
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 换套餐：POST v1/subscriptions/{id}/change-plan（只要登录、无幂等：重放回 409「已经是这个套餐」）
// 只换套餐，到期、流量上限与已用、设备数都不动；不建订单、不动余额
// ---------------------------------------------------------------------------
export function ChangePlanDialog({
  subscription,
  onClose,
  onDone,
}: {
  subscription: SubscriptionRow | null
  onClose: () => void
  onDone: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const plans = usePlanOptions()
  const [planId, setPlanId] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const candidates = subscription && plans.data ? changePlanCandidates(plans.data, subscription.plan_id) : []
  const target = candidates.find((p) => p.id === planId)

  const close = () => {
    setPlanId('')
    setErrors({})
    onClose()
  }

  const submit = async () => {
    if (!subscription) return
    if (!target) return setErrors({ plan_id: '请选择套餐' })
    setBusy(true)
    try {
      await api.post(`v1/subscriptions/${encodeURIComponent(subscription.id)}/change-plan`, planChangedSchema, { body: { plan_id: target.id } })
      toast(`已把${subName(subscription)}换成「${target.name}」`)
      close()
      onDone()
    } catch (e) {
      fail(e, { fields: setErrors })
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal
      open={subscription !== null}
      title="换套餐"
      busy={busy}
      confirm="确认更换"
      disabled={!subscription || !target}
      onCancel={close}
      onConfirm={() => void submit()}
    >
      {subscription && (
        <>
          <p className={css.dialogText}>
            订阅：{subName(subscription)}（现在是「{subscription.plan_name}」）
          </p>
          <p className={css.dialogText}>
            只换套餐：到期时间、本期流量上限与已用、设备数都不变，能用的线路立即按新套餐；限速与下个周期的流量按新套餐。不建订单、不动余额，会写进审计。
          </p>
          {plans.isPending ? (
            <p className={css.dialogText}>正在读取套餐…</p>
          ) : plans.isError ? (
            <p className={css.dialogText} role="alert">
              套餐目录读取失败，关掉再试一次。
            </p>
          ) : candidates.length === 0 ? (
            <p className={css.dialogText}>没有可换的套餐：只能换成已发布、同类型、同流量重置方式的套餐。</p>
          ) : (
            <Select
              label="换成"
              emptyOption="选择套餐"
              options={candidates.map((p) => ({ value: p.id, label: p.name }))}
              value={planId}
              onChange={(e) => {
                setPlanId(e.target.value)
                setErrors((f) => ({ ...f, plan_id: '' }))
              }}
              error={errors.plan_id || undefined}
            />
          )}
        </>
      )}
    </ActionModal>
  )
}
