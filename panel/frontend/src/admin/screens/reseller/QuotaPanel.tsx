import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { z } from 'zod'
import { formatDate, formatMoney } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Button, Input, QueryView, Skeleton, Tag, Time, useToast } from '../../../ui'
import { discountText, QUOTA_STATE, quotaGrantBody, tierBody, type QuotaBody, type QuotaForm, type TierBody, type TierForm } from './logic'
import { endsIntent, useIntentKey } from '../../actions'
import { useFailure, useInvalidateReseller, useResellerQuotas, type MonthlyTier, type Quota } from './queries'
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
          {(data.released || data.monthly_tier) && <TierSection id={id} tier={data.monthly_tier} released={data.released} />}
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

// 每月阶梯（同一个开关）：本月（站点时区自然月）原价累计过门槛之后按阶梯折扣；额度先用，额度用掉的原价也算进累计。
// 开关关着时只给看和清掉（配要开关开着，同 Go）。
function TierSection({ id, tier, released }: { id: string; tier: MonthlyTier | null; released: boolean }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [editing, setEditing] = useState(false)
  const [clearing, setClearing] = useState(false)
  const clear = useMutation({
    mutationFn: () => api.request(`v1/resellers/${id}/monthly-tier`, z.undefined(), { method: 'PUT', body: { threshold: null } }),
    onSuccess: () => {
      setClearing(false)
      toast('已清掉，之后的单不再按阶梯算')
      void invalidate()
    },
    onError: (e) => fail(e),
  })
  return (
    <div data-slot="reseller-tier" className="mt-(--space-16) border-t border-border pt-(--space-16)">
      <div className="flex flex-wrap items-center justify-between gap-(--space-8)">
        <h4 className="text-label font-semibold">每月阶梯</h4>
        {!editing && (
          <span className="inline-flex gap-(--space-8)">
            {tier && clearing && (
              <Button size="xs" variant="text" onClick={() => setClearing(false)} disabled={clear.isPending}>
                不清了
              </Button>
            )}
            {tier && (
              <Button size="xs" variant={clearing ? 'danger' : 'secondary'} busy={clear.isPending} onClick={() => (clearing ? clear.mutate() : setClearing(true))}>
                {clearing ? '确认清掉' : '清掉'}
              </Button>
            )}
            {!clearing && released && (
              <Button size="xs" onClick={() => setEditing(true)}>
                {tier ? '改' : '配阶梯'}
              </Button>
            )}
          </span>
        )}
      </div>
      {tier ? (
        <p className={`${css.sub} mt-(--space-4) tabular-nums`}>
          本月原价累计过 {formatMoney(tier.threshold)} 后<b className="text-foreground">{discountText(tier.discount_bp)}</b> · 本月已 {formatMoney(tier.month_amount)}
          {tier.remaining > 0 ? `，还差 ${formatMoney(tier.remaining)}` : '，已过门槛'} · <span className="whitespace-nowrap">{formatDate(tier.resets_at)} 重新计</span>
        </p>
      ) : (
        !editing && <p className={`${css.sub} mt-(--space-4)`}>没配。配了以后，他每月原价累计过门槛的部分自动按阶梯折扣算，下个月一号从零数。</p>
      )}
      {clearing && <p className={`${css.sub} ${css.warnText} mt-(--space-4)`}>清掉后之后的单不再按阶梯算，已经付过的单不变。</p>}
      {editing && <TierEditForm id={id} tier={tier} onDone={() => setEditing(false)} />}
    </div>
  )
}

function TierEditForm({ id, tier, onDone }: { id: string; tier: MonthlyTier | null; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [form, setForm] = useState<TierForm>(tier ? { threshold: String(tier.threshold / 100), off: String(tier.discount_bp / 100) } : { threshold: '', off: '' })
  const [errors, setErrors] = useState<Partial<Record<keyof TierForm, string>>>({})
  // PUT 本身幂等：重放同一个请求体结果一样，不用幂等键
  const save = useMutation({
    mutationFn: (body: TierBody) => api.request(`v1/resellers/${id}/monthly-tier`, z.undefined(), { method: 'PUT', body }),
    onSuccess: () => {
      toast('已保存，下一单起按新的阶梯算')
      void invalidate()
      onDone()
    },
    onError: (e) => fail(e, (f) => setErrors({ threshold: f.threshold, off: f.discount_bp })),
  })
  const set = (k: keyof TierForm) => (e: { target: { value: string } }) => {
    setForm({ ...form, [k]: e.target.value })
    setErrors({ ...errors, [k]: undefined })
  }
  const built = tierBody(form)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if ('errors' in built) return setErrors(built.errors)
    save.mutate(built.body)
  }
  return (
    <form className={`${css.stack} mt-(--space-12) rounded-(--radius-card) bg-sunken p-(--space-16)`} onSubmit={submit} noValidate aria-label="配每月阶梯">
      <div className="grid gap-(--space-12) sm:grid-cols-2">
        <Input label="每月门槛（原价）" suffix="元" inputMode="decimal" value={form.threshold} onChange={set('threshold')} placeholder="9300" error={errors.threshold} data-autofocus="" />
        <Input label="过了门槛的优惠" suffix="%" inputMode="decimal" value={form.off} onChange={set('off')} placeholder="50 = 打 5 折" error={errors.off} />
      </div>
      <p className={css.sub}>
        {'body' in built
          ? `每月原价累计过 ${formatMoney(built.body.threshold)} 之后，超出的部分按零售价${discountText(built.body.discount_bp)}；跨门槛那一单拆开算。比他平时的折扣不优惠时不用。`
          : '按原价金额算，不按单数。额度先用，额度用掉的原价也算进本月累计；销毁退款的单按退的比例扣回。'}
      </p>
      <div className="flex justify-end gap-(--space-8)">
        <Button size="sm" onClick={onDone} disabled={save.isPending}>
          取消
        </Button>
        <Button size="sm" variant="primary" type="submit" busy={save.isPending}>
          保存
        </Button>
      </div>
    </form>
  )
}
