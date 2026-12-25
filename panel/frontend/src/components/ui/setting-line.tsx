import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * 设置页的一行：名字列定宽，控件列紧跟其后（窄屏上下排）。输入框、下拉、开关的左缘落在同一条线上，不横跨半屏去对。
 * 名字列 19rem 正好放下一行 20 字的说明（tests/admin-copy.test.ts 的上限）。控件是开关时给 toggle：窄屏仍左右排，开关靠右。放在 SettingLines 里，行间自带分隔线。
 * 两列顶端对齐：右边报错或多出一行时左边的名字不跟着下移（12-24 之前竖向居中，一报错名字下移 9 到 13px）。
 * 左边那块至少一个控件高、内容竖向居中，所以只有名字的一行仍和输入框对齐
 */
export function SettingLine({ label, htmlFor, hint, focus, toggle = false, children }: { label: ReactNode; htmlFor?: string; hint?: ReactNode; focus?: string; toggle?: boolean; children: ReactNode }) {
  return (
    <div data-focus={focus} data-slot="setting-line" className={cn('grid gap-x-(--space-24) gap-y-(--space-8) py-(--space-12) sm:grid-cols-[19rem_minmax(0,28rem)]', toggle ? 'grid-cols-[minmax(0,1fr)_auto] items-center' : 'sm:items-start')}>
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

/** 一组设置行。宽度封顶在名字列加控件列，分隔线不拖到控件外面去 */
export function SettingLines({ children }: { children: ReactNode }) {
  return (
    <div data-slot="setting-lines" className="max-w-[calc(47rem+var(--space-24))] divide-y divide-border">
      {children}
    </div>
  )
}
