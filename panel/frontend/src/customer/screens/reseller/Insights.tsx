import { useState, type KeyboardEvent, type PointerEvent } from 'react'
import { HelpTip } from '@/components/ui/help-tip'
import { Segmented } from '@/components/ui/segmented'
import { SkeletonOf } from '@/components/ui/skeleton-of'
import { cn } from '@/lib/utils'
import { formatMoney } from '../../../core/format'
import { useToast } from '../../../ui'
import { LoadError } from '../common/Blocks'
import { useEnsureAccounts, useResellerStats } from './queries'
import type { ResellerStats, StatsTotals } from './schemas'

// 分销中心的统计、挂靠账号补建提示（用户 12-04 要）

/** 讲清开出算的是什么，免得当成卖给客户的数 */
const OPENED_NOTE = '开了就算，含还没激活和后来销毁的。'

type Period = 'today' | 'week' | 'month' | 'all'
const PERIODS: readonly { value: Period; label: string }[] = [
  { value: 'today', label: '今天' },
  { value: 'week', label: '近 7 天' },
  { value: 'month', label: '本月' },
  { value: 'all', label: '累计' },
]

/** 统计：选时间段看花费、开出、续费、销毁；下面是近 30 天每天扣款的柱子。默认本月：今天常常是零，看不出什么 */
export function StatsPanel() {
  const stats = useResellerStats(true)
  const [period, setPeriod] = useState<Period>('month')
  return (
    <section data-slot="reseller-stats" className="mt-4 rounded-3xl border border-border bg-card p-4 sm:p-6" aria-label="经营统计">
      <Segmented label="统计时间段" value={period} onChange={setPeriod} options={PERIODS} className="max-sm:flex" />
      {stats.isError ? (
        <LoadError error={stats.error} what="统计" onRetry={() => void stats.refetch()} />
      ) : stats.isPending ? (
        <SkeletonOf label="统计加载中">
          <Figures t={{ opened: 10, renewed: 10, destroyed: 1, spent: 10000, refunded: 0 }} />
          <div className="mt-6 h-40 rounded-xl bg-foreground/[0.06]" />
        </SkeletonOf>
      ) : (
        <>
          <Figures key={period} t={stats.data[period]} className="animate-enter" />
          <Bars days={stats.data.days} />
        </>
      )}
    </section>
  )
}

/** 只给计数和花费：开出几张（开了就算，含还没激活和后来销毁的，12-05 分销商把「卖出」误当成卖给客户的数）、销毁几张、实际花费（开 + 续，扣掉销毁退回）；售价和利润在分销商自己的发卡网 */
function Figures({ t, className }: { t: StatsTotals; className?: string }) {
  return (
    <div className={cn('mt-5 flex flex-col justify-between gap-x-8 gap-y-4 text-label sm:flex-row sm:items-end', className)}>
      <dl>
        <dt className="text-muted-foreground">花费</dt>
        <dd className="text-figure tabular-nums">{formatMoney(t.spent - t.refunded)}</dd>
        {/* 没有退回也占着这一行：换时间段时下面的图不上下跳 */}
        <dd className="text-muted-foreground tabular-nums">{t.refunded > 0 ? `已减去销毁退回的 ${formatMoney(t.refunded)}` : '没有销毁退回'}</dd>
      </dl>
      <dl className="flex gap-8">
        <Count name="开出" n={t.opened} help={OPENED_NOTE} />
        <Count name="续费" n={t.renewed} />
        <Count name="销毁" n={t.destroyed} />
      </dl>
    </div>
  )
}

function Count({ name, n, help }: { name: string; n: number; help?: string }) {
  return (
    <div>
      <dt className="flex h-6 items-center text-muted-foreground">
        {name}
        {help && <HelpTip title={name}>{help}</HelpTip>}
      </dt>
      <dd className="font-semibold tabular-nums">{n} 份</dd>
    </div>
  )
}

/**
 * 近 30 天每天扣款。整个图是一个滑块：手指或鼠标划到哪天、键盘左右键换到哪天，上面一行就写那天的明细；
 * 没选时写合计。不给每根柱子一个按钮：手机上一根只有几像素宽，点不准，Tab 也要按三十下。
 */
