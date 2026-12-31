import { useState, type ReactNode } from 'react'
import { formatDate, formatMoney } from '../core/format'
import { navigate } from '../core/router'
import { Btn, Num, Sheet } from './kit'
import { useResellerEntry, useResellerMe, useSiteTimeZone } from './queries'
import { discountText, levelAhead, levelMonths, resellerUnitPrice } from './screens/reseller/logic'
import { discountExample, giftText, markPerksSeen, perkNews, perkRule, readSeenPerks, tierOnlyRule, tierProgress, tierRule } from './screens/reseller/perk-news'

/**
 * 分销权益弹窗：分销商名下出现没弹过的折扣额度或每月阶梯时弹一次（记在本机）。
 * 站点配了等级表时每个月说一次这个月几折：零售价 ¥100 付多少、本月已花多少、再花多少下个月几折，送的那笔跟一句。
 * 没有等级表、有新额度时写额度：几折、还能用在零售价合计多少的订阅上、哪天前用完、用完回到平时几折，有阶梯就跟一句；
 * 只有阶梯是新的（后台后来才配、或改了门槛与折扣）时写阶梯：过多少原价后几折、本月到哪了。
 * 权益下单时自动用，这里只是告诉他，关掉或去分销中心都算弹过；之后分销中心总览一直写着。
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
  const level = news.lead === 'level' ? news.level : null
  const quota = news.lead === 'tier' ? undefined : news.quotas[0]
  const { tier } = news
  const card = 'flex flex-col items-center gap-1 rounded-2xl border border-dashed border-brand-line bg-brand-soft px-6 py-7 text-center'
  const note = 'mt-4 text-label text-muted-foreground'
  const bp = me.data.discount_bp
  const month = level ? levelMonths(level.resets_at, tz).now : 0
  const ahead = level ? levelAhead(level, tz) : ''
  return (
    <Sheet
      open
      onClose={close}
      title={level ? `${month} 月你是 ${discountText(bp)}` : quota ? `送你一笔 ${discountText(quota.discount_bp)}` : '每月阶梯折扣已生效'}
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
      {level ? (
        <>
          <div data-slot="perk-popup" className={card}>
            <b className="text-figure-lg text-brand-ink">{discountText(bp)}</b>
            <span className="text-body font-semibold">{month} 月整月</span>
            {/* 有先用的额度时不在大字下面举例：那个价今天付不到，例子挪到下面一句里和送的并排写 */}
            {!quota && <span className="text-label text-muted-foreground">{discountExample(bp)}</span>}
          </div>
          {/* 送的先用，写在折扣说明前面：只看大字的人会以为今天就按这个折扣扣 */}
          {quota && (
            <p className="mt-4 text-label text-foreground">
              现在先用送的 {discountText(quota.discount_bp)}：{discountExample(quota.discount_bp)}，{giftText(quota, tz)}。送的用完按 {discountText(bp)}，付{' '}
              {formatMoney(resellerUnitPrice(10_000, bp))}。
            </p>
          )}
          <p className={quota ? 'mt-2 text-label text-muted-foreground' : note}>
            折扣按上个月开订阅、续费花的钱定，不用领取。本月已花 {formatMoney(level.month_spent)}
            {ahead && `，${ahead}`}。
          </p>
        </>
      ) : quota ? (
        <>
          <div data-slot="perk-popup" className={card}>
            <b className="text-figure-lg text-brand-ink">{discountText(quota.discount_bp)}</b>
            <span className="text-body font-semibold">
              还能用在零售价合计 <Num>{formatMoney(quota.remaining)}</Num> 的订阅上
            </span>
            <span className="text-label text-muted-foreground">{formatDate(quota.expires_at, tz)} 前用完</span>
          </div>
          <p className={note}>
            {perkRule(quota.discount_bp, bp)}
            {news.quotas.length > 1 && `另有 ${news.quotas.length - 1} 笔，写在分销中心的总览里。`}
          </p>
          {tier && (
            <p className="mt-2 text-label text-muted-foreground">
              另外，{tierRule(tier)}
              {tierProgress(tier)}。
            </p>
          )}
        </>
      ) : (
        tier && (
          <>
            <div data-slot="perk-popup" className={card}>
              <b className="text-figure-lg text-brand-ink">{discountText(tier.discount_bp)}</b>
              <span className="text-body font-semibold">
                每月原价超过 <Num>{formatMoney(tier.threshold)}</Num> 的部分
              </span>
              <span className="text-label text-muted-foreground">{tierProgress(tier)}</span>
            </div>
            <p className={note}>{tierOnlyRule(me.data.discount_bp)}</p>
          </>
        )
      )}
    </Sheet>
  )
}
