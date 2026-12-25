import { ArrowRight01Icon, CheckmarkCircle02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { SkeletonReveal } from '@/components/ui/skeleton-reveal'
import { cn } from '@/lib/utils'
import { formatCount } from '../../../core/format'
import { useDashboardTasks } from '../../tasks'
import { todoBoard, type TodoCard } from './logic'
import { CardError, Panel, ROW_LINK, RowsSkeleton, targetHref } from './parts'

const ROW = cn('flex w-full items-center gap-3 border-b border-border px-(--dash-pad) py-2.5 text-left last:border-b-0', ROW_LINK)

function RowBody({ card }: { card: TodoCard }) {
  return (
    <>
      <span
        className={cn(
          'grid h-8 min-w-8 flex-none place-items-center rounded-md px-1.5 text-body font-semibold tabular-nums',
          card.hot ? 'bg-destructive-soft text-destructive' : 'bg-warn-soft text-warn',
        )}
      >
        {formatCount(card.count)}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-body font-medium">{card.title}</span>
        <span className="block text-label text-muted-foreground">{card.meta}</span>
      </span>
      <HugeiconsIcon className="flex-none text-muted-foreground" icon={ArrowRight01Icon} size={16} strokeWidth={1.8} aria-hidden="true" />
    </>
  )
}

/** 要处理：一行一件，紧急的在前，整行可点 */
export function Tasks() {
  const { data, isPending, isError, error, refetch } = useDashboardTasks()
  const board = todoBoard(data?.items)

  return (
    <Panel id="dash-todo" title="要处理" sub={data && board.shown.length > 0 ? board.summary : undefined}>
      <SkeletonReveal pending={isPending} fallback={<RowsSkeleton rows={5} lead />}>
        {isError && !data ? (
          <CardError what="待办计数" error={error} onRetry={() => void refetch()} />
        ) : board.shown.length === 0 ? (
          <p className="flex items-center gap-2 px-(--dash-pad) py-4 text-body">
            <HugeiconsIcon className="flex-none text-success" icon={CheckmarkCircle02Icon} size={18} strokeWidth={1.8} aria-hidden="true" />
            都处理完了
          </p>
        ) : (
          <div>
            {board.shown.map((card) => (
              <a key={card.key} className={ROW} href={targetHref(card.target)}>
                <RowBody card={card} />
              </a>
            ))}
          </div>
        )}
      </SkeletonReveal>
    </Panel>
  )
}
