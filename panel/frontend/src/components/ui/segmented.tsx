import { useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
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
 * 选中块是一个单独的元素，量出选中项的位置后用 CSS 过渡滑过去。位移是 transform，由合成线程播：
 * 点下去的那一刻页面往往正在换内容、主线程忙，JS 算的滑动（之前用 motion 的 layoutId）会在这时掉帧。
 * 窄屏上各项占满整行，字多的那项宽一些。
 * 浅色底槽取正文色的 15%：放在页面底和白卡片上，选中块对底槽都 ≥ 1.35:1（界面守卫的下限；6% 时只有 1.24 与 1.13）。
 */
export function Segmented<T extends string>({ options, value, onChange, label, className }: SegmentedProps<T>) {
  const group = useRef<HTMLDivElement>(null)
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const selected = options.findIndex((o) => o.value === value)
  // 选中块的位置；slide 为 false 时直接到位（第一次摆放、容器变宽变窄），不从左上角滑过来
  const [thumb, setThumb] = useState<{ left: number; width: number; slide: boolean } | null>(null)
  const settled = useRef(-1)

  useLayoutEffect(() => {
    const place = (slide: boolean) => {
      const el = refs.current[selected]
      if (!el) return setThumb(null)
      setThumb((old) => (old && old.left === el.offsetLeft && old.width === el.offsetWidth ? old : { left: el.offsetLeft, width: el.offsetWidth, slide }))
    }
    // 选中项变了才滑；容器或某一项的宽度变了（窗口变宽、选项文字变成「一次性 ¥50 起」）只是重新对位
    place(settled.current !== -1 && settled.current !== selected)
    settled.current = selected
    if (!group.current || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => place(false))
    observer.observe(group.current)
    for (const el of refs.current) if (el) observer.observe(el)
    return () => observer.disconnect()
  }, [selected, options.length])

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0
    if (!step) return
    event.preventDefault()
    const next = (selected + step + options.length) % options.length
    onChange(options[next]!.value)
    refs.current[next]?.focus()
  }

  return (
    <div
      ref={group}
      role="radiogroup"
      aria-label={label}
      data-slot="segmented"
      className={cn('relative inline-flex max-w-full items-center gap-0.5 rounded-xl bg-foreground/[0.15] p-1 dark:bg-foreground/[0.06]', className)}
      onKeyDown={onKeyDown}
    >
      {thumb && (
        <span
          aria-hidden="true"
          data-slot="segmented-thumb"
          className={cn(
            'pointer-events-none absolute top-1 bottom-1 left-0 rounded-lg bg-card shadow-[var(--shadow-segment)] dark:bg-foreground/[0.14]',
            thumb.slide && 'transition-[transform,width] duration-(--motion-dur-base) ease-(--motion-ease-standard)',
          )}
          style={{ width: thumb.width, transform: `translateX(${thumb.left}px)` }}
        />
      )}
      {options.map((o, i) => {
        const on = i === selected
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
              // 浅色底槽加深到 15% 后，次要文字色在上面不到 4.5:1，未选中项改用正文色的 70%
              on ? 'text-foreground' : 'text-foreground/70 hover:text-foreground dark:text-muted-foreground dark:hover:text-foreground',
            )}
            // 点已选中的那一项不触发：同单选框
            onClick={() => {
              if (!on) onChange(o.value)
            }}
          >
            {o.label}
          </button>
        )
      })}
    </div>
  )
}
