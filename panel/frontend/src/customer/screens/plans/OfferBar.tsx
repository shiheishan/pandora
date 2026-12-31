import { useNow } from '../../../core/useNow'
import { cn } from '@/lib/utils'
import { Icon } from '../../kit'
import { offerLeft, offerRule, offerValue, type CouponOffer } from '../common/coupon-offers'

const ACTION = 'flex-none cursor-pointer rounded-lg px-3 py-1.5 text-label font-semibold outline-none focus-visible:ring-3 focus-visible:ring-ring/50'

/**
 * 选购页顶部的券：每张一行，写券面、条件和倒计时。点「使用」把券带在地址上（?coupon=），
 * 之后卡片上的按钮都带着它进确认页；再点「不用了」拿掉。选没选只多一个「已选用」标签，条件那几行不换字，
 * 行高不变，下面的卡片不挪位。
 */
export function OfferBar({ offers, picked, onPick }: { offers: readonly CouponOffer[]; picked: string | null; onPick: (code: string | null) => void }) {
  const now = useNow(30_000)
  if (offers.length === 0) return null
  return (
    <ul data-slot="plans-offers" aria-label="优惠券" className="mb-6 flex flex-col gap-2">
      {offers.map((o) => {
        const on = o.code === picked
        const left = offerLeft(o.valid_until, now)
        return (
          <li
            key={o.code}
            className={cn('flex min-h-14 items-center gap-3 rounded-2xl border px-4 py-2.5 transition-colors', on ? 'border-brand-line bg-brand-soft' : 'border-border bg-card')}
          >
            <span className="grid size-9 flex-none place-items-center rounded-full bg-brand/10 text-brand">
              <Icon name="gift" size={18} />
            </span>
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-2">
                <b className="flex-none text-body font-semibold">{offerValue(o)}</b>
                <span className="truncate text-muted-foreground">{o.name}</span>
                {on && <span className="flex-none rounded-full bg-brand/10 px-2 py-0.5 text-xs font-medium text-brand">已选用</span>}
              </span>
              <span className="flex flex-col text-label text-muted-foreground sm:flex-row sm:gap-2">
                <span>{offerRule(o)}</span>
                {left && <span className="whitespace-nowrap text-warn">{left}</span>}
              </span>
            </span>
            {on ? (
              <button type="button" className={cn(ACTION, 'text-muted-foreground hover:bg-foreground/[0.06]')} onClick={() => onPick(null)} aria-label={`不用${o.name}了`}>
                不用了
              </button>
            ) : (
              <button type="button" className={cn(ACTION, 'bg-primary text-primary-foreground')} onClick={() => onPick(o.code)} aria-label={`使用${o.name}`}>
                使用
              </button>
            )}
          </li>
        )
      })}
    </ul>
  )
}
