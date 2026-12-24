import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** 设置页的一行：左边名字与一句说明，右边控件（窄屏上下排）；控件是开关时给 toggle，开关靠右、窄屏也不换行。放在 SettingLines 里，行间自带分隔线 */
export function SettingLine({ label, htmlFor, hint, focus, toggle = false, children }: { label: ReactNode; htmlFor?: string; hint?: ReactNode; focus?: string; toggle?: boolean; children: ReactNode }) {
  return (
    <div data-focus={focus} className={cn('grid gap-x-8 gap-y-2 py-3', toggle ? 'grid-cols-[minmax(0,1fr)_auto] items-center' : 'sm:grid-cols-[minmax(0,1fr)_minmax(0,28rem)] sm:items-center')}>
      <div className="min-w-0">
        <label htmlFor={htmlFor} className="text-body">
          {label}
        </label>
        {hint != null && <p className="mt-0.5 text-label text-muted-foreground">{hint}</p>}
      </div>
      <div className="min-w-0">{children}</div>
    </div>
  )
}

/** 一组设置行。宽屏封顶，名字和控件不隔半个屏幕 */
export function SettingLines({ children }: { children: ReactNode }) {
  return (
    <div data-slot="setting-lines" className="max-w-[72rem] divide-y divide-border">
      {children}
    </div>
  )
}
