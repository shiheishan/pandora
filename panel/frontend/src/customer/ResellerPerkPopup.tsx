import { useState, type ReactNode } from 'react'
import { formatMoney } from '../core/format'
import { navigate } from '../core/router'
import { Btn, Sheet } from './kit'
import { useResellerEntry, useResellerMe, useSiteTimeZone } from './queries'
import { discountText, levelAhead, levelMonths } from './screens/reseller/logic'
import { discountExample, markPerksSeen, perkNews, readSeenPerks } from './screens/reseller/perk-news'

/**
 * 分销权益弹窗：站点配了等级表时每个月说一次这个月几折（记在本机）：零售价 ¥100 付多少、本月已花多少、再花多少下个月几折。
 * 等级下单时自动用，这里只是告诉他，关掉或去分销中心都算弹过；之后分销中心总览一直写着。
 * 一次只弹一个：这里有话说时不画 fallback（弹券），关掉以后这一次打开也不再接着弹它；
 * 还不知道有没有话说（站点配置、分销总览没回来）时先什么都不画，免得弹券弹到一半被换掉。
 * 站点没开分销时不取分销总览，直接画 fallback。
 */
export function ResellerPerkPopup({ onReseller, fallback }: {
  /** 正在分销中心：不给「去分销中心」 */
  onReseller: boolean
  fallback: ReactNode
}) {
  const on = useResellerEntry()
  const me = useResellerMe(on === true)
  const tz = useSiteTimeZone()
  const [seen, setSeen] = useState(readSeenPerks)
  const [closed, setClosed] = useState(false)
  if (on === undefined || (on && me.isPending)) return null
  const news = perkNews(me.data, seen)
  if (!news || !me.data) return closed ? null : fallback

  const close = () => {
    setSeen(markPerksSeen(seen, news.ids))
    setClosed(true)
  }
  const { level } = news
  const bp = me.data.discount_bp
  const month = levelMonths(level.resets_at, tz).now
  const ahead = levelAhead(level, tz)
  return (
    <Sheet
      open
      onClose={close}
      title={`${month} 月你是 ${discountText(bp)}`}
      actions={
        onReseller ? (
          <Btn onClick={close}>知道了</Btn>
        ) : (
          <>
            <Btn tone="soft" onClick={close}>
              知道了
            </Btn>
            <Btn
              onClick={() => {
                close()
                navigate('/reseller')
              }}
            >
              去分销中心
            </Btn>
          </>
        )
      }
    >
      <div data-slot="perk-popup" className="flex flex-col items-center gap-1 rounded-2xl border border-dashed border-brand-line bg-brand-soft px-6 py-7 text-center">
        <b className="text-figure-lg text-brand-ink">{discountText(bp)}</b>
        <span className="text-body font-semibold">{month} 月整月</span>
        <span className="text-label text-muted-foreground">{discountExample(bp)}</span>
      </div>
      <p className="mt-4 text-label text-muted-foreground">
        折扣按上个月开订阅、续费花的钱定，不用领取。本月已花 {formatMoney(level.month_spent)}
        {ahead && `，${ahead}`}。
      </p>
    </Sheet>
  )
}
