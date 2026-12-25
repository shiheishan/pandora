import { Cancel01Icon, FilterHorizontalIcon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import type { ReactNode } from 'react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { formatCount } from '../../core/format'
import { Button, CountBadge, Drawer, Tag } from '../../ui'
import css from './ListFilter.module.css'

/** 一个生效中的次要条件 */
export interface ActiveFilter {
  key: string
  label: string
  onClear: () => void
}

/** 「筛选」按钮里的字与已选个数，两种打开方式共用 */
function FilterLabel({ label = '筛选', count }: { label?: string; count: number }) {
  return (
    <>
      {label}
      <CountBadge count={count} aria-label={`已选 ${count} 项`} />
    </>
  )
}

/** 列表页顶上一行的「筛选」按钮：带已选个数，点开 FilterDrawer。条件三个以内的页用 FilterPopover（design-spec-admin.md 第 10 节「列表页顶上一行」） */
export function FilterButton({ label, count, onClick }: { label?: string; count: number; onClick: () => void }) {
  return (
    <Button icon={FilterHorizontalIcon} aria-haspopup="dialog" onClick={onClick}>
      <FilterLabel label={label} count={count} />
    </Button>
  )
}

/**
 * 点外面收起浮层的那一下只收浮层，不顺带打开底下的订单、切页签（12-25 定）。
 * 收起可能早于点击：表格行、按钮能获得焦点，鼠标一按下浮层就因失焦关了，所以还要等着吞掉同一次按压随后的 click。
 * 新的 pointerdown 说明是下一次按压，不再等；detail 为 0 的是键盘触发的，放过（Tab 移出浮层后按回车）。
 */
function swallowClick(closing: Event) {
  const swallow = (e: Event) => {
    e.stopPropagation()
    e.preventDefault()
  }
  if (closing.type === 'click') return swallow(closing)
  const waiting = new AbortController()
  const options = { capture: true, signal: waiting.signal }
  document.addEventListener('pointerdown', () => waiting.abort(), options)
  document.addEventListener(
    'click',
    (e) => {
      waiting.abort()
      if (e.detail > 0) swallow(e)
    },
    options,
  )
}

/** 条件三个以内的页用：按钮和正下方的浮层是一套，改一项就生效、浮层不收起，点外面或 Esc 收起（点外面那一下只收浮层）；里面的控件由页面给，带可见标签 */
export function FilterPopover({ count, onClear, children }: { count: number; onClear: () => void; children: ReactNode }) {
  return (
    <Popover
      onOpenChange={(open, { reason, event }) => {
        if (!open && (reason === 'outside-press' || reason === 'focus-out')) swallowClick(event)
      }}
    >
      <PopoverTrigger render={<Button icon={FilterHorizontalIcon} />}>
        <FilterLabel count={count} />
      </PopoverTrigger>
      <PopoverContent aria-label="筛选" className="w-[320px]">
        <div className={css.fields}>{children}</div>
        {/* 没有条件时置灰、不收起：选第一项时浮层不变高 */}
        <Button variant="text" size="xs" className={css.clear} disabled={count === 0} onClick={onClear}>
          清除
        </Button>
      </PopoverContent>
    </Popover>
  )
}

/** 已选条件：一个条件一枚标签，点一下去掉；放在顶行和表格之间，没有条件时不渲染 */
export function ActiveFilters({ items, onClear, disabled }: { items: readonly ActiveFilter[]; onClear: () => void; disabled?: boolean }) {
  if (items.length === 0) return null
  return (
    <div className={css.active} role="group" aria-label="已选的筛选条件">
      {items.map((f) => (
        <button key={f.key} type="button" className={css.remove} aria-label={`去掉：${f.label}`} disabled={disabled} onClick={f.onClear}>
          <Tag tone="brand" className={css.tag}>
            <span className={css.label}>{f.label}</span>
            <HugeiconsIcon icon={Cancel01Icon} size={13} strokeWidth={1.8} aria-hidden="true" />
          </Tag>
        </button>
      ))}
      <Button variant="text" size="xs" disabled={disabled} onClick={onClear}>
        清除全部
      </Button>
    </div>
  )
}

/** 条件多、要分组的页用的筛选抽屉：右侧滑出，每一项改了就生效，底部「清除」和写着命中几条的关闭按钮；里面的控件由页面给，带可见标签 */
export function FilterDrawer({
  open,
  onClose,
  title = '筛选',
  active,
  total,
  unit,
  onClear,
  children,
}: {
  open: boolean
  onClose: () => void
  title?: string
  /** 有没有已选的条件：没有时「清除」置灰 */
  active: boolean
  /** 命中多少条；null 表示还在查 */
  total: number | null
  /** 量词加名词，接在数字后面，如「笔订单」 */
  unit: string
  onClear: () => void
  children: ReactNode
}) {
  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={title}
      actions={
        <>
          <Button variant="text" disabled={!active} onClick={onClear}>
            清除
          </Button>
          <Button variant="primary" className={css.apply} onClick={onClose}>
            {total === null ? '查看结果' : `查看 ${formatCount(total)} ${unit}`}
          </Button>
        </>
      }
    >
      <div className={css.fields}>{children}</div>
    </Drawer>
  )
}
