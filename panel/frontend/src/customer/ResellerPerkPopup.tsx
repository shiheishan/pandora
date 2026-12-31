import { useState, type ReactNode } from 'react'
import { formatDate, formatMoney } from '../core/format'
import { navigate } from '../core/router'
import { Btn, Num, Sheet } from './kit'
import { useResellerEntry, useResellerMe, useSiteTimeZone } from './queries'
import { discountText } from './screens/reseller/logic'
import { markPerksSeen, perkNews, perkRule, readSeenPerks } from './screens/reseller/perk-news'

/**
 * 分销权益弹窗：分销商名下出现一笔没弹过的折扣额度时弹一次（记在本机），写清几折、还剩多少原价、哪天到期、
 * 用完回到平时几折。额度下单时自动用，这里只是告诉他，关掉或去分销中心都算弹过；之后分销中心总览一直写着。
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
  const quotas = perkNews(me.data, seen)
  const first = quotas?.[0]
  if (!quotas || !first || !me.data) return closed ? null : fallback

  const close = () => {
    setSeen(markPerksSeen(seen, quotas))
    setClosed(true)
  }
  return (
    <Sheet
      open
      onClose={close}
      title="你有一笔折扣额度"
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
        <b className="text-figure-lg text-brand-ink">{discountText(first.discount_bp)}</b>
        <span className="text-body font-semibold">
          还剩 <Num>{formatMoney(first.remaining)}</Num> 原价
        </span>
        <span className="text-label text-muted-foreground">{formatDate(first.expires_at, tz)} 到期</span>
      </div>
      <p className="mt-4 text-label text-muted-foreground">
        {perkRule(first.discount_bp, me.data.discount_bp)}
        {quotas.length > 1 && `另有 ${quotas.length - 1} 笔额度，写在分销中心的总览里。`}
      </p>
    </Sheet>
  )
}
