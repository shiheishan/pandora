// 分销中心的批量开弹层；续费的在 RenewSheets.tsx

import { useState } from 'react'
import { formatMoney } from '../../../core/format'
import { Input, Select, Skeleton, TextArea } from '../../../ui'
import { Btn, Meta, Sheet } from '../../kit'
import type { ResellerMe } from '../../queries'
import { usePlans } from '../common/catalog'
import { endsIntent, useIntentKey } from '../common/intent'
import { useOpen } from './queries'
import { ExportPanel } from './Export'
import { BATCH_MAX, discountText, parseOpen, quotaBatchTotal } from './logic'
import { PeriodField } from './PeriodField'
import css from './Reseller.module.css'

/** 开订阅：选好开通后，同一个弹层换成「开好了」，直接复制或存文件 */
export function OpenSheet({ open, onClose, me }: { open: boolean; onClose: () => void; me: ResellerMe }) {
  const plans = usePlans()
  const mutation = useOpen()
  const key = useIntentKey()
  const [planId, setPlanId] = useState('')
  const [priceId, setPriceId] = useState('')
  const [count, setCount] = useState('1')
  const [labels, setLabels] = useState('')
  const [errors, setErrors] = useState<{ plan?: string; price?: string; count?: string; labels?: string; form?: string }>({})
  const [done, setDone] = useState<{ ids: string[]; total: number } | null>(null)
  // 再次打开时才回到表单：关的时候就换，退出动效里会闪一下表单
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) setDone(null)
  }
  // 先选套餐（下拉），再选买多久（xiaobai 12-08 定：一行一个「套餐 × 时长」太长，找不到）
  const openable = (plans.data ?? []).filter((p) => p.allow_new_purchase && p.prices.length > 0)
  const plan = openable.find((p) => p.id === planId)
  const price = plan?.prices.find((pr) => pr.id === priceId)
  const parsed = parseOpen(count, labels)
  // 有折扣额度时先吃额度，与扣钱同一个算法
  const sum = price && 'count' in parsed ? quotaBatchTotal(price.unit_amount, me.discount_bp, me.discount_quotas, parsed.count, me.monthly_tier) : null
  const quota = me.discount_quotas[0]
  const tier = me.monthly_tier

  // 换套餐时尽量留住同样的时长（「1 年」换个套餐还是「1 年」）；只有一档就直接选上
  function pickPlan(id: string) {
    const next = openable.find((p) => p.id === id)
    const was = plan?.prices.find((pr) => pr.id === priceId)
    const same = was && next?.prices.find((pr) => pr.billing_interval === was.billing_interval && pr.interval_count === was.interval_count)
    setPlanId(id)
    setPriceId(same?.id ?? (next?.prices.length === 1 ? next.prices[0]!.id : ''))
    setErrors((e) => ({ ...e, plan: undefined, price: undefined }))
  }

  function close() {
    setErrors({})
    onClose()
  }

  function submit() {
    if (!plan) return setErrors({ plan: '先选套餐' })
    if (!price) return setErrors({ price: '再选买多久' })
    if ('error' in parsed) return setErrors(parsed.error)
    setErrors({})
    const body = { plan_id: plan.id, price_id: price.id, count: parsed.count, labels: parsed.labels }
    mutation.mutate(
      { body, key: key.keyFor(body) },
      {
        onSuccess: (r) => {
          key.reset()
          setCount('1')
          setLabels('')
          setDone({ ids: r.subscription_ids, total: r.total })
        },
        onError: (e) => {
          if (endsIntent(e)) key.reset()
          const f = (e as { fields?: Record<string, string> }).fields
          setErrors({ count: f?.count, labels: f?.labels, plan: f?.plan_id, price: f?.price_id, form: f && Object.keys(f).length > 0 ? undefined : e.message || '没开成，请稍后再试' })
        },
      },
    )
  }

  if (done) {
    return (
      <Sheet
        open={open}
        onClose={close}
        title={`开好了 ${done.ids.length} 份`}
        size={480}
        actions={
          <Btn tone="soft" onClick={close}>
            完成
          </Btn>
        }
      >
        <p className={css.p}>
          从余额扣了 <b>{formatMoney(done.total)}</b>。第一次使用时开始计时，你自己试用也算。
        </p>
        <ExportPanel source={{ kind: 'batch', ids: done.ids }} />
      </Sheet>
    )
  }

  return (
    <Sheet
      open={open}
      onClose={close}
      title="开订阅"
      size={480}
      dismissible={!mutation.isPending}
      actions={
        <>
          <Btn tone="soft" onClick={close}>
            再想想
          </Btn>
          <Btn tone="hot" busy={mutation.isPending} onClick={submit}>
            {sum !== null ? `开通，扣 ${formatMoney(sum)}` : '开通'}
          </Btn>
        </>
      }
    >
      <div className={css.form}>
        {plans.isPending ? (
          <Skeleton height={50} />
        ) : (
          <Select
            label="套餐"
            placeholder="选一个套餐"
            options={openable.map((p) => ({ value: p.id, label: p.name }))}
            value={planId}
            onChange={(e) => pickPlan(e.target.value)}
            error={errors.plan}
          />
        )}
        <PeriodField legend="买多久" name="reseller-price" plans={openable} plan={plan} priceId={priceId} onPick={setPriceId} discountBp={me.discount_bp} priceOf={(retail) => quotaBatchTotal(retail, me.discount_bp, me.discount_quotas, 1, me.monthly_tier)} retail error={errors.price} />
        {quota && (
          <p className={css.p} role="note">
            先用送的 {discountText(quota.discount_bp)}（还能用在零售价合计 {formatMoney(quota.remaining)} 的订阅上），上面是现在开 1 份的价；送的用完按{me.discount_bp > 0 ? ` ${discountText(me.discount_bp)}` : '零售价'}算。
          </p>
        )}
        {tier && (
          <p className={css.p} role="note">
            {tier.remaining > 0
              ? `本月再开 ${formatMoney(tier.remaining)} 原价，超出的部分按 ${discountText(tier.discount_bp)}算。`
              : `本月已过门槛，${quota ? '额度之外' : ''}按 ${discountText(tier.discount_bp)}算。`}
          </p>
        )}
        <Input label="开几份" inputMode="numeric" hint={`一次最多 ${BATCH_MAX} 份，每天最多 ${me.daily_limit} 份`} value={count} onChange={(e) => setCount(e.target.value)} error={errors.count} />
        <TextArea
          label="备注（选填）"
          hint="每行一个，按顺序对应每一份，最多 16 字"
          rows={4}
          value={labels}
          onChange={(e) => setLabels(e.target.value)}
          error={errors.labels}
        />
        <Meta size="sm">
          余额 <b>{formatMoney(me.balance)}</b> · 客户第一次用时才开始计时
        </Meta>
        {errors.form && (
          <p className={css.error} role="alert">
            {errors.form}
          </p>
        )}
      </div>
    </Sheet>
  )
}
