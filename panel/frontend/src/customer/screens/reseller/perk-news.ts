import { formatMoney } from '../../../core/format'
import type { ResellerMe } from '../../queries'
import { markSeen, readSeen } from '../common/seen'
import { resellerUnitPrice } from './logic'

// 分销权益弹窗（customer/ResellerPerkPopup.tsx）的判断与文字。
// 等级由上个月花的钱定、下单时自动用，分销商不用领；弹窗只管让他知道：站点配了等级表时每个月说一次这个月几折。

type Perks = Pick<ResellerMe, 'enabled' | 'status' | 'discount_bp' | 'level'>
type Level = NonNullable<ResellerMe['level']>

export interface PerkNews {
  level: Level
  /** 关掉时记成弹过的记号：这次看到的全部 */
  ids: string[]
}

/** 等级的记号：每个月说一次这个月几折；月中折扣变了（销毁退回让上个月花的变少）再说一次 */
const levelId = (l: Pick<Level, 'resets_at'>, bp: number) => `level:${l.resets_at}:${bp}`

/**
 * 该弹什么：站点配了等级表、这个月的折扣没弹过就弹，否则 null。
 * 资格暂停或站点停了分销时不弹（用不上，开了再弹）。
 */
export function perkNews(me: Perks | undefined, seen: readonly string[]): PerkNews | null {
  if (!me || !me.enabled || me.status !== 'active' || !me.level) return null
  const id = levelId(me.level, me.discount_bp)
  return seen.includes(id) ? null : { level: me.level, ids: [id] }
}

/** 把「几折」换成一眼能核对的钱：零售价 ¥100 的订阅付多少 */
export function discountExample(bp: number): string {
  return `零售价 ${formatMoney(10_000)} 的订阅付 ${formatMoney(resellerUnitPrice(10_000, bp))}`
}

const SEEN_KEY = 'pandora-customer-seen-perks'

export const readSeenPerks = () => readSeen(SEEN_KEY)

/** 记下这次弹的几样弹过了，返回新的名单 */
export const markPerksSeen = (seen: readonly string[], ids: readonly string[]) => markSeen(SEEN_KEY, seen, ids)
