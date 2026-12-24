import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Icon } from '../../kit'

/** 平时收着、点开才看的一段：规则说明、不常看的明细。hint 是收着时右边的一句现状 */
export function Fold({ title, hint, className, children }: { title: ReactNode; hint?: ReactNode; className?: string; children: ReactNode }) {
  return (
    <details data-slot="fold" className={cn('group min-w-0', className)}>
      <summary className="flex min-h-11 cursor-pointer list-none items-center gap-3 rounded-lg text-label text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
        <span className="flex-none font-semibold">{title}</span>
        <span className="min-w-0 flex-1 truncate text-right text-muted-foreground">{hint}</span>
        <span aria-hidden="true" className="flex-none text-muted-foreground transition-transform duration-(--motion-dur-fast) group-open:rotate-90">
          <Icon name="chev" size={16} />
        </span>
      </summary>
      <div className="flex animate-enter flex-col gap-2 pb-3 text-label text-muted-foreground">{children}</div>
    </details>
  )
}
