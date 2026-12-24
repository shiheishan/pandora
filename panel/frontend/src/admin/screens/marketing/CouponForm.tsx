import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { isApiError } from '../../../core/api-error'
import { useApi } from '../../../shell/runtime'
import { Button, Checkbox, Input, Modal, Segmented } from '../../../ui'
import { Fold } from '../../kit'
import {
  COUPON_BATCH_MAX,
  buildCouponRequest,
  couponLimitSummary,
  emptyCouponForm,
  hasLimitError,
  keepErrors,
  percentHint,
  randomCouponCode,
  unshownCouponErrors,
  type CouponForm as Form,
  type FieldErrors,
} from './logic'
import local from './Coupons.module.css'
import css from './marketing.module.css'
import { useFailure, useIntentKey, useInvalidateMarketing } from './queries'
import { couponBatchCreated, couponCreated, type Plan } from './schemas'

export interface BatchResult {
  name: string
  count: number
  codes: string[]
}

export function CouponFormModal({
  open,
  plans,
  onClose,
  onCreated,
}: {
  open: 'one' | 'batch' | null
  /** undefined = 套餐目录还没取到（加载中或失败），此时只能创建全部套餐的券 */
  plans: readonly Plan[] | undefined
  onClose: () => void
  onCreated: (result: { code: string } | BatchResult) => void
}) {
  const [submitting, setSubmitting] = useState(false)
  return (
    <Modal
      open={open !== null}
      onClose={onClose}
      size={520}
      divided
      dismissible={!submitting}
      title={open === 'batch' ? '批量生成优惠券' : '新建优惠券'}
      actions={
        open !== null ? (
          <>
            <Button size="dialog" onClick={onClose} disabled={submitting}>
              取消
            </Button>
            <Button size="dialog" variant="primary" type="submit" form="coupon-form-modal" busy={submitting}>
              {open === 'batch' ? '生成' : '创建'}
            </Button>
          </>
        ) : undefined
      }
    >
      {open !== null && (
        <CouponFormInner
          key={open}
          open={open}
          plans={plans}
          onClose={onClose}
          onCreated={onCreated}
          onSubmittingChange={setSubmitting}
        />
      )}
    </Modal>
  )
}

