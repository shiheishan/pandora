import type { UseQueryResult } from '@tanstack/react-query'
import { cn } from '@/lib/utils'
import { SkeletonReveal } from '@/components/ui/skeleton-reveal'
import { Skeleton } from '../../../ui'
import type { Overview } from './queries'
import { kpiTiles } from './logic'
import { CardError, ROW_LINK, targetHref } from './parts'

// 一条浅底色带里五格，不画外框（xiaobai 12-25「去掉多余的线框」）；格间一条细线：线是网格的 1px 间隙露出的底色，
// 换行后横竖都对。手机上第一格独占一行
const STRIP = 'grid grid-cols-2 gap-px overflow-hidden rounded-xl bg-border lg:grid-cols-5'
const CELL = 'bg-sunken px-(--space-16) py-3 first:col-span-2 lg:first:col-span-1'

export function Kpis({ overview }: { overview: UseQueryResult<Overview> }) {
  const { data, isPending, isError, error, refetch } = overview

  const fallback = (
    <div className={STRIP} role="status" aria-label="加载中">
      {Array.from({ length: 5 }, (_, i) => (
        <div key={i} className={cn(CELL, 'flex flex-col gap-2')}>
          <Skeleton width={72} height={14} />
          <Skeleton width={104} height={24} />
          <Skeleton width={88} height={14} />
        </div>
      ))}
    </div>
  )
  if (isPending) return <SkeletonReveal pending fallback={fallback} />
  if (isError && !data) {
    return (
      <div className="rounded-xl bg-sunken">
        <CardError what="今日概况" error={error} onRetry={() => void refetch()} />
      </div>
    )
  }
  if (!data) return null

  return (
    <SkeletonReveal pending={false} fallback={fallback}>
      <nav className={STRIP} aria-label="今日概况">
        {kpiTiles(data).map((tile) => (
          <a key={tile.key} href={targetHref(tile.target)} className={cn(CELL, ROW_LINK, 'hover:bg-sunken-2')}>
            <span className="block text-label text-muted-foreground">{tile.label}</span>
            <span className="mt-1 block text-figure tabular-nums">
              {tile.value}
              {tile.cents != null && <span className="text-body font-normal text-muted-foreground">{tile.cents}</span>}
            </span>
            <span className="mt-0.5 block text-label text-muted-foreground tabular-nums">
              {tile.compare.label} {tile.compare.value}
            </span>
          </a>
        ))}
      </nav>
    </SkeletonReveal>
  )
}
