// 弹层「改一个套餐的售价」：每种时长一行，勾上就是上架，旁边一直显示每份赚多少；上面的按钮给勾上的一起填价

import { cn } from '@/lib/utils'
import { formatMoney } from '../../../core/format'
import { Checkbox, Input } from '../../../ui'
import { Btn, Sheet } from '../../kit'
import { money, periodLabel } from '../../shop/logic'
import type { StorefrontItem } from './schemas'
import { checkPrice, DEFAULT_PCT, draftChanges, markedUp, yuanText, type PlanDraft, type PlanGroup, type PriceDraft } from './storefront-logic'

const FORM = 'storefront-plan-form'

export interface Editing {
  plan: PlanGroup
  draft: PlanDraft
  error?: string
}

const QUICK: readonly { label: string; amount: (i: StorefrontItem) => number }[] = [
  { label: '零售价', amount: (i) => i.list_amount },
  ...[30, 50, 80].map((pct) => ({ label: `加 ${pct}%`, amount: (i: StorefrontItem) => markedUp(i.cost, pct) })),
]

const OPTION = 'min-h-11 cursor-pointer rounded-lg border px-1 text-label text-foreground transition-colors disabled:pointer-events-none disabled:opacity-50'
const optionTone = (on: boolean) => (on ? 'border-brand bg-brand-soft font-semibold' : 'border-border hover:border-brand')

export function PlanSheet({ editing, busy, onChange, onClose, onSave }: {
  editing: Editing | null
  busy: boolean
  onChange: (next: Editing) => void
  onClose: () => void
  onSave: (plan: PlanGroup, prices: Record<string, number | null>) => void
}) {
  const plan = editing?.plan
  const draft = editing?.draft ?? {}
  const items = plan?.items ?? []
  const picked = items.filter((i) => draft[i.price_id]?.on)
  const { prices, bad } = draftChanges(items, draft)
  const changed = Object.keys(prices).length
  const ready = !bad && changed > 0
  const fresh = items.every((i) => i.amount === null)

  const set = (rows: Record<string, PriceDraft>) => editing && onChange({ plan: editing.plan, draft: { ...draft, ...rows } })

  return (
    <Sheet
      open={editing !== null}
      onClose={onClose}
      title={plan?.plan_name ?? ''}
      dismissible={!busy}
      footerStart={
        plan && !fresh ? (
          <Btn tone="soft" disabled={busy} onClick={() => onSave(plan, Object.fromEntries(items.filter((i) => i.amount !== null).map((i) => [i.price_id, null])))}>
            全部下架
          </Btn>
        ) : undefined
      }
      actions={
        <Btn type="submit" form={FORM} busy={busy} disabled={!ready}>
          {fresh && picked.length > 0 ? `上架 ${picked.length} 档` : '保存'}
        </Btn>
      }
    >
      {editing && (
        <form
          id={FORM}
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (!busy && ready) onSave(editing.plan, prices)
          }}
        >
          <div role="group" aria-label="给勾上的一起填价" className="grid grid-cols-4 gap-2">
            {QUICK.map((q) => {
              const on = picked.length > 0 && picked.every((i) => draft[i.price_id]!.text === yuanText(q.amount(i)))
              return (
                <button key={q.label} type="button" aria-pressed={on} disabled={picked.length === 0} className={cn(OPTION, optionTone(on))} onClick={() => set(Object.fromEntries(picked.map((i) => [i.price_id, { on: true, text: yuanText(q.amount(i)) }])))}>
                  {q.label}
                </button>
              )
            })}
          </div>
          <ul className="divide-y divide-border">
            {items.map((i) => (
              <PriceRow key={i.price_id} item={i} row={draft[i.price_id]!} onChange={(row) => set({ [i.price_id]: row })} />
            ))}
          </ul>
          {editing.error && (
            <p role="alert" className="text-label text-destructive">
              {editing.error}
            </p>
          )}
        </form>
      )}
    </Sheet>
  )
}

function PriceRow({ item, row, onChange }: { item: StorefrontItem; row: PriceDraft; onChange: (row: PriceDraft) => void }) {
  const period = periodLabel(item)
  const checked = row.on ? checkPrice(item, row.text) : null
  return (
    <li className="flex min-h-16 items-center gap-3 text-label tabular-nums">
      <Checkbox
        className="flex min-h-11 min-w-0 flex-1"
        checked={row.on}
        onChange={(e) => onChange({ on: e.target.checked, text: e.target.checked ? row.text || yuanText(markedUp(item.cost, DEFAULT_PCT)) : row.text })}
        label={
          <span className="min-w-0">
            <span className="block font-semibold text-foreground">{period}</span>
            <span className="block text-muted-foreground">拿货 {money(item.cost)}</span>
          </span>
        }
      />
      <Input
        fieldClassName="w-28 flex-none"
        aria-label={`${period}售价`}
        inputMode="decimal"
        autoComplete="off"
        suffix="元"
        placeholder="没上架"
        value={row.on ? row.text : ''}
        onChange={(e) => onChange({ on: true, text: e.target.value })}
        onFocus={(e) => e.target.select()}
        aria-invalid={(checked && 'error' in checked) || undefined}
      />
      {/* 报错与利润占同一格，填错时别的不挪位 */}
      <span className="w-21 flex-none text-right" aria-live="polite">
        {checked && ('error' in checked ? <span className="text-destructive">{checked.error}</span> : <span className="text-success">赚 {formatMoney(checked.cents - item.cost)}</span>)}
      </span>
    </li>
  )
}
