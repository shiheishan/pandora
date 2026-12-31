import { useState } from 'react'
import { navigate } from '../core/router'
import { useNow } from '../core/useNow'
import { Btn, Sheet } from './kit'
import { markOfferSeen, offerLeft, offerRule, offerValue, readSeenOffers, unseenOffer, useCouponOffers } from './screens/common/coupon-offers'

/**
 * 弹券：有一张没弹过的展示券时弹一次（记在本机），关掉或点了「立即使用」都算弹过；之后它只在选购页顶部。
 * 「立即使用」去选购页并把券带在地址上（?coupon=），选哪个套餐，确认页都已填好。
 * 外框在订单页、确认页不挂它（正在付钱时不打断）。没有展示券（含发布开关关着）时什么都不画。
 */
export function CouponPopup() {
  const offers = useCouponOffers()
  const now = useNow()
  const [seen, setSeen] = useState(readSeenOffers)
  const offer = unseenOffer(offers.data ?? [], seen)
  if (!offer) return null

  const close = () => setSeen(markOfferSeen(seen, offer.code))
  const left = offerLeft(offer.valid_until, now)
  return (
    <Sheet
      open
      onClose={close}
      title="送你一张优惠券"
      actions={
        <>
          <Btn tone="soft" onClick={close}>
            以后再说
          </Btn>
          <Btn
            onClick={() => {
              close()
              navigate('/plans', { query: { coupon: offer.code } })
            }}
          >
            立即使用
          </Btn>
        </>
      }
    >
      <div data-slot="coupon-popup" className="flex flex-col items-center gap-1 rounded-2xl border border-dashed border-brand-line bg-brand-soft px-6 py-7 text-center">
        <b className="text-figure-lg text-brand-ink">{offerValue(offer)}</b>
        <span className="text-body font-semibold">{offer.name}</span>
        <span className="text-label text-muted-foreground">
          {offerRule(offer)}
          {left && ` · ${left}`}
        </span>
      </div>
    </Sheet>
  )
}
