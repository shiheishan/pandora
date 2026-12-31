import type { ResellerMe } from '../../queries'
import { markSeen, readSeen } from '../common/seen'
import { discountText } from './logic'

// 分销权益弹窗（customer/ResellerPerkPopup.tsx）的判断与文字。
// 权益由后台发、下单时自动用，分销商不用领；弹窗只管让他知道有这回事：名下出现一笔这台设备没弹过的折扣额度时弹一次。

type Perks = Pick<ResellerMe, 'enabled' | 'status' | 'discount_bp' | 'discount_quotas'>
type Quota = ResellerMe['discount_quotas'][number]

/**
 * 该弹的额度：有一笔没弹过，就给出生效中的全部（先用的在前，弹窗写第一笔、其余只报笔数）；否则 null。
 * 资格暂停或站点停了分销时不弹（用不上，开了再弹）。接口只给生效中、有剩余、比平时更优惠的，这里不再筛。
 */
export function perkNews(me: Perks | undefined, seen: readonly string[]): readonly Quota[] | null {
  if (!me || !me.enabled || me.status !== 'active') return null
  return me.discount_quotas.some((q) => !seen.includes(q.id)) ? me.discount_quotas : null
}

/** 额度怎么用的那句话：哪些单先按它算、用完回到什么价 */
export function perkRule(quotaBp: number, normalBp: number): string {
  const after = normalBp > 0 ? `回到平时的 ${discountText(normalBp)}` : '按零售价算'
  return `已经生效，不用领取。开订阅、续费、兑换码和分站的单都先按 ${discountText(quotaBp)}算，用完或到期后${after}。`
}

const SEEN_KEY = 'pandora-customer-seen-perks'

export const readSeenPerks = () => readSeen(SEEN_KEY)

/** 记下这几笔额度弹过了，返回新的名单 */
export const markPerksSeen = (seen: readonly string[], quotas: readonly Pick<Quota, 'id'>[]) =>
  markSeen(
    SEEN_KEY,
    seen,
    quotas.map((q) => q.id),
  )
