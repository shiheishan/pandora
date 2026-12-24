import * as m from 'motion/react-m'
import { useId, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { DUR, EASE } from '@/lib/motion'
import { cn } from '@/lib/utils'

export interface SegmentedOption<T extends string> {
  value: T
  label: ReactNode
}

export interface SegmentedProps<T extends string> {
  options: readonly SegmentedOption<T>[]
  value: T
  onChange: (value: T) => void
  /** 这一组的名字（radiogroup 的无障碍名称，也是浏览器用例找它的入口） */
  label: string
  className?: string
}

/**
 * 分段单选：一组里选一个（页签、筛选、时长）。radiogroup，方向键换项。
 * 选中块是同一个元素在选项之间滑动（motion 的 layoutId），不用自己量位置；窄屏上各项占满整行，字多的那项宽一些。
 */
export function Segmented<T extends string>({ options, value, onChange, label, className }: SegmentedProps<T>) {
  const thumb = useId()
  const refs = useRef<(HTMLButtonElement | null)[]>([])

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0
    if (!step) return
    event.preventDefault()
    const current = options.findIndex((o) => o.value === value)
    const next = (current + step + options.length) % options.length
    onChange(options[next]!.value)
    refs.current[next]?.focus()
  }

  return (
    <div
      role="radiogroup"
      aria-label={label}
      data-slot="segmented"
      className={cn('inline-flex max-w-full items-center gap-0.5 rounded-xl bg-foreground/[0.06] p-1', className)}
      onKeyDown={onKeyDown}
    >
      {options.map((o, i) => {
        const on = o.value === value
        return (
          <button
            key={o.value}
            ref={(el) => {
              refs.current[i] = el
            }}
            type="button"
            role="radio"
            aria-checked={on}
            tabIndex={on ? 0 : -1}
            className={cn(
              'relative h-9 min-w-0 flex-auto cursor-pointer rounded-lg px-2.5 text-sm font-medium whitespace-nowrap outline-none transition-colors focus-visible:ring-3 focus-visible:ring-ring/50 sm:flex-none sm:px-4',
              on ? 'text-foreground' : 'text-muted-foreground hover:text-foreground',
            )}
            // 点已选中的那一项不触发：同单选框
            onClick={() => {
              if (!on) onChange(o.value)
            }}
          >
            {on && (
              <m.span
                layoutId={thumb}
                aria-hidden="true"
                className="absolute inset-0 rounded-lg bg-card shadow-[var(--shadow-segment)] dark:bg-foreground/[0.14]"
                transition={{ duration: DUR.base, ease: EASE.standard }}
              />
            )}
            <span className="relative">{o.label}</span>
          </button>
        )
      })}
    </div>
  )
}
