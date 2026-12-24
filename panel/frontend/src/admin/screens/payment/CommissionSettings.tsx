import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { WITHDRAW_METHODS, isUSDTMethod, withdrawMethodLabel } from '../../../core/withdraw-methods'
import { useApi } from '../../../shell/runtime'
import { useAutoSave } from '../../kit'
import { Button, Card, Checkbox, Input, Reveal, Segmented, Switch, useToast } from '../../../ui'
import { CommissionOverrides } from './CommissionOverrides'
import {
  buildSettingsConfig,
  commissionToggleBuild,
  levelsSum,
  settingsToForm,
  type SettingsForm,
} from './levels-model'
import local from './CommissionSettings.module.css'
import { keepErrors, type FieldErrors } from '../marketing/logic'
import css from '../marketing/marketing.module.css'
import { useFailure, useInvalidateMarketing } from '../marketing/queries'
import { okResponse, type CommissionOverview } from '../marketing/schemas'

const SCOPE_ITEMS = [
  { value: 'first_order' as const, label: '仅首单' },
  { value: 'every_order' as const, label: '每笔订单' },
]

export function CommissionSettings({ overview }: { overview: CommissionOverview }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateMarketing()

  const [manual, setForm] = useState<SettingsForm>(() => settingsToForm(overview))
  const [manualErrors, setErrors] = useState<FieldErrors>({})

  // 三级分销、开放提现两个开关选中即存（只发改了的开关）；比例、金额、方式仍用「保存设置」，发整份规则，所以和开关不同时存
  const auto = useAutoSave({
    saved: () => settingsToForm(overview),
    build: commissionToggleBuild,
    send: async (body: Record<string, unknown>) => {
      await api.post('v1/commission/config', okResponse, { body })
      await invalidate()
    },
    fail,
  })
  const form: SettingsForm = { ...manual, distributionOn: auto.form.distributionOn, withdrawOn: auto.form.withdrawOn }
  const errors: FieldErrors = { ...manualErrors, ...auto.errors }

  const edit = (patch: Partial<SettingsForm>) => {
    setForm((f) => ({ ...f, ...patch }))
    const built = buildSettingsConfig({ ...form, ...patch })
    setErrors((shown) => (built.ok ? {} : keepErrors(shown, built.errors)))
  }

  // 关掉开关，下面的输入就收起来：没保存的改动一起还原，免得看不见的错误挡住保存
  const distribution = auto.toggle('distributionOn')
  const withdraw = auto.toggle('withdrawOn')
  const onDistribution: typeof distribution.onChange = (e) => {
    const { l1, l2, l3 } = settingsToForm(overview)
    if (!e.target.checked) setForm((f) => ({ ...f, l1, l2, l3 }))
    distribution.onChange(e)
  }
  const onWithdraw: typeof withdraw.onChange = (e) => {
    const { minWithdraw, methods } = settingsToForm(overview)
    if (!e.target.checked) setForm((f) => ({ ...f, minWithdraw, methods }))
    withdraw.onChange(e)
  }

  const save = useMutation({
    mutationFn: (body: object) => api.post('v1/commission/config', okResponse, { body }),
    onSuccess: () => {
      toast('佣金设置已保存')
      void invalidate()
    },
    onError: (error) => fail(error, setErrors),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const built = buildSettingsConfig(form)
    if (!built.ok) return setErrors(built.errors)
    setErrors({})
    save.mutate(built.body)
  }

  const toggleMethod = (method: string) => {
    edit({ methods: form.methods.includes(method) ? form.methods.filter((m) => m !== method) : [...form.methods, method] })
  }

  const sum = levelsSum(form)
  const hasUSDT = form.methods.some(isUSDTMethod)

  const cardFooter = (
    <div className={local.sbar}>
      <span className={css.faint}>只影响之后产生的佣金</span>
      <span className={local.spacer} />
      <Button
        type="submit"
        form="commission-settings-form"
        variant="primary"
        size="sm"
        busy={save.isPending}
        disabled={auto.isBusy('distributionOn') || auto.isBusy('withdrawOn')}
      >
        保存设置
      </Button>
    </div>
  )

  return (
    <div>
      <form id="commission-settings-form" data-focus="commission" onSubmit={submit} noValidate>
        <Card title="返佣规则" footer={cardFooter} flush>
          {/* 段 1：返佣规则内容 */}
          <div className={local.cbody}>
            <div className={local.fg}>
              <Input
                label="返佣比例" suffix="%"
                inputMode="numeric"
                value={form.rate}
                onChange={(e) => edit({ rate: e.target.value })}
                error={errors.rate_percent}
                hint="0 到 50"
              />
              <Input
                label="结算冻结期" suffix="天"
                inputMode="numeric"
                value={form.freezeDays}
                onChange={(e) => edit({ freezeDays: e.target.value })}
                error={errors.freeze_days}
              />
              <div className={local.fl}>
                <span>计佣范围</span>
                <Segmented label="计佣范围" options={SCOPE_ITEMS} value={form.scope} onChange={(scope) => edit({ scope })} />
              </div>
            </div>
          </div>

          {/* 段 2：三级分销 */}
          <div className={local.bhBt}>
            <h3 className={local.bhTitle}>三级分销</h3>
            <span className={local.spacer} />
            <span className={css.faint} role="status">{auto.statusOf('distributionOn')}</span>
            <Switch aria-label="三级分销" {...distribution} disabled={distribution.disabled || save.isPending} onChange={onDistribution} />
          </div>
          <Reveal open={form.distributionOn}><div className={local.cbody}>
            <div className={local.fg}>
              <Input
                label="第一级" suffix="%"
                inputMode="numeric"
                value={form.l1}
                onChange={(e) => edit({ l1: e.target.value })}
                error={errors.distribution_l1}
              />
              <Input
                label="第二级" suffix="%"
                inputMode="numeric"
                value={form.l2}
                onChange={(e) => edit({ l2: e.target.value })}
                error={errors.distribution_l2}
              />
              <Input
                label="第三级" suffix="%"
                inputMode="numeric"
                value={form.l3}
                onChange={(e) => edit({ l3: e.target.value })}
                error={errors.distribution_l3}
              />
            </div>
            <small className={local.hint}>合计 {sum}%（不超过 100）</small>
          </div></Reveal>

          {/* 段 3：开放提现 */}
          <div className={local.bhBt}>
            <h3 className={local.bhTitle}>开放提现</h3>
            <span className={local.bhSub}>关闭后佣金解冻即自动转入余额</span>
            <span className={local.spacer} />
            <span className={css.faint} role="status">{auto.statusOf('withdrawOn')}</span>
            <Switch aria-label="开放提现" {...withdraw} disabled={withdraw.disabled || save.isPending} onChange={onWithdraw} />
          </div>
          <Reveal open={form.withdrawOn}><div className={local.cbody}>
            <div className={local.fgSingle}>
              <Input
                label="最低提现（¥）"
                inputMode="decimal"
                value={form.minWithdraw}
                onChange={(e) => edit({ minWithdraw: e.target.value })}
                error={errors.min_withdraw}
              />
            </div>
            <div className={local.methodsWrap}>
              <div className={css.groupLabel}>提现方式</div>
              <div className={local.chks}>
                {WITHDRAW_METHODS.map((method) => (
                  <Checkbox
                    key={method}
                    label={withdrawMethodLabel(method)}
                    checked={form.methods.includes(method)}
                    onChange={() => toggleMethod(method)}
                  />
                ))}
              </div>
              {errors.withdraw_methods && <div className={css.error}>{errors.withdraw_methods}</div>}
              {hasUSDT && (
                <div className={local.hint}>
                  USDT 只记录打款，面板不发起链上转账
                </div>
              )}
            </div>
          </div></Reveal>
        </Card>
      </form>

      {/* 单独佣金设置 */}
      <CommissionOverrides />
    </div>
  )
}
