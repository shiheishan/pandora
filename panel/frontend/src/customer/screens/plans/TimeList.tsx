import type { PeriodKey, Plan } from '../common/catalog'
import { withCoupon } from '../common/coupon-offers'
import type { Holdings } from '../common/holdings'
import { OfferAction, OfferGrid } from '../common/OfferCard'
import { PlanCard } from '../common/PlanCard'
import { useSiteTimeZone } from '../../queries'
import { cardBadge, cardPrice, planCardView } from './labels'

/**
 * 按时间的套餐。卡上的价随付款时长分段（period）换档，按钮带 &price=<这一档>，确认页据此预选买多久。
 * couponFor 给出这个套餐要带的券码（选购页顶部选用的展示券），按钮再带上 &coupon=。
 */
export function TimeList({
  plans,
  h,
  period,
  couponFor,
}: {
  plans: readonly Plan[]
  h: Holdings
  period: PeriodKey | null
  couponFor: (planId: string) => string | null
}) {
  const timeZone = useSiteTimeZone()
  return (
    <OfferGrid>
      {plans.map((plan) => {
        const cp = cardPrice(plan, period)
        const v = planCardView(plan, h.held, h.naming, undefined, cp.price, timeZone)
        return (
          <PlanCard
            key={plan.id}
            plan={v.shown}
            badge={cardBadge(v.tag)}
            current={v.current}
            pricing={{ amount: cp.price?.unit_amount ?? null, unit: cp.unit, alt: cp.perMonth, save: cp.save }}
            factsNote={v.nextUsage}
            action={
              <OfferAction href={withCoupon(v.href, couponFor(plan.id))} primary={v.primary} id={`btn-plan-${plan.id}`} aria-label={`${v.cta}${plan.name}`}>
                {v.cta}
              </OfferAction>
            }
            note={v.note}
          />
        )
      })}
    </OfferGrid>
  )
}
