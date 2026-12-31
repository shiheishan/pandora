import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { z } from 'zod'
import { formatDate, formatMoney } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Button, Input, QueryView, Skeleton, Tag, Time, useToast } from '../../../ui'
import { discountText, QUOTA_STATE, quotaGrantBody, type QuotaBody, type QuotaForm } from './logic'
import { endsIntent, useIntentKey } from '../../actions'
import { useFailure, useInvalidateReseller, useResellerQuotas, type Quota } from './queries'
import css from './reseller.module.css'

// 折扣额度（发布开关 release.reseller.discount_quota）：给这位分销商发一笔「按某个折扣买多少原价」，到期或用完回到平时折扣。
// 开通、续费、兑换码、分站拿货都先吃额度；一单跨过额度边界时拆开算。销毁的单按退回的比例把额度还回去。
export function QuotaPanel({ id }: { id: string }) {
  const quotas = useResellerQuotas(id)
  const [granting, setGranting] = useState(false)
  if (quotas.isPending) return <Skeleton height={96} className="mt-(--space-24)" />
  return (
    <QueryView query={quotas} empty={null}>
      {(data) => (
        <section data-slot="reseller-quotas" aria-label="折扣额度" className="mt-(--space-24) text-foreground">
          <div className="flex flex-wrap items-center justify-between gap-(--space-8)">
            <h3 className="text-heading">折扣额度</h3>
            {data.released && !granting && (
              <Button size="sm" onClick={() => setGranting(true)}>
                发一笔额度
              </Button>
            )}
          </div>
          {!data.released && <p className={`${css.sub} mt-(--space-4)`}>还没对这位分销商开放：在「设置 → 降级开关」打开「分销折扣额度」，或把他加进名单。</p>}
          {granting && <GrantForm id={id} onDone={() => setGranting(false)} />}
          {data.released && data.items.length === 0 && !granting && (
            <p className={`${css.sub} mt-(--space-4)`}>没发过额度。开通、续费、兑换码、分站拿货都会先按额度折扣算，用完或到期回到平时折扣。</p>
          )}
          {data.items.length > 0 && (
            <ul className="mt-(--space-8) divide-y divide-border">
              {data.items.map((q) => (
                <QuotaRow key={q.id} reseller={id} quota={q} />
              ))}
            </ul>
          )}
        </section>
      )}
    </QueryView>
  )
}

function QuotaRow({ reseller, quota: q }: { reseller: string; quota: Quota }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [confirming, setConfirming] = useState(false)
  const revoke = useMutation({
    mutationFn: () => api.request(`v1/resellers/${reseller}/discount-quotas/${q.id}/revoke`, z.undefined(), { method: 'POST' }),
    onSuccess: () => {
      toast('已停用，之后的单回到平时折扣')
      void invalidate()
    },
    onError: (e) => fail(e),
  })
  const state = QUOTA_STATE[q.state]
  const live = q.state === 'active' || q.state === 'used_up'
  return (
    <li className="py-(--space-12)">
      <div className="flex flex-wrap items-center gap-(--space-8)">
        <b>{discountText(q.discount_bp)}</b>
        <span className="tabular-nums">额度 {formatMoney(q.amount)} 原价</span>
        <Tag tone={state.tone}>{state.label}</Tag>
        {live && (
          <span className="ml-auto inline-flex gap-(--space-8)">
            {confirming && (
              <Button size="xs" variant="text" onClick={() => setConfirming(false)} disabled={revoke.isPending}>
                不停了
              </Button>
            )}
            <Button size="xs" variant={confirming ? 'danger' : 'secondary'} busy={revoke.isPending} onClick={() => (confirming ? revoke.mutate() : setConfirming(true))}>
              {confirming ? '确认停用' : '停用'}
            </Button>
          </span>
        )}
      </div>
      <p className={`${css.sub} mt-(--space-4) tabular-nums`}>
        已用 {formatMoney(q.used)}（{q.orders} 单）· 剩 {formatMoney(q.remaining)} · 到期 <Time at={q.expires_at} variant="absolute" />
        {q.revoked_at && (
          <>
            {' '}
            · 停用于 <Time at={q.revoked_at} variant="absolute" />
          </>
        )}
      </p>
      {q.note && <p className={`${css.sub} mt-(--space-4)`}>{q.note}</p>}
      {confirming && <p className={`${css.sub} ${css.warnText} mt-(--space-4)`}>停用后之后的单回到平时折扣，已经按额度付过的单不变。</p>}
    </li>
  )
}

