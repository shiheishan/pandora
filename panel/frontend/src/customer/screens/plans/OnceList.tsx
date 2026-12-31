import { headlinePrice, validityText, type Plan } from '../common/catalog'
import { withCoupon } from '../common/coupon-offers'
import type { Holdings } from '../common/holdings'
import { OfferAction, OfferGrid } from '../common/OfferCard'
import { PlanCard } from '../common/PlanCard'
import { useSiteTimeZone } from '../../queries'
import { cardBadge, planCardView } from './labels'

/** 一次性套餐：与按时间同一种卡，价格下写有效期 */
export function OnceList({ plans, h, couponFor }: { plans: readonly Plan[]; h: Holdings; couponFor: (planId: string) => string | null }) {
  const timeZone = useSiteTimeZone()
  return (
    <OfferGrid>
      {plans.map((plan) => {
        const v = planCardView(plan, h.held, h.naming, undefined, undefined, timeZone)
        const price = headlinePrice(plan)
        return (
          <PlanCard
            key={plan.id}
            plan={plan}
            badge={cardBadge(v.tag)}
            current={v.current}
            pricing={{ amount: price?.unit_amount ?? null, unit: '/ 一次', alt: validityText(price?.validity_days ?? null) }}
            factsSkip={['validity']}
            action={
              <OfferAction href={withCoupon(v.href, couponFor(plan.id))} primary={v.primary} id={`btn-plan-${plan.id}`} aria-label={`${v.label}${plan.name}`}>
                {v.label}
              </OfferAction>
            }
            note={v.note}
          />
        )
      })}
    </OfferGrid>
  )
}