function CouponFormInner({
  open,
  plans,
  onCreated,
  onSubmittingChange,
}: {
  open: 'one' | 'batch'
  plans: readonly Plan[] | undefined
  onClose: () => void
  onCreated: (result: { code: string } | BatchResult) => void
  onSubmittingChange: (busy: boolean) => void
}) {
  const batch = open === 'batch'
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateMarketing()
  const intent = useIntentKey()

  const [form, setForm] = useState<Form>(() => emptyCouponForm(batch))
  const [errors, setErrors] = useState<FieldErrors>({})
  const [limits, setLimits] = useState(false)
  // 收起的字段有错就展开并留着：改字段会清掉它的错误，只跟着 errors 展开的话会当场收起
  const showErrors = (next: FieldErrors) => {
    setErrors(next)
    if (hasLimitError(next, batch)) setLimits(true)
  }
  const set = <K extends keyof Form>(key: K, value: Form[K]) => {
    setForm((f) => ({ ...f, [key]: value }))
    const built = buildCouponRequest({ ...form, [key]: value }, batch)
    setErrors((shown) => (built.ok ? {} : keepErrors(shown, built.errors)))
  }

  const submit = useMutation({
    mutationFn: async (body: Record<string, unknown>) => {
      onSubmittingChange(true)
      return batch
        ? api.post('v1/coupons/batch', couponBatchCreated, { body, idempotencyKey: intent.keyFor(body) })
        : api.post('v1/coupons', couponCreated, { body })
    },
    onSettled: () => {
      onSubmittingChange(false)
    },
    onSuccess: (result) => {
      intent.reset()
      void invalidate()
      onCreated(result)
    },
    onError: (error) => {
      // 409「这个优惠码已经存在（可能是已删除的券），换一个」落在码输入框下，而不是一闪而过的 Toast
      if (!batch && isApiError(error, 'conflict')) return setErrors({ code: error.message })
      fail(error, { fields: showErrors, intent })
    },
  })

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    const built = buildCouponRequest(form, batch)
    if (!built.ok) return showErrors(built.errors)
    setErrors({})
    submit.mutate(built.body)
  }

  const activePlans = plans?.filter((p) => p.status !== 'archived') ?? []
  const togglePlan = (id: string, on: boolean) =>
    set('planIds', on ? [...form.planIds, id] : form.planIds.filter((x) => x !== id))

  const formId = 'coupon-form-modal'

  return (
    <>
      <form id={formId} className={css.stack} onSubmit={onSubmit} noValidate>
        {unshownCouponErrors(errors).map((msg) => (
          <div key={msg} role="alert" className={local.formError}>
            {msg}
          </div>
        ))}
        {batch ? (
          <>
            <Input
              label="活动名称"
              value={form.name}
              onChange={(e) => set('name', e.target.value)}
              error={errors.name}
              placeholder="如「KOL 渠道 10 月」，靠它找回这一批"
              data-autofocus=""
            />
            <div className={css.formGrid}>
              <Input
                label="数量"
                suffix="张"
                inputMode="numeric"
                value={form.count}
                onChange={(e) => set('count', e.target.value)}
                error={errors.count}
                placeholder={`1–${COUPON_BATCH_MAX}`}
              />
              <Input
                label="码前缀（可选）"
                mono
                value={form.prefix}
                onChange={(e) => set('prefix', e.target.value.toUpperCase())}
                error={errors.prefix}
                placeholder="如 VIP"
                maxLength={8}
              />
            </div>
          </>
        ) : (
          <div className={local.codeField}>
            <Input
              label="优惠码"
              mono
              autoComplete="off"
              value={form.code}
              onChange={(e) => set('code', e.target.value.toUpperCase())}
              error={errors.code}
              placeholder="如 AUTUMN26"
              data-autofocus=""
            />
            <button type="button" className={local.generate} onClick={() => set('code', randomCouponCode())}>
              随机生成
            </button>
          </div>
        )}

        <div className={local.fieldCol}>
          <Segmented<'percent' | 'fixed'>
            label="优惠方式"
            size="sm"
            value={form.kind}
            onChange={(val) => set('kind', val)}
            options={[
              { value: 'percent', label: '按比例减' },
              { value: 'fixed', label: '减固定金额' },
            ]}
          />
        </div>
        <div className={css.formGrid}>
          <Input
            label={form.kind === 'percent' ? '减多少' : '立减金额'}
            suffix={form.kind === 'percent' ? '%' : '元'}
            inputMode="decimal"
            value={form.value}
            onChange={(e) => set('value', e.target.value)}
            error={errors.discount_value}
            hint={form.kind === 'percent' ? percentHint(form.value) : '从订单金额里直接减'}
          />
          <Input
            label="结束时间（可选）"
            type="datetime-local"
            value={form.validUntil}
            onChange={(e) => set('validUntil', e.target.value)}
            error={errors.valid_until}
            hint="留空为长期有效"
          />
        </div>

        <Fold title="使用限制" hint={couponLimitSummary(form, plans)} open={limits} onToggle={setLimits}>
          <div className={css.formGrid}>
            <Input
              label="每人限用"
              suffix="次"
              inputMode="numeric"
              value={form.perUser}
              onChange={(e) => set('perUser', e.target.value)}
              error={errors.max_redemptions_per_user}
            />
            <Input
              label="每码总次数"
              suffix="次"
              inputMode="numeric"
              value={form.maxRedemptions}
              onChange={(e) => set('maxRedemptions', e.target.value)}
              error={errors.max_redemptions}
              placeholder="不限"
            />
            <Input
              label="订单满多少可用"
              suffix="元"
              inputMode="decimal"
              value={form.minOrder}
              onChange={(e) => set('minOrder', e.target.value)}
              error={errors.min_order_amount}
              placeholder="无门槛"
            />
            {/* 减固定金额时这一格用不上：灰掉而不是拿走，后面几格才不会换位置 */}
            <Input
              label="最多减"
              suffix="元"
              inputMode="decimal"
              value={form.kind === 'percent' ? form.maxDiscount : ''}
              onChange={(e) => set('maxDiscount', e.target.value)}
              error={errors.max_discount}
              placeholder={form.kind === 'percent' ? '不封顶' : '按比例减时才用'}
              disabled={form.kind !== 'percent'}
            />
            <Input
              label="开始时间"
              type="datetime-local"
              value={form.validFrom}
              onChange={(e) => set('validFrom', e.target.value)}
              error={errors.valid_from}
              hint="留空为立即生效"
            />
            {!batch && (
              <Input label="名称" value={form.name} onChange={(e) => set('name', e.target.value)} error={errors.name} placeholder="默认同优惠码" />
            )}
          </div>
          <div>
            <div className={css.groupLabel}>适用套餐（不选即全部）</div>
            {plans === undefined ? (
              <div className={local.faint}>读不到套餐目录，只能创建适用全部套餐的券。</div>
            ) : (
              <div className={local.plansGrid}>
                {activePlans.map((p) => (
                  <Checkbox key={p.id} label={p.name} checked={form.planIds.includes(p.id)} onChange={(e) => togglePlan(p.id, e.target.checked)} />
                ))}
                {activePlans.length === 0 && <span className={local.faint}>还没有在售套餐。</span>}
              </div>
            )}
            {/* 后端拒绝套餐（有套餐已不存在、超过 200 个）时原因落在勾选区下面 */}
            {errors.applicable_plan_ids && (
              <div role="alert" className={local.formError}>
                {errors.applicable_plan_ids}
              </div>
            )}
          </div>
        </Fold>
      </form>
    </>
  )
}