const EMPTY: QuotaForm = { off: '', amount: '', days: '7', note: '' }

function GrantForm({ id, onDone }: { id: string; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [form, setForm] = useState<QuotaForm>(EMPTY)
  const [errors, setErrors] = useState<Partial<Record<keyof QuotaForm, string>>>({})
  // 一次发放意图一把幂等键：断网或 5xx 后再点「发额度」重放同一个请求体（到期时刻按第一次点的算），后端只发一笔
  const intent = useIntentKey()
  const [pending, setPending] = useState<{ form: QuotaForm; body: QuotaBody } | null>(null)
  const grant = useMutation({
    mutationFn: (body: QuotaBody) =>
      api.request(`v1/resellers/${id}/discount-quotas`, z.object({ id: z.string() }), { method: 'POST', body, idempotencyKey: intent.keyFor([id, body]) }),
    onSuccess: () => {
      intent.reset()
      setPending(null)
      toast('已发，下一单起先按额度折扣算')
      void invalidate()
      onDone()
    },
    onError: (e) => {
      if (endsIntent(e)) {
        intent.reset()
        setPending(null)
      }
      fail(e, (f) => setErrors({ off: f.discount_bp, amount: f.amount, days: f.expires_at, note: f.note }))
    },
  })
  const set = (k: keyof QuotaForm) => (e: { target: { value: string } }) => {
    setForm({ ...form, [k]: e.target.value })
    setErrors({ ...errors, [k]: undefined })
  }
  const built = quotaGrantBody(form, new Date())
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if ('errors' in built) return setErrors(built.errors)
    const body = pending && JSON.stringify(pending.form) === JSON.stringify(form) ? pending.body : built.body
    setPending({ form, body })
    grant.mutate(body)
  }
  return (
    <form className={`${css.stack} mt-(--space-12) rounded-(--radius-card) bg-sunken p-(--space-16)`} onSubmit={submit} noValidate aria-label="发一笔额度">
      <div className="grid gap-(--space-12) sm:grid-cols-2">
        <Input label="优惠" suffix="%" inputMode="decimal" value={form.off} onChange={set('off')} placeholder="50 = 打 5 折" error={errors.off} data-autofocus="" />
        <Input label="额度（原价）" suffix="元" inputMode="decimal" value={form.amount} onChange={set('amount')} placeholder="1000" error={errors.amount} />
        <Input label="有效期" suffix="天" inputMode="numeric" value={form.days} onChange={set('days')} error={errors.days} />
        <Input label="备注（选填）" value={form.note} onChange={set('note')} placeholder="如：元旦活动" error={errors.note} />
      </div>
      <p className={css.sub}>
        {'body' in built
          ? `按零售价${discountText(built.body.discount_bp)}买 ${formatMoney(built.body.amount)} 原价，到 ${formatDate(built.body.expires_at)} 为止；用完或到期回到平时折扣。一单跨过额度边界时拆开算。`
          : '额度按原价金额算，不按单数。开通、续费、兑换码、分站拿货都先用额度。'}
      </p>
      <div className="flex justify-end gap-(--space-8)">
        <Button size="sm" onClick={onDone} disabled={grant.isPending}>
          取消
        </Button>
        <Button size="sm" variant="primary" type="submit" busy={grant.isPending}>
          发额度
        </Button>
      </div>
    </form>
  )
}
