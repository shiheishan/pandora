import { Cancel01Icon, FilterHorizontalIcon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { Menu, type MenuEntry } from '../../../ui'
import css from './FilterMenu.module.css'

/** 一个生效中的次要条件：画成可清除的小块，挨着「筛选」按钮 */
export interface ActiveFilter {
  key: string
  label: string
  onClear: () => void
}

/**
 * 筛选条里的「筛选」按钮（节点与服务器列表共用）：常用的状态留在外面的页签里，不常用的条件收进这个菜单，
 * 选中的在按钮后面排成小块，点 × 清除。没有可筛的条件时整个不出现。
 */
export function FilterMenu({ entries, active }: { entries: readonly MenuEntry[]; active: readonly ActiveFilter[] }) {
  return (
    <>
      {entries.length > 0 && (
        <Menu
          label="更多筛选"
          align="start"
          triggerClassName={css.trigger}
          trigger={
            <>
              <HugeiconsIcon icon={FilterHorizontalIcon} size={15} strokeWidth={1.6} aria-hidden="true" />
              筛选
            </>
          }
          entries={entries}
        />
      )}
      {active.map((a) => (
        <button key={a.key} type="button" className={css.chip} aria-label={`清除「${a.label}」筛选`} onClick={a.onClear}>
          {a.label}
          <HugeiconsIcon icon={Cancel01Icon} size={13} strokeWidth={1.8} aria-hidden="true" />
        </button>
      ))}
    </>
  )
}
