import { Children, type ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** 一组操作行：手机上一列，电脑上两列；项数是单数时最后一项占满一行。格线是底色从 1px 的缝里透出来的 */
export function Tiles({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <div data-slot="tiles" className={cn('relative grid gap-px overflow-hidden rounded-[20px] bg-border shadow-(--lift) min-[960px]:grid-cols-2', className)}>
      {Children.toArray(children).map((child, i) => (
        <div key={i} className="grid bg-card min-[960px]:last:odd:col-span-2">
          {child}
        </div>
      ))}
    </div>
  )
}
