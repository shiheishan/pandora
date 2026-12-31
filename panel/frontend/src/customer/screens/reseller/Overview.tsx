import { useState, type ReactNode } from 'react'
import { formatDate, formatMoney } from '../../../core/format'
import { EmptyValue } from '../../../ui'
import { Btn, Num, Sheet } from '../../kit'
import { discountText, levelAhead, levelMonths, type QuotaLeft, type ResellerLevel } from './logic'

// 分销中心顶上的总览：余额是这一页唯一的大数字，右边（手机在下面）是动作，底下一行写拿货条件。
// 各状态的份数不在这里，写在列表的状态筛选上（点了就能看是哪几份）。

/** 等级那一行：本月已经花了多少，下个月已经够几折、再花多少到更优惠的一档。数字都是实际花掉的钱，和分销商自己的账本是同一个数 */
function LevelRows({ level, tz }: { level: ResellerLevel; tz: string | undefined }) {
  const ahead = levelAhead(level, tz)
  return (
    <div className="flex gap-2">
      <dt className="shrink-0 text-muted-foreground">本月已花</dt>
      <dd className="font-semibold">
        <Num>{formatMoney(level.month_spent)}</Num>
        {ahead && <span className="font-normal text-muted-foreground"> · {ahead}</span>}
      </dd>
    </div>
  )
}

/** 「怎么算」点开的等级表：规则只在这里写全，总览上只留现在几折和还差多少 */
function LevelSheet({ level, tz, open, onClose }: { level: ResellerLevel; tz: string | undefined; open: boolean; onClose: () => void }) {
  const { now, next } = levelMonths(level.resets_at, tz)
  const first = level.tiers[0]
  return (
    <Sheet open={open} onClose={onClose} title="折扣怎么算" actions={<Btn onClick={onClose}>知道了</Btn>}>
      <p className="text-body">
        上个月开订阅、续费花了多少钱，这个月整月就是几折。{now} 月花的钱定 {next} 月的折扣。
      </p>
      <ul data-slot="reseller-levels" className="mt-4 divide-y divide-border rounded-2xl border border-border text-body">
        {first && (
          <li className="flex items-center justify-between gap-4 px-4 py-3">
            <span>
              不满 <Num>{formatMoney(first.spend)}</Num>
            </span>
            <b>{discountText(level.base_discount_bp)}</b>
          </li>
        )}
        {level.tiers.map((t) => (
          <li key={t.spend} className="flex items-center justify-between gap-4 px-4 py-3">
            <span>
              花满 <Num>{formatMoney(t.spend)}</Num>
            </span>
            <b>{discountText(t.discount_bp)}</b>
          </li>
        ))}
      </ul>
      <p className="mt-4 text-label text-muted-foreground">花的钱按实际从余额扣的算，不按零售价。充值不算；销毁退回来的会减掉。</p>
    </Sheet>
  )
}

export function Overview({ balance, discountBp, dailyLimit, left, quotas, tier, level, tz, actions }: {
  /** 分销等级表与本月已花的；没配等级表为 null（这时照旧写折扣额度与本月阶梯） */
  level: ResellerLevel | null
  /** 整数分 */
  balance: number
  discountBp: number
  dailyLimit: number
  /** 今天还能开几份；统计还没回来为 null */
  left: number | null
  /** 生效中、还有剩余的折扣额度（原价，分），按先用哪笔排 */
  quotas: ReadonlyArray<QuotaLeft & { id: string; expires_at: string }>
  /** 本月阶梯进度（remaining 是离门槛还差多少原价，分）；没有为 null */
  tier: (QuotaLeft & { resets_at: string }) | null
  /** 站点时区（到期日按它写） */
  tz: string | undefined
  actions: ReactNode
}) {
  // 符号单独做小字；欠款时负号在「¥」前面，同 formatMoney
  const text = formatMoney(balance)
  const cut = text.indexOf('¥') + 1
  const sign = text.slice(0, cut)
  const amount = text.slice(cut)
  const [rules, setRules] = useState(false)
  return (
    <section data-slot="reseller-overview" aria-label="分销总览" className="rounded-3xl border border-border bg-card p-4 sm:p-6">
      {level && <LevelSheet level={level} tz={tz} open={rules} onClose={() => setRules(false)} />}
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
        <div className="min-w-0">
          <div className="flex items-center gap-3 text-label">
            <span className="text-muted-foreground">余额</span>
            <a href="#/wallet" className="font-semibold text-brand hover:underline">
              充值
            </a>
          </div>
          <div className="mt-2 flex items-baseline gap-1">
            <span className="text-title">{sign}</span>
            <span className="num text-figure-lg">{amount}</span>
          </div>
        </div>
        <div className="flex w-full gap-2 max-sm:*:flex-1 max-sm:*:px-2! sm:w-auto">{actions}</div>
      </div>
      <dl className="mt-4 flex flex-wrap gap-x-6 gap-y-1 border-t border-border pt-4 text-label sm:mt-5">
        <div className="flex gap-2">
          <dt className="shrink-0 text-muted-foreground">你的折扣</dt>
          <dd className="font-semibold">
            {discountText(discountBp)}
            {level && (
              <>
                <span className="font-normal text-muted-foreground"> · {levelMonths(level.resets_at, tz).now} 月整月 · </span>
                <button type="button" className="font-semibold text-brand hover:underline" onClick={() => setRules(true)}>
                  怎么算
                </button>
              </>
            )}
          </dd>
        </div>
        {level && <LevelRows level={level} tz={tz} />}
        {/* 后台送的折扣额度：按零售价写清是多少订阅，不写「原价」「额度」（分销商按花出去的钱记账，「还剩 ¥994 原价」被读成充 994） */}
        {quotas.map((q, i) => (
          <div key={q.id} className="flex gap-2">
            <dt className="shrink-0 text-muted-foreground">另送</dt>
            <dd className="font-semibold">
              {discountText(q.discount_bp)}
              <span className="font-normal text-muted-foreground">
                {' '}
                {/* 送的先用：不写的话他按「你的折扣」估价，和实际扣的对不上 */}
                · {i === 0 && '先用这笔 · '}还能用在零售价合计 <Num>{formatMoney(q.remaining)}</Num> 的订阅上 · {formatDate(q.expires_at, tz)} 前用完
              </span>
            </dd>
          </div>
        ))}
        {tier && (
          <div className="flex gap-2">
            <dt className="shrink-0 text-muted-foreground">本月阶梯</dt>
            <dd className="font-semibold">
              {tier.remaining > 0 ? (
                <>
                  再开 <Num>{formatMoney(tier.remaining)}</Num> 原价到 {discountText(tier.discount_bp)}
                </>
              ) : (
                <>已到 {discountText(tier.discount_bp)}</>
              )}
              <span className="font-normal text-muted-foreground"> · {formatDate(tier.resets_at, tz)} 重新计</span>
            </dd>
          </div>
        )}
        <div className="flex gap-2">
          <dt className="shrink-0 text-muted-foreground">今天还能开</dt>
          <dd className={left === 0 ? 'font-semibold text-warn' : 'font-semibold'}>
            <Num>{left ?? <EmptyValue />}</Num>
            <span className="font-normal text-muted-foreground"> / {dailyLimit} 份</span>
          </dd>
        </div>
      </dl>
    </section>
  )
}