function Bars({ days }: { days: ResellerStats['days'] }) {
  const [at, setAt] = useState<number | null>(null)
  if (days.length === 0) return null
  const last = days.length - 1
  const peak = Math.max(1, ...days.map((d) => d.spent))
  const day = at === null ? null : days[at]
  const sum = formatMoney(days.reduce((n, d) => n + d.spent, 0))
  const pick = (e: PointerEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    setAt(Math.min(last, Math.max(0, Math.floor(((e.clientX - r.left) / r.width) * days.length))))
  }
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const from = at ?? last
    const next = { ArrowLeft: from - 1, ArrowDown: from - 1, ArrowRight: from + 1, ArrowUp: from + 1, Home: 0, End: last }[e.key]
    if (next === undefined) return
    e.preventDefault()
    setAt(Math.min(last, Math.max(0, next)))
  }
  return (
    <figure className="mt-6 border-t border-border pt-4 text-label">
      <figcaption className="flex min-h-12 flex-wrap content-start items-baseline gap-x-3 sm:min-h-6">
        {day ? (
          <>
            <b className="font-semibold tabular-nums">
              {dayText(day.date)} 扣款 {formatMoney(day.spent)}
            </b>
            <span className="text-muted-foreground tabular-nums">{dayDetail(day)}</span>
          </>
        ) : (
          <>
            <b className="font-semibold">近 30 天扣款 {sum}</b>
            <span className="text-muted-foreground">划到某天看明细</span>
          </>
        )}
      </figcaption>
      <div
        role="slider"
        tabIndex={0}
        aria-label="近 30 天每天扣款"
        aria-valuemin={0}
        aria-valuemax={last}
        aria-valuenow={at ?? last}
        aria-valuetext={day ? `${dayText(day.date)}扣款 ${formatMoney(day.spent)}，${dayDetail(day)}` : `合计 ${sum}`}
        className="mt-3 flex h-24 cursor-pointer touch-pan-y items-stretch rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-4 focus-visible:ring-offset-card"
        onPointerDown={pick}
        onPointerMove={pick}
        onPointerLeave={(e) => {
          // 手指抬起也算离开：留着选中的那天，不然看不成
          if (e.pointerType === 'mouse') setAt(null)
        }}
        onFocus={(e) => {
          if (e.currentTarget.matches(':focus-visible')) setAt((i) => i ?? last)
        }}
        onBlur={() => setAt(null)}
        onKeyDown={onKeyDown}
      >
        {days.map((d, i) => (
          <span key={d.date} aria-hidden="true" className="flex flex-1 items-end px-px sm:px-0.5">
            <span
              className={cn('w-full rounded-sm transition-opacity duration-(--motion-dur-fast)', d.spent > 0 ? 'bg-brand' : 'bg-sunken-2', at !== null && at !== i && 'opacity-35')}
              style={{ height: d.spent > 0 ? `${Math.max(4, (d.spent / peak) * 100)}%` : '3px' }}
            />
          </span>
        ))}
      </div>
      <div className="mt-1 flex justify-between text-muted-foreground tabular-nums">
        <span>{dayText(days[0]!.date)}</span>
        <span>今天</span>
      </div>
    </figure>
  )
}

const dayText = (date: string) => date.slice(5).replace('-', '/')

function dayDetail(d: StatsTotals): string {
  const parts = [`开出 ${d.opened} 份`, `续费 ${d.renewed} 份`, `销毁 ${d.destroyed} 份`]
  if (d.refunded > 0) parts.push(`退回 ${formatMoney(d.refunded)}`)
  return parts.join(' · ')
}

/** 有分销订阅还没挂靠账号时的提示条：一键补建（一次一批，自动接着建到没有剩余） */
export function AccountsBanner({ unlinked, active }: { unlinked: number; active: boolean }) {
  const toast = useToast()
  const ensure = useEnsureAccounts()
  const [busy, setBusy] = useState(false)
  // 生成完原地换成结果，不收走：一收走，下面的列表整个往上跳
  const [made, setMade] = useState(0)
  if (unlinked <= 0 && made === 0) return null

  async function run() {
    setBusy(true)
    let created = 0
    try {
      for (;;) {
        const r = await ensure.mutateAsync()
        created += r.created
        if (r.remaining === 0 || r.created === 0) break
      }
      setMade(created)
    } catch (e) {
      toast(created > 0 ? `已生成 ${created} 个，剩下的没建成：${(e as Error).message}` : (e as Error).message || '没建成，请稍后再试', 'danger')
    } finally {
      setBusy(false)
    }
  }

  const box = 'mt-4 flex min-h-13 items-center justify-between gap-4 rounded-xl px-4 text-label'
  if (unlinked <= 0) {
    return (
      <div data-slot="accounts-banner" className={cn(box, 'bg-success-soft text-success')} role="status">
        <p className="animate-enter">
          已生成 <b className="font-semibold">{made}</b> 个客户账号，在「详情」里看
        </p>
      </div>
    )
  }

  return (
    <div data-slot="accounts-banner" className={cn(box, 'bg-warn-soft text-warn')} role="status">
      <p title="账号是「你的邮箱名-编号」，密码随机，在「详情」里看、改；订阅仍在你名下">
        <b className="font-semibold">{unlinked}</b> 份订阅还没有客户账号
      </p>
      {active && (
        <button type="button" disabled={busy} aria-busy={busy || undefined} className="flex-none cursor-pointer py-1 font-semibold underline underline-offset-4 disabled:cursor-progress disabled:opacity-60" onClick={() => void run()}>
          {busy ? '生成中…' : '生成账号'}
        </button>
      )}
    </div>
  )
}
