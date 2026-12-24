import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * 设置页的一行：左边名字与一句说明，右边控件（窄屏上下排）；控件是开关时给 toggle，开关靠右、窄屏也不换行。放在 SettingLines 里，行间自带分隔线。
 * 两列顶端对齐：右边报错或多出一行时左边的名字不跟着下移（12-24 之前竖向居中，一报错名字下移 9 到 13px）。
 * 左边那块至少一个控件高、内容竖向居中，所以只有名字的一行仍和输入框对齐
 */
export function SettingLine({ label, htmlFor, hint, focus, toggle = false, children }: { label: ReactNode; htmlFor?: string; hint?: ReactNode; focus?: string; toggle?: boolean; children: ReactNode }) {
  return (
    <div data-focus={focus} className={cn('grid gap-x-8 gap-y-2 py-3', toggle ? 'grid-cols-[minmax(0,1fr)_auto] items-center' : 'sm:grid-cols-[minmax(0,1fr)_minmax(0,28rem)] sm:items-start')}>
      <div className={cn('min-w-0', !toggle && 'sm:flex sm:min-h-(--h-control) sm:flex-col sm:justify-center')}>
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
