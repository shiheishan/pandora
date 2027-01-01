import type { KeyboardEvent } from 'react'
import { SkeletonOf } from '@/components/ui/skeleton-of'
import { cn } from '@/lib/utils'
import { Icon } from '../../kit'
import type { ConfirmItem, Note } from './copy'

// ---------------------------------------------------------------------------
// 确认页左栏的块：买的是什么、现在 → 换成、买多久、提醒，和整页的加载占位。买套餐与买独立节点共用。
// ---------------------------------------------------------------------------

/** 桌面左内容右账单，959 以下一列（与外框同一个断点） */
export const LAYOUT = 'grid items-start gap-6 min-[960px]:grid-cols-[minmax(0,1fr)_380px]'
export const CARD = 'rounded-2xl border border-border bg-card p-5'
/** 付款页、完成页的那张居中的卡 */
export const PAGE_CARD = cn(CARD, 'mx-auto max-w-[560px] sm:p-8')
export const SECTION_TITLE = 'mb-3 text-body font-semibold'

export function ItemCard({ item }: { item: ConfirmItem }) {
  return (
    <div className={cn(CARD, 'flex items-center justify-between gap-4')}>
      <div className="min-w-0">
        <div className="text-heading">{item.name}</div>
        <div className="mt-1 text-label text-muted-foreground">{item.facts}</div>
      </div>
      {item.pill && <span className="flex-none text-label text-muted-foreground">{item.pill}</span>}
    </div>
  )
}

/** 一格里每件事各占一行，两格对着看：流量、设备、用到哪天 */
function SwapSide({ label, item, to = false }: { label: string; item: ConfirmItem; to?: boolean }) {
  return (
    <div className={cn('min-w-0', !to && 'text-muted-foreground')}>
      <div className={cn('text-label', to ? 'text-brand' : 'text-muted-foreground')}>{label}</div>
      <div className="mt-1 text-heading">{item.name}</div>
      <ul className="mt-2 space-y-1 text-label">
        {item.facts.split(' · ').map((f) => (
          <li key={f}>{f}</li>
        ))}
      </ul>
    </div>
  )
}

export function SwapCard({ swap }: { swap: { from: ConfirmItem; to: ConfirmItem } }) {
  return (
    <div className={cn(CARD, 'grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3')}>
      <SwapSide label="现在" item={swap.from} />
      <Icon name="chev" size={18} className="text-muted-foreground" />
      <SwapSide label="换成" item={swap.to} to />
    </div>
  )
}

export interface TierOption {
  key: string
  label: string
  price: string
  /** 划掉的原来价钱（续费按老用户价时是现价），没有不给 */
  was?: string
  /** 价钱下面的小字，没有为空串 */
  note?: string
}

/** 买多久、加多少：一档一格，时长在上、价钱在下；方向键换档 */
export function TierPicker({ label, options, value, onChange }: { label: string; options: readonly TierOption[]; value: string | null; onChange: (key: string) => void }) {
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? -1 : 0
    if (step === 0) return
    e.preventDefault()
    const current = Math.max(0, options.findIndex((o) => o.key === value))
    const next = (current + step + options.length) % options.length
    onChange(options[next]!.key)
    e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next]?.focus()
  }
  return (
    <section>
      <h2 className={SECTION_TITLE}>{label}</h2>
      {/* 手机上三档以内排一行；四档起两列，不出现「3 + 1」落单 */}
      <div role="radiogroup" aria-label={label} onKeyDown={onKeyDown} className={cn('grid grid-cols-[repeat(auto-fit,minmax(96px,1fr))] gap-2', options.length > 3 && 'max-sm:grid-cols-2')}>
        {options.map((o) => {
          const on = o.key === value
          return (
            <button
              key={o.key}
              id={`period-${o.key}`}
              type="button"
              role="radio"
              aria-checked={on}
              tabIndex={on ? 0 : -1}
              onClick={() => onChange(o.key)}
              className={cn(
                'flex cursor-pointer flex-col rounded-xl border bg-card px-4 py-3 text-left transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/50',
                on ? 'border-primary ring-1 ring-primary' : 'border-border hover:border-border-strong',
              )}
            >
              <span className={cn('text-label', !on && 'text-muted-foreground')}>{o.label}</span>
              <span className="text-body font-semibold tabular-nums">
                {o.price}
                {o.was && <s className="ml-1.5 text-label font-normal text-muted-foreground">{o.was}</s>}
              </span>
              {o.note && <span className="text-label text-muted-foreground tabular-nums">{o.note}</span>}
            </button>
          )
        })}
      </div>
    </section>
  )
}

/** 只留会让人选错的提醒；warnAt 那条用橙色 */
export function Notes({ notes, isWarn }: { notes: readonly Note[]; isWarn: (note: Note, index: number) => boolean }) {
  if (notes.length === 0) return null
  return (
    <ul className="space-y-2 text-label text-muted-foreground">
      {notes.map((n, i) => (
        <li key={i} className={cn(isWarn(n, i) && 'rounded-xl border border-warn-line bg-warn-soft px-4 py-3 text-warn')}>
          {typeof n === 'string' ? (
            n
          ) : (
            <>
              <b className="font-semibold text-foreground">{n.b}</b>
              {n.rest}
            </>
          )}
        </li>
      ))}
    </ul>
  )
}

const SAMPLE_TIERS: readonly TierOption[] = ['1 个月', '3 个月', '1 年'].map((label) => ({ key: `sample-${label}`, label, price: '¥00.00' }))
const SAMPLE_ROWS = [
  ['套餐名称 · 1 个月', '¥00.00'],
  ['到期日', '今天起，到 1月31日'],
] as const

/** 确认页的加载占位：小卡、三档时长、账单，位置和加载完的一样 */
export function CheckoutSkeleton() {
  return (
    <SkeletonOf label="价格加载中">
      <div className={LAYOUT}>
        <div className="space-y-6">
          <ItemCard item={{ name: '套餐名称', facts: '每期 000G · 0 台设备' }} />
          <TierPicker label="买多久" options={SAMPLE_TIERS} value={null} onChange={() => {}} />
        </div>
        <div className={CARD}>
          {SAMPLE_ROWS.map(([k, v]) => (
            <div key={k} className="flex justify-between py-2 text-label">
              <span>{k}</span>
              <span>{v}</span>
            </div>
          ))}
          <div className="mt-4 flex justify-between border-t border-border pt-4">
            <span className="text-label">要付</span>
            <span className="text-figure">¥00.00</span>
          </div>
          <button type="button" className="mt-4 h-14 w-full rounded-xl" />
          <button type="button" className="mt-4 h-12 w-full rounded-xl max-[959px]:hidden" />
        </div>
      </div>
    </SkeletonOf>
  )
}
