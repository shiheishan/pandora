import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** 主卡底部的几项事实。电脑上横排成几栏，名称在上、值在下；手机上一项一行，名称在左、值在右 */
export function Facts({ children }: { children: ReactNode }) {
  return (
    <dl
      data-slot="facts"
      className="flex flex-col divide-y divide-border border-t border-border min-[960px]:grid min-[960px]:grid-cols-[1.7fr_1fr_1.2fr] min-[960px]:divide-x min-[960px]:divide-y-0 min-[960px]:pt-6"
    >
      {children}
    </dl>
  )
}

export function Fact({ label, note, warn = false, children }: { label: string; note?: string; warn?: boolean; children: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center justify-between gap-x-4 gap-y-1 py-2 min-[960px]:min-h-0 min-[960px]:flex-col min-[960px]:items-start min-[960px]:justify-start min-[960px]:py-0 min-[960px]:not-first:pl-6">
      <dt className="flex-none text-label text-muted-foreground">{label}</dt>
      <dd className="min-w-0 text-right tabular-nums min-[960px]:flex min-[960px]:items-baseline min-[960px]:gap-2 min-[960px]:text-left">
        <span className={cn('text-body font-semibold', warn && 'text-warn')}>{children}</span>
        {note && <small className="block text-label text-muted-foreground">{note}</small>}
      </dd>
    </div>
  )
}
