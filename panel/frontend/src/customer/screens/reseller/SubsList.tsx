// 分销中心「我卖出的订阅」的列表：卡片或紧凑行，只管画；动作由 SubsTab 给（弹层也开在 SubsTab，一页只有一份）

import { SkeletonOf } from '@/components/ui/skeleton-of'
import { cn } from '@/lib/utils'
import { Checkbox, Menu, Tag, type MenuEntry } from '../../../ui'
import { Btn } from '../../kit'
import { pausedTag, remainText, remainTone, shortId, STATE_TEXT, STATE_TONE, trafficRatio, trafficShort, trafficText } from './logic'
import type { ResellerItem } from './schemas'
import css from './SubsTab.module.css'
import type { ListView } from './view-pref'

export interface ItemOps {
  detail: () => void
  /** 没有可复制的内容、不能续费时为 null */
  copy: (() => void) | null
  renew: (() => void) | null
  /** 不常用、会改东西的：重置链接、暂停或恢复、销毁 */
  rare: readonly { key: string; label: string; danger?: boolean; onSelect: () => void }[]
}

interface ItemProps {
  item: ResellerItem
  ops: ItemOps
  picked: boolean
  onPick: () => void
}

export function SubsList({ view, items, busy = false, opsOf, isPicked, onPick }: {
  view: ListView
  items: readonly ResellerItem[]
  /** 换了筛选、新结果还没回来：旧列表调暗，看得出在查 */
  busy?: boolean
  opsOf: (item: ResellerItem) => ItemOps
  isPicked: (id: string) => boolean
  onPick: (item: ResellerItem) => void
}) {
  const Item = view === 'compact' ? ItemRow : ItemCard
  return (
    <ul
      data-slot="reseller-list"
      aria-busy={busy || undefined}
      className={cn(
        'mb-4 transition-opacity duration-150 aria-busy:opacity-50',
        view === 'compact' ? 'divide-y divide-border rounded-2xl border border-border bg-card' : 'grid grid-cols-1 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(280px,1fr))]',
      )}
    >
      {items.map((item) => (
        <Item key={item.id} item={item} ops={opsOf(item)} picked={isPicked(item.id)} onPick={() => onPick(item)} />
      ))}
    </ul>
  )
}

const titleOf = (item: ResellerItem) => item.label || item.plan_name
export const TONE_CLASS = { bad: 'text-destructive', warn: 'text-warn', '': '' } as const

function Tags({ item }: { item: ResellerItem }) {
  const paused = pausedTag(item)
  return (
    <span className="flex flex-none items-center gap-1">
      <Tag tone={STATE_TONE[item.state]}>{STATE_TEXT[item.state]}</Tag>
      {paused && <Tag tone="warn">{paused}</Tag>}
    </span>
  )
}

function Email({ item, className }: { item: ResellerItem; className?: string }) {
  return (
    <span className={cn('block truncate text-label text-muted-foreground', className)} title={item.account_email || undefined}>
      {item.account_email || '还没有客户账号'}
    </span>
  )
}

/** 流量条：用到九成变红；不能点，所以不用品牌色 */
export function Meter({ item, className }: { item: ResellerItem; className?: string }) {
  const ratio = trafficRatio(item)
  if (ratio === null) return null
  return (
    <span aria-hidden="true" className={cn('block h-1 overflow-hidden rounded-full bg-sunken-2', className)}>
      <span className={cn('block h-full rounded-full', ratio >= 0.9 ? 'bg-destructive' : 'bg-muted-foreground')} style={{ width: ratio > 0 ? `${Math.max(2, ratio * 100)}%` : 0 }} />
    </span>
  )
}

function ItemCard({ item, ops, picked, onPick }: ItemProps) {
  const title = titleOf(item)
  return (
    <li className={cn('flex min-w-0 flex-col rounded-2xl border bg-card px-4 pt-4 pb-2 transition-[border-color,box-shadow] duration-150 sm:hover:shadow-[var(--shadow)]', picked ? 'border-primary' : 'border-border')}>
      <div className="flex min-w-0 items-center gap-2">
        <Checkbox aria-label={`选中「${title}」`} checked={picked} onChange={onPick} />
        <button type="button" className="min-w-0 flex-1 cursor-pointer text-left text-body font-semibold wrap-anywhere hover:text-brand sm:truncate" title={`${title} · #${shortId(item.id)}`} onClick={ops.detail}>
          {title}
        </button>
        <Tags item={item} />
        {ops.rare.length > 0 && (
          <Menu label={`「${title}」的更多操作`} triggerLabel={`「${title}」的更多操作`} triggerClassName={css.more} trigger={<span aria-hidden>⋯</span>} align="end" entries={ops.rare} />
        )}
      </div>
      <Email item={item} className="mt-1" />
      <div className="mt-4 flex justify-between gap-3 text-label">
        <span className={cn('flex-none font-semibold', TONE_CLASS[remainTone(item)])}>{item.state === 'ended' ? '' : remainText(item)}</span>
        {item.label && (
          <span className="min-w-0 truncate text-muted-foreground" title={item.plan_name}>
            {item.plan_name}
          </span>
        )}
      </div>
      <div className="mt-2 flex items-center gap-3 text-label text-muted-foreground">
        <Meter item={item} className="flex-1" />
        <span className="flex-none tabular-nums" title={trafficText(item)}>
          {trafficShort(item)}
        </span>
      </div>
      <div className={css.cardActs}>
        {ops.copy && (
          <Btn tone="text" size="sm" onClick={ops.copy} aria-label={`复制「${title}」的账号、密码和链接`}>
            复制
          </Btn>
        )}
        {ops.renew && (
          <Btn tone="text" size="sm" onClick={ops.renew}>
            续费
          </Btn>
        )}
        <Btn tone="text" size="sm" onClick={ops.detail}>
          详情
        </Btn>
      </div>
    </li>
  )
}

