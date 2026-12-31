// 「买多久」：开订阅与生成兑换码共用。还没选套餐时先把这几格的位置占好，选完弹层不再长高一截

import { formatMoney } from '../../../core/format'
import { cn } from '@/lib/utils'
import { Num } from '../../kit'
import type { Plan } from '../common/catalog'
import { periodLabel } from '../common/purchase'
import { resellerUnitPrice } from './logic'
import css from './Reseller.module.css'
import pick from './OpenSheets.module.css'

export function PeriodField({ legend, name, plans, plan, priceId, onPick, discountBp, priceOf, retail = false, error }: {
  legend: string
  name: string
  /** 能选的全部套餐：没选时按档位最多的那个占位 */
  plans: readonly Plan[]
  plan: Plan | undefined
  priceId: string
  onPick: (id: string) => void
  discountBp: number
  /** 现在开 1 份实际扣多少（分）：有先用的折扣额度时卡片写它，和按钮上要扣的钱对得上；不给就按 discountBp 算 */
  priceOf?: (retail: number) => number
  /** 打了折时划掉写零售价 */
  retail?: boolean
  error?: string
}) {
  const most = plans.reduce<Plan | undefined>((m, p) => (m && m.prices.length >= p.prices.length ? m : p), undefined)
  const shown = plan ?? most
  if (!shown) return null
  return (
    // 原生单选：方向键换档、读屏都现成；外观照确认页的「买多久」小块
    <fieldset className={pick.period} disabled={!plan} aria-hidden={!plan || undefined}>
      <legend>{legend}</legend>
      <div key={plan?.id ?? ''} className={cn(pick.tiers, plan ? 'animate-enter' : pick.blank)}>
        {shown.prices.map((pr) => {
          const now = priceOf ? priceOf(pr.unit_amount) : resellerUnitPrice(pr.unit_amount, discountBp)
          return (
            <label key={pr.id} className={pick.tier}>
              <input type="radio" name={name} checked={priceId === pr.id} onChange={() => onPick(pr.id)} />
              <b>{periodLabel(pr.billing_interval, pr.interval_count)}</b>
              <Num>{formatMoney(now)}</Num>
              {retail && now < pr.unit_amount && <s>{formatMoney(pr.unit_amount)}</s>}
            </label>
          )
        })}
      </div>
      {error && (
        <p className={css.error} role="alert">
          {error}
        </p>
      )}
    </fieldset>
  )
}
