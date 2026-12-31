import { formatDate, formatMoney } from '../../../core/format'
import type { ResellerMe } from '../../queries'
import { markSeen, readSeen } from '../common/seen'
import { discountText, resellerUnitPrice } from './logic'

// 分销权益弹窗（customer/ResellerPerkPopup.tsx）的判断与文字。
// 权益由后台发或配、下单时自动用，分销商不用领；弹窗只管让他知道有这回事：
// 站点配了等级表时每个月说一次这个月几折；名下出现这台设备没弹过的折扣额度或每月阶梯时弹一次。

type Perks = Pick<ResellerMe, 'enabled' | 'status' | 'discount_bp' | 'discount_quotas' | 'monthly_tier' | 'level'>
type Quota = ResellerMe['discount_quotas'][number]
type Tier = NonNullable<ResellerMe['monthly_tier']>
type Level = NonNullable<ResellerMe['level']>

export interface PerkNews {
  /**
   * 弹窗主要说哪样：站点配了等级表就说这个月几折（额度跟在后面一句）；
   * 没有等级表时，有没弹过的额度就说额度（阶梯跟在后面一句），只有阶梯是新的就说阶梯
   */
  lead: 'level' | 'quota' | 'tier'
  /** 生效中的额度，先用的在前（弹窗写第一笔、其余只报笔数） */
  quotas: readonly Quota[]
  tier: Tier | null
  level: Level | null
  /** 关掉时记成弹过的记号：这次看到的全部 */
  ids: string[]
}

/** 阶梯的记号：门槛或折扣改了算新的一档，再弹一次；每月进度清零不算 */
const tierId = (t: Pick<Tier, 'threshold' | 'discount_bp'>) => `tier:${t.threshold}:${t.discount_bp}`

/** 等级的记号：每个月说一次这个月几折；月中折扣变了（销毁退回让上个月花的变少）再说一次 */
const levelId = (l: Pick<Level, 'resets_at'>, bp: number) => `level:${l.resets_at}:${bp}`

/**
 * 该弹什么：这个月的折扣、额度或阶梯里有一样没弹过就弹，否则 null。
 * 资格暂停或站点停了分销时不弹（用不上，开了再弹）。接口只给生效中、比平时更优惠的，这里不再筛。
 */
export function perkNews(me: Perks | undefined, seen: readonly string[]): PerkNews | null {
  if (!me || !me.enabled || me.status !== 'active') return null
  const fresh = (id: string) => !seen.includes(id)
  const quotaIds = me.discount_quotas.map((q) => q.id)
  const tierIds = me.monthly_tier ? [tierId(me.monthly_tier)] : []
  const levelIds = me.level ? [levelId(me.level, me.discount_bp)] : []
  const all = { quotas: me.discount_quotas, tier: me.monthly_tier, level: me.level, ids: [...quotaIds, ...tierIds, ...levelIds] }
  if (me.level && [...levelIds, ...quotaIds].some(fresh)) return { lead: 'level', ...all }
  if (quotaIds.some(fresh)) return { lead: 'quota', ...all }
  if (tierIds.some(fresh)) return { lead: 'tier', ...all }
  return null
}

/** 把「几折」换成一眼能核对的钱：零售价 ¥100 的订阅付多少 */
export function discountExample(bp: number): string {
  return `零售价 ${formatMoney(10_000)} 的订阅付 ${formatMoney(resellerUnitPrice(10_000, bp))}`
}

/** 送的那笔折扣是多少订阅、哪天前用完（总览「另送」一行同一个说法；不写「原价」「额度」） */
export function giftText(q: Pick<Quota, 'remaining' | 'expires_at'>, timeZone?: string): string {
  return `还能用在零售价合计 ${formatMoney(q.remaining)} 的订阅上，${formatDate(q.expires_at, timeZone)} 前用完`
}

const normalText = (normalBp: number) => (normalBp > 0 ? `平时的 ${discountText(normalBp)}` : '零售价')

/** 额度怎么用的那句话：哪些单先按它算、用完回到什么价 */
export function perkRule(quotaBp: number, normalBp: number): string {
  return `已经生效，不用领取。开订阅、续费、兑换码和分站的单都先按 ${discountText(quotaBp)}算，用完或到期后按${normalText(normalBp)}算。`
}

/** 阶梯是什么的那句话（跟在额度后面，或单独说） */
export function tierRule(tier: Pick<Tier, 'threshold' | 'discount_bp'>): string {
  return `每个月开的原价累计超过 ${formatMoney(tier.threshold)} 后，超出的部分按 ${discountText(tier.discount_bp)}算，每月 1 号重新累计。`
}

/** 本月到哪了（同分销中心总览「本月阶梯」的口径：remaining 是离门槛还差多少原价） */
export function tierProgress(tier: Pick<Tier, 'discount_bp' | 'month_amount' | 'remaining'>): string {
  if (tier.remaining <= 0) return `本月已到，现在开的按 ${discountText(tier.discount_bp)}算`
  return `本月已开 ${formatMoney(tier.month_amount)}，再开 ${formatMoney(tier.remaining)} 到 ${discountText(tier.discount_bp)}`
}

/** 只说阶梯时的说明：不用领、没到门槛按什么价 */
export function tierOnlyRule(normalBp: number): string {
  return `已经生效，不用领取。开订阅、续费、兑换码和分站的单都算进累计，没超过的部分按${normalText(normalBp)}算，每月 1 号重新累计。`
}

const SEEN_KEY = 'pandora-customer-seen-perks'

export const readSeenPerks = () => readSeen(SEEN_KEY)

/** 记下这次弹的几样弹过了，返回新的名单 */
export const markPerksSeen = (seen: readonly string[], ids: readonly string[]) => markSeen(SEEN_KEY, seen, ids)
