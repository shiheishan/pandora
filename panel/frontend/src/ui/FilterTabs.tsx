import { useRef, type KeyboardEvent, type ReactNode } from 'react'
import { cx } from './cx'
import css from './FilterTabs.module.css'

export interface FilterTabItem<T extends string> {
  value: T
  label: ReactNode
  /** 计数；不给就不显示数字 */
  /** 计数；null 表示先留出一位数的宽度、不显示数字（数据还没回来，或这一项的数会在 0 和非 0 之间变），后面的页签不跟着左右挪 */
  count?: number | null
}

export interface FilterTabsProps<T extends string> {
  items: readonly FilterTabItem<T>[]
  value: T
  onChange: (value: T) => void
  /** 无障碍名称，如「按类型筛选」 */
  label: string
  className?: string
}

export function FilterTabs<T extends string>({ items, value, onChange, label, className }: FilterTabsProps<T>) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (items.length === 0) return
    const current = items.findIndex((t) => t.value === value)
    const last = items.length - 1
    const next =
      event.key === 'ArrowRight' || event.key === 'ArrowDown'
        ? (current + 1) % items.length
        : event.key === 'ArrowLeft' || event.key === 'ArrowUp'
          ? (current - 1 + items.length) % items.length
          : event.key === 'Home'
            ? 0
            : event.key === 'End'
              ? last
              : -1

    if (next < 0) return
    event.preventDefault()
    onChange(items[next]!.value)
    refs.current[next]?.focus()
  }

  return (
    <div role="radiogroup" aria-label={label} className={cx(css.tabs, className)} onKeyDown={onKeyDown}>
      {items.map((t, i) => {
        const on = t.value === value
        return (
          <button
            key={t.value}
            ref={(el) => {
              refs.current[i] = el
            }}
            type="button"
            role="radio"
            aria-checked={on}
            tabIndex={on ? 0 : -1}
            className={cx(css.tab, on && css.on)}
            // 点已选中的那一项不触发：同单选框，免得页面拿它当「换筛选」重置搜索词
            onClick={() => {
              if (!on) onChange(t.value)
            }}
          >
            <span>{t.label}</span>
            {t.count !== undefined && (
              <span className={css.count} aria-hidden={t.count === null || undefined} data-empty={t.count === null || undefined}>
                {t.count ?? 0}
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}
