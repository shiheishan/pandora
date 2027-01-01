import { useState, type ReactNode } from 'react'
import { PlusSignIcon } from '@hugeicons-pro/core-stroke-rounded'
import { Button, Input, Reveal, Switch } from '../../../ui'
import css from './Detail.module.css'
import { hiddenTiers, type OnceForm, type ResetForm } from './form'
import { tierHint, TIERS, type Fields, type TierKey } from './logic'

// 新建与编辑共用的几块：分节、周期价、一次性价格、付费重置。两处长得一样，改一处两处都变

/** 表单的一节：标题比字段名大一级，节与节之间一条线，长表单往下扫时找得到地方 */
export function Section({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <section data-slot="plan-section" className="flex min-w-0 flex-col gap-4 border-t border-border pt-6">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <h2 className="text-heading">{title}</h2>
        {hint && <span className="text-label text-muted-foreground">{hint}</span>}
      </div>
      {children}
    </section>
  )
}

/** 订阅套餐的周期价：先露月、季、年和已经有价的，其余点按钮加出来；reprice 是改价时给老用户的说明（编辑已有套餐时传） */
export function TierSection({ tiers, errors, onChange, reprice = '' }: { tiers: Record<TierKey, string>; errors: Fields; onChange: (key: TierKey, value: string) => void; reprice?: string }) {
  // 加出来或改过的留着：清空金额时那一格不能当场消失
  const [opened, setOpened] = useState<readonly TierKey[]>([])
  const [added, setAdded] = useState<TierKey | null>(null)
  // 点按钮加出来的排在最后，已经在看的几格不换位置；下次打开再按时长排
  const [appended, setAppended] = useState<readonly TierKey[]>([])
  const hidden = hiddenTiers(tiers, opened)
  const shown = [...TIERS.filter((t) => !hidden.includes(t) && !appended.includes(t.key)), ...appended.flatMap((k) => TIERS.filter((t) => t.key === k))]
  const open = (key: TierKey) => setOpened((o) => (o.includes(key) ? o : [...o, key]))
  return (
    <Section title="价格" hint={reprice ? `留空的周期不卖；${reprice}` : '留空的周期不卖'}>
      <div className={css.grid3}>
        {shown.map((t) => (
          <Input
            key={t.key}
            label={t.label}
            suffix="元"
            placeholder="不卖"
            inputMode="decimal"
            autoFocus={added === t.key}
            value={tiers[t.key]}
            // 空着也占一行：填到一半冒出「折合每月」时，下面的内容不往下掉
            hint={tierHint(tiers[t.key], t.key, tiers['month:1']) || '\u00a0'}
            error={errors[`tier.${t.key}`]}
            onChange={(e) => {
              open(t.key)
              onChange(t.key, e.target.value)
            }}
          />
        ))}
      </div>
      {hidden.length > 0 && (
        <div className={css.addRow}>
          <span className={css.mutedSmall}>添加周期</span>
          {hidden.map((t) => (
            <Button
              key={t.key}
              size="sm"
              icon={PlusSignIcon}
              onClick={() => {
                open(t.key)
                setAdded(t.key)
                setAppended((a) => [...a, t.key])
              }}
            >
              {t.label}
            </Button>
          ))}
        </div>
      )}
    </Section>
  )
}

/** 一次性套餐：一个价加有效天数 */
export function OnceSection({ value, errors, onChange }: { value: OnceForm; errors: Fields; onChange: (next: OnceForm) => void }) {
  return (
    <Section title="价格与有效期">
      <div className={css.grid2}>
        <Input label="价格" suffix="元" inputMode="decimal" value={value.amount} error={errors.unit_amount} onChange={(e) => onChange({ ...value, amount: e.target.value })} />
        <Input label="有效期" suffix="天" placeholder="留空为永久" inputMode="numeric" value={value.days} error={errors.validity_days} onChange={(e) => onChange({ ...value, days: e.target.value })} />
      </div>
    </Section>
  )
}

/** 付费重置：开关，打开才出价格与次数 */
export function ResetFields({ value, limitLabel, errors, onChange }: { value: ResetForm; limitLabel: string; errors: Fields; onChange: (next: ResetForm) => void }) {
  return (
    <div>
      <Switch label="允许用户付费重置流量" checked={value.on} onChange={(e) => onChange({ ...value, on: e.target.checked })} />
      <Reveal open={value.on} className={css.revealed}>
        <div className={css.grid2}>
          <Input label="每次价格" suffix="元" inputMode="decimal" value={value.price} error={errors['reset.price']} onChange={(e) => onChange({ ...value, price: e.target.value })} />
          <Input label={limitLabel} placeholder="留空为不限" inputMode="numeric" value={value.limit} error={errors['reset.limit']} onChange={(e) => onChange({ ...value, limit: e.target.value })} />
        </div>
      </Reveal>
    </div>
  )
}
