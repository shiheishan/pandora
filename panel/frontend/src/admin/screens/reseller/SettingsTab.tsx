import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { href } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Button, Card, Input, QueryView, Switch, useToast } from '../../../ui'
import { resellerSettingsSchema, useFailure, useInvalidateReseller, useResellerSettings, type ResellerSettings } from './queries'
import { discountText, levelBp, LEVELS_MAX, settingsBody, settingsToForm, type LevelRow, type SettingsForm } from './logic'
import css from './reseller.module.css'

export function SettingsTab() {
  const settings = useResellerSettings()
  return (
    <QueryView query={settings} rows={3} isEmpty={() => false} empty={null}>
      {(s) => <SettingsCard key={JSON.stringify(s)} saved={s} />}
    </QueryView>
  )
}

/** 等级表：一档一行「上月花满多少元 → 优惠百分之几」，旁边写出是几折（少敲一个零一眼看得出）；一档都没有 = 不分等级 */
function LevelsField({ rows, errors, onChange }: { rows: LevelRow[]; errors: Record<string, string>; onChange: (rows: LevelRow[]) => void }) {
  const set = (i: number, patch: Partial<LevelRow>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))
  return (
    <fieldset className={css.levels}>
      <legend className={css.levelsTitle}>分销等级</legend>
      <div className={css.muted}>所有分销商都按这张表：上个月开订阅花满多少，这个月整月按这一档，比他自己的折扣更优惠才用。保存后马上生效，只影响之后的开通与续费。</div>
      {rows.map((row, i) => {
        const bp = levelBp(row.discount)
        return (
          <div key={i} className={css.levelRow}>
            <Input
              label={`第 ${i + 1} 档 · 上月花满`}
              suffix="元"
              inputMode="decimal"
              value={row.spend}
              onChange={(e) => set(i, { spend: e.target.value })}
              error={errors[`levels.${i}.spend`]}
            />
            <Input
              label={`第 ${i + 1} 档 · 优惠`}
              suffix="%"
              inputMode="decimal"
              value={row.discount}
              onChange={(e) => set(i, { discount: e.target.value })}
              error={errors[`levels.${i}.discount_bp`]}
              hint={bp === null ? undefined : `即零售价${discountText(bp)}`}
            />
            <Button type="button" variant="text" size="sm" aria-label={`去掉第 ${i + 1} 档`} onClick={() => onChange(rows.filter((_, j) => j !== i))}>
              去掉
            </Button>
          </div>
        )
      })}
      {errors.levels && (
        <div className={css.levelsError} role="alert">
          {errors.levels}
        </div>
      )}
      {rows.length < LEVELS_MAX && (
        <div>
          <Button type="button" size="sm" onClick={() => onChange([...rows, { spend: '', discount: '' }])}>
            加一档
          </Button>
        </div>
      )}
    </fieldset>
  )
}

// 折扣与每日上限动钱：填完点保存（整份提交），不做改完即存
function SettingsCard({ saved }: { saved: ResellerSettings }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [form, setForm] = useState<SettingsForm>(() => settingsToForm(saved))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const built = settingsBody(form)
  const dirty = 'body' in built ? JSON.stringify(built.body) !== JSON.stringify(saved) : true

  const save = useMutation({
    mutationFn: (body: ResellerSettings) => api.post('v1/settings/reseller', resellerSettingsSchema, { body }),
    onSuccess: () => {
      toast('已保存，只影响之后的开通与续费')
      void invalidate()
    },
    onError: (e) => fail(e, setErrors),
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if ('errors' in built) return setErrors(built.errors)
    setErrors({})
    save.mutate(built.body)
  }

  const pct = 'body' in built ? built.body.discount_bp : saved.discount_bp

  return (
    <form onSubmit={submit} noValidate>
      <Card
        title="分销设置"
        flush
        footer={
          <div className={css.footer}>
            <span />
            <Button type="submit" variant="primary" size="sm" busy={save.isPending} disabled={!dirty}>
              保存设置
            </Button>
          </div>
        }
      >
        <div className={css.form}>
          <Switch
            label="开放分销中心"
            checked={form.enabled}
            onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
          />
          <div className={css.muted}>
            分销订阅要用「分销专用」订阅域名（<a href={href('/subscription/templates')}>去添加</a>）
          </div>
          <div className={css.fields}>
            <Input
              label="统一折扣"
              suffix="%"
              inputMode="decimal"
              value={form.discount}
              onChange={(e) => setForm({ ...form, discount: e.target.value })}
              error={errors.discount_bp}
              hint={`即零售价${discountText(pct)}`}
            />
            <Input
              label="每人每天最多新开"
              suffix="份"
              inputMode="numeric"
              value={form.dailyLimit}
              onChange={(e) => setForm({ ...form, dailyLimit: e.target.value })}
              error={errors.daily_limit}
            />
            <Input
              label="兑换码前缀"
              maxLength={8}
              value={form.prefix}
              onChange={(e) => setForm({ ...form, prefix: e.target.value })}
              error={errors.gift_card_prefix}
              hint="只是显示，可留空"
            />
          </div>
          <LevelsField
            rows={form.levels}
            errors={errors}
            onChange={(levels) => {
              setForm({ ...form, levels })
              // 行号会变：等级表的报错整组收掉，别的字段的留着
              setErrors(Object.fromEntries(Object.entries(errors).filter(([k]) => !k.startsWith('levels'))))
            }}
          />
        </div>
      </Card>
    </form>
  )
}
