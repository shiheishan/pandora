import { useId, useState, type ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Reveal } from '../../../ui'
import { Icon } from '../../kit'

/** 平时收着、点开才看的一段：规则说明、不常看的明细。hint 是收着时右边的一句现状。收起时内容仍挂着，填到一半的不丢 */
export function Fold({ title, hint, className, children }: { title: ReactNode; hint?: ReactNode; className?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const bodyId = useId()
  return (
    <div data-slot="fold" className={cn('min-w-0', className)}>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={bodyId}
        className="flex min-h-11 w-full cursor-pointer items-center gap-3 rounded-lg text-left text-label text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring"
        onClick={() => setOpen(!open)}
      >
        <span className="flex-none font-semibold">{title}</span>
        <span className="min-w-0 flex-1 truncate text-right text-muted-foreground">{hint}</span>
        <span aria-hidden="true" className={cn('flex-none text-muted-foreground transition-transform duration-(--motion-dur-base)', open && 'rotate-90')}>
          <Icon name="chev" size={16} />
        </span>
      </button>
      <div id={bodyId}>
        {/* 间距写在里面一层：写在 Reveal 的 className 上，收起后那点内边距压不掉，行会高出一截 */}
        <Reveal open={open} keepMounted>
          <div className="flex flex-col gap-2 pb-3 text-label text-muted-foreground">{children}</div>
        </Reveal>
      </div>
    </div>
  )
}