/** 紧凑行：点整行看详情，「⋯」里是全部动作。电脑上名字、到期、流量三栏对齐；手机上名字与状态一行、账号与到期一行，下面一条流量 */
function ItemRow({ item, ops, picked, onPick }: ItemProps) {
  const title = titleOf(item)
  const remain = item.state === 'ended' ? '' : remainText(item)
  const entries: MenuEntry[] = [
    { key: 'detail', label: '详情', onSelect: ops.detail },
    ...(ops.copy ? [{ key: 'copy', label: '复制账号、密码和链接', onSelect: ops.copy }] : []),
    ...(ops.renew ? [{ key: 'renew', label: '续费', onSelect: ops.renew }] : []),
    ...ops.rare,
  ]
  return (
    <li className={cn('flex items-center gap-2 pl-3 transition-colors duration-150 first:rounded-t-2xl last:rounded-b-2xl sm:pl-4', picked ? 'bg-brand-soft' : 'hover:bg-muted')}>
      <Checkbox aria-label={`选中「${title}」`} checked={picked} onChange={onPick} />
      <button type="button" className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 py-3 text-left sm:gap-4" onClick={ops.detail} aria-label={`「${title}」的详情`}>
        <span className="min-w-0 flex-1">
          <span className="flex items-center justify-between gap-2 sm:justify-start">
            <b className="min-w-0 text-body font-semibold wrap-anywhere sm:truncate">{title}</b>
            <Tags item={item} />
          </span>
          <span className="mt-1 flex justify-between gap-2 sm:mt-0">
            <Email item={item} className="min-w-0" />
            <span className={cn('flex-none text-label font-semibold sm:hidden', TONE_CLASS[remainTone(item)])}>{remain}</span>
          </span>
          <Meter item={item} className="mt-2 sm:hidden" />
        </span>
        <span className="hidden w-28 flex-none text-label sm:block">
          <span className={cn('block font-semibold', TONE_CLASS[remainTone(item)])}>{remain || '—'}</span>
          <span className="block truncate text-muted-foreground">{item.plan_name}</span>
        </span>
        <span className="hidden w-28 flex-none text-label text-muted-foreground sm:block">
          <span className="block tabular-nums" title={trafficText(item)}>
            {trafficShort(item)}
          </span>
          <Meter item={item} className="mt-2" />
        </span>
      </button>
      {ops.copy && (
        <Btn tone="text" size="sm" className="max-sm:hidden!" onClick={ops.copy} aria-label={`复制「${title}」的账号、密码和链接`}>
          复制
        </Btn>
      )}
      <Menu label={`「${title}」的操作`} triggerLabel={`「${title}」的操作`} triggerClassName={`${css.more} ${css.moreRow}`} trigger={<span aria-hidden>⋯</span>} align="end" entries={entries} />
    </li>
  )
}

/**
 * 样例列表，放进 SkeletonOf 当加载骨架：行高与每行字的位置照 ItemCard / ItemRow。
 * 不直接渲染它们：那里整行是一个按钮，会量成一整块灰；状态标签和流量条带颜色，也不该在数据到之前出现。
 */
export function SampleSubs({ view }: { view: ListView }) {
  const keys = ['a', 'b', 'c', 'd']
  const track = 'block h-1 rounded-full bg-sunken-2'
  if (view === 'compact') {
    return (
      <ul className="divide-y divide-border rounded-2xl border border-border bg-card">
        {keys.map((k) => (
          <li key={k} className="flex items-center gap-4 py-3 pr-14 pl-10 sm:pl-11">
            <span className="min-w-0 flex-1">
              <span className="flex min-h-6.5 items-center justify-between gap-2 text-body sm:justify-start">
                <b>A20260101</b>
                <span className="text-label">使用中</span>
              </span>
              <span className="mt-1 flex justify-between gap-2 text-label sm:mt-0">
                <span className="truncate">name-000001@example.com</span>
                <span className="flex-none sm:hidden">剩 30 天</span>
              </span>
              <span className={cn(track, 'mt-2 sm:hidden')} />
            </span>
            <span className="hidden w-28 text-label sm:block">
              <span className="block">剩 30 天</span>
              <span className="block">标准版</span>
            </span>
            <span className="hidden w-28 text-label sm:block">
              <span className="block">40G / 100G</span>
              <span className={cn(track, 'mt-2')} />
            </span>
          </li>
        ))}
      </ul>
    )
  }
  return (
    <ul className="grid grid-cols-1 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(280px,1fr))]">
      {keys.map((k) => (
        <li key={k} className="rounded-2xl border border-border bg-card px-4 pt-4 pb-2 text-label">
          <span className="flex h-7 items-center justify-between">
            <b className="text-body">A20260101</b>
            <span>使用中</span>
          </span>
          <span className="mt-1 block">name-000001@example.com</span>
          <span className="mt-4 flex justify-between">
            <span>剩 30 天</span>
            <span>标准版</span>
          </span>
          <span className="mt-2 flex items-center gap-3">
            <span className={cn(track, 'flex-1')} />
            <span>40G / 100G</span>
          </span>
          <span className="mt-2 flex h-10 items-center gap-5">
            <span>复制</span>
            <span>续费</span>
            <span>详情</span>
          </span>
        </li>
      ))}
    </ul>
  )
}

export function SubsListSkeleton({ view }: { view: ListView }) {
  return (
    <SkeletonOf label="订阅列表加载中">
      <SampleSubs view={view} />
    </SkeletonOf>
  )
}
