import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** 主卡上的几项事实：名称在左、值在右。电脑上排在流量右边，手机上接在按钮下面 */
export function Facts({ children }: { children: ReactNode }) {
  return (
    <dl data-slot="facts" className="flex flex-col divide-y divide-border border-t border-border min-[960px]:border-t-0">
      {children}
    </dl>
  )
}

export function Fact({ label, note, warn = false, children }: { label: string; note?: string; warn?: boolean; children: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center justify-between gap-4 py-2">
      <dt className="flex-none text-label text-muted-foreground">{label}</dt>
      <dd className="min-w-0 text-right tabular-nums">
        <span className={cn('text-body font-semibold', warn && 'text-warn')}>{children}</span>
        {note && <small className="block text-label text-muted-foreground">{note}</small>}
      </dd>
    </div>
  )
}
