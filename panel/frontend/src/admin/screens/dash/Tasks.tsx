import { ArrowRight01Icon, CheckmarkCircle02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { useState } from 'react'
import { cn } from '@/lib/utils'
import { formatCount } from '../../../core/format'
import { useDashboardTasks, type TaskItem } from '../../tasks'
import { IntegrityDrawer } from './IntegrityDrawer'
import { reportingChecks, todoBoard, type TodoCard } from './logic'
import { CardError, Panel, PanelSkeleton, ROW_LINK, targetHref, TextAction } from './parts'

const ROW = cn('flex w-full items-center gap-3 border-b border-border px-(--space-16) py-2.5 text-left last:rounded-b-xl last:border-b-0', ROW_LINK)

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
  const [integrityOpen, setIntegrityOpen] = useState(false)
  const board = todoBoard(data?.items, data?.as_of)
  const integrity = data?.items.find((i): i is Extract<TaskItem, { kind: 'integrity' }> => i.kind === 'integrity')
  // 巡检行打开明细（逐项有去处、能确认）；在报的都确认过时行不出现，从标题行右侧进明细取消确认
  const reporting = reportingChecks(integrity).length
  const openIntegrity = () => setIntegrityOpen(true)
  const listed = board.shown.some((c) => c.key === 'integrity')

  return (
    <Panel
      id="dash-todo"
      title="要处理"
      sub={data && board.shown.length > 0 ? board.summary : undefined}
      extra={
        reporting > 0 && !listed ? (
          <TextAction dialog onClick={openIntegrity}>
            已确认的巡检 {formatCount(reporting)}
          </TextAction>
        ) : undefined
      }
    >
      {isPending ? (
        <PanelSkeleton rows={4} height={36} />
      ) : isError && !data ? (
        <CardError what="待办计数" error={error} onRetry={() => void refetch()} />
      ) : board.shown.length === 0 ? (
        <p className="flex items-center gap-2 px-(--space-16) py-4 text-body">
          <HugeiconsIcon className="flex-none text-success" icon={CheckmarkCircle02Icon} size={18} strokeWidth={1.8} aria-hidden="true" />
          都处理完了
        </p>
      ) : (
        <div>
          {board.shown.map((card) =>
            card.key === 'integrity' && reporting > 0 ? (
              <button key={card.key} type="button" className={cn(ROW, 'cursor-pointer')} aria-haspopup="dialog" onClick={openIntegrity}>
                <RowBody card={card} />
              </button>
            ) : (
              <a key={card.key} className={ROW} href={targetHref(card.target)}>
                <RowBody card={card} />
              </a>
            ),
          )}
        </div>
      )}
      <IntegrityDrawer open={integrityOpen} onClose={() => setIntegrityOpen(false)} item={integrity} />
    </Panel>
  )
}
