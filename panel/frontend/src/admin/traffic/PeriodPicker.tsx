import { useState } from 'react'
import { localDate } from '../../core/format'
import { navigate, useHashLocation } from '../../core/router'
import { useNow } from '../../core/useNow'
import { Input, Segmented } from '../../ui'
import { PERIOD_OPTIONS, periodFromQuery, periodToQuery, withDay, type TrafficPeriod } from './model'
import type { NodeTraffic } from './schemas'

/** 时间段与改它的办法；记在地址上，别的查询参数原样留着 */
export function useTrafficPeriod(): [TrafficPeriod, (next: TrafficPeriod) => void] {
  const loc = useHashLocation()
  return [
    periodFromQuery(loc.query),
    (next) => navigate(loc.path, { query: { ...Object.fromEntries(loc.query), ...periodToQuery(next) }, replace: true }),
  ]
}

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
      onChange={(period) => onChange(period === 'custom' ? { period, from: shown?.from ?? today, to: shown?.to ?? today } : { period })}
    />
  )
}

/** 自定义的起止日期：填成合法日期就生效；没填完就离开时退回正在看的那一段 */
export function RangeDates({ from, to, onChange }: { from: string; to: string; onChange: (next: TrafficPeriod) => void }) {
  const max = localDate(useNow())
  const [draft, setDraft] = useState({ from, to })
  const input = (side: 'from' | 'to', label: string) => (
    <Input
      size="sm"
      type="date"
      aria-label={label}
      fieldClassName="min-w-0"
      max={max}
      value={draft[side]}
      onChange={(e) => {
        const next = withDay({ from, to }, side, e.target.value, max)
        setDraft(next ?? { ...draft, [side]: e.target.value })
        if (next) onChange({ period: 'custom', ...next })
      }}
      onBlur={() => setDraft({ from, to })}
    />
  )
  return (
    <span className="inline-flex max-w-full items-center gap-2 max-sm:gap-1">
      {input('from', '开始日期')}
      <span aria-hidden="true">至</span>
      {input('to', '结束日期')}
    </span>
  )
}
