import { MoreHorizontalIcon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { Menu, type MenuEntry } from '../../ui'

/** 列表行右侧的「⋯」：行上只露最常用的一两个操作，其余收在这里。name 是这一行的名字，给读屏区分 */
export function RowMenu({ name, entries }: { name: string; entries: readonly MenuEntry[] }) {
  return (
    <Menu
      label={`${name}的操作`}
      triggerLabel={`${name}的更多操作`}
      triggerClassName="grid size-7 cursor-pointer place-items-center rounded-md border-0 bg-transparent text-muted-foreground hover:bg-sunken hover:text-foreground"
      trigger={<HugeiconsIcon icon={MoreHorizontalIcon} size={16} strokeWidth={1.6} aria-hidden="true" />}
      entries={entries}
    />
  )
}
