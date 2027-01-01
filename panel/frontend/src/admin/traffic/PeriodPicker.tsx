import { ArrowLeft01Icon, ArrowRight01Icon, Calendar03Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { useState } from 'react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'
import { localDate } from '../../core/format'
import { navigate, useHashLocation } from '../../core/router'
import { useNow } from '../../core/useNow'
import { IconButton, Segmented } from '../../ui'
import { monthDays, PERIOD_OPTIONS, periodFromQuery, periodToQuery, pickDay, rangeText, shiftMonth, type TrafficPeriod } from './model'
import type { NodeTraffic } from './schemas'

/** 时间段与改它的办法；记在地址上，别的查询参数原样留着 */
export function useTrafficPeriod(): [TrafficPeriod, (next: TrafficPeriod) => void] {
  const loc = useHashLocation()
  return [
    periodFromQuery(loc.query),
    (next) => navigate(loc.path, { query: { ...Object.fromEntries(loc.query), ...periodToQuery(next) }, replace: true }),
  ]
}

/** 刚点了「自定义」的时刻：日历按钮这时才出现，出现时直接打开日历（从地址进来、刷新页面时不打开） */
let customPickedAt = 0

/** 切到自定义时，从正在看的那一段起改 */
export function PeriodPicker({ value, shown, onChange }: { value: TrafficPeriod; shown: NodeTraffic | undefined; onChange: (next: TrafficPeriod) => void }) {
  const today = localDate(useNow())
  return (
    <Segmented
      size="sm"
      label="时间段"
      // 手机上六项要在一行里放下
      className="max-sm:[--segment-option-pad-sm:6px]"
      options={PERIOD_OPTIONS}
      value={value.period}
      onChange={(period) => {
        if (period === 'custom') customPickedAt = Date.now()
        onChange(period === 'custom' ? { period, from: shown?.from ?? today, to: shown?.to ?? today } : { period })
      }}
    />
  )
}

const WEEK = ['一', '二', '三', '四', '五', '六', '日']

/**
 * 自定义的起止：按钮上写着正在看的那一段，点开是月历。
 * 点一天马上看这一天，再点一天就看这两天之间（先点晚的也行）并收起；只看一天的点完直接点外面收起。
 * 今天以后的点不了；today 是站点时区的今天，与后端判「不能晚于今天」同一口径
 */
export function RangeDates({ from, to, today, onChange }: { from: string; to: string; today: string; onChange: (next: TrafficPeriod) => void }) {
  const [open, setOpen] = useState(() => Date.now() - customPickedAt < 1000)
  const [month, setMonth] = useState(to.slice(0, 7))
  /** 点了第一天、还没点第二天 */
  const [anchor, setAnchor] = useState<string | null>(null)
  /** 有第一天时，鼠标停着或键盘停着的那天：先画出会选中的一段 */
  const [hover, setHover] = useState<string | null>(null)
  const [lo, hi] = anchor === null || hover === null ? [from, to] : anchor <= hover ? [anchor, hover] : [hover, anchor]
  const [y, m] = month.split('-')

  const pick = (day: string) => {
    const next = pickDay(anchor, day)
    setAnchor(next.anchor)
    onChange({ period: 'custom', from: next.from, to: next.to })
    if (next.anchor === null) setOpen(false)
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) setMonth(to.slice(0, 7))
        setAnchor(null)
        setHover(null)
      }}
    >
      <PopoverTrigger
        className="inline-flex h-(--h-control-sm) max-w-full items-center gap-1.5 rounded-md border border-input bg-background px-2.5 text-label text-foreground tabular-nums transition-colors hover:bg-muted data-popup-open:border-ring"
      >
        <HugeiconsIcon icon={Calendar03Icon} size={14} strokeWidth={1.8} aria-hidden="true" className="flex-none text-muted-foreground" />
        <span className="truncate">{rangeText({ from, to, since: null })}</span>
      </PopoverTrigger>
      <PopoverContent aria-label="选日期" className="w-[272px] gap-1.5">
        <div className="flex items-center justify-between">
          <IconButton size="xs" label="上个月" icon={ArrowLeft01Icon} onClick={() => setMonth(shiftMonth(month, -1))} />
          <span className="text-body font-semibold tabular-nums" aria-live="polite">
            {y}年{Number(m)}月
          </span>
          <IconButton size="xs" label="下个月" icon={ArrowRight01Icon} disabled={month >= today.slice(0, 7)} onClick={() => setMonth(shiftMonth(month, 1))} />
        </div>
        <div className="grid grid-cols-7 text-center text-caption text-muted-foreground" aria-hidden="true">
          {WEEK.map((w) => (
            <span key={w} className="py-1">
              {w}
            </span>
          ))}
        </div>
        <div className="grid grid-cols-7 gap-y-0.5" onPointerLeave={() => setHover(null)}>
          {monthDays(month).map((day, i) => {
            if (day === null) return <span key={i} className="h-8" />
            const inRange = day >= lo && day <= hi
            const edge = day === lo || day === hi
            return (
              <button
                key={day}
                type="button"
                disabled={day > today}
                aria-label={`${Number(day.slice(5, 7))}月${Number(day.slice(8))}日${day === today ? '，今天' : ''}`}
                aria-pressed={inRange}
                onClick={() => pick(day)}
                onPointerEnter={() => setHover(day)}
                onFocus={() => setHover(day)}
                className={cn(
                  'h-8 text-label tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:text-muted-foreground/40',
                  // 一段之内连成一条，两头是实心的圆角块
                  inRange ? 'bg-brand-soft text-brand-ink' : 'rounded-md enabled:hover:bg-muted',
                  inRange && day === lo && 'rounded-l-md',
                  inRange && day === hi && 'rounded-r-md',
                  edge && 'bg-primary font-semibold text-primary-foreground',
                  day === today && !edge && 'font-semibold text-brand',
                )}
              >
                {Number(day.slice(8))}
              </button>
            )
          })}
        </div>
        <p className="text-caption text-muted-foreground">
          {anchor === null ? '点一天看当天，再点一天看一段' : `已看 ${rangeText({ from: anchor, to: anchor, since: null })}，再点一天看一段`}
        </p>
      </PopoverContent>
    </Popover>
  )
}
