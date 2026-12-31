// 弹层「统一调价」：拿货价加百分之几，改已上架的，或把没上架的套餐整批上架；要跳过哪几个套餐时再展开清单去掉

import { Segmented } from '@/components/ui/segmented'
import { formatMoney } from '../../../core/format'
import { Checkbox, Input } from '../../../ui'
import { Btn, Sheet } from '../../kit'
import { Fold } from './Fold'
import type { StorefrontItem } from './schemas'
import { batchPlans, checkPrice, markedUp, rangeText, yuanText, type BatchScope } from './storefront-logic'

const FORM = 'storefront-batch-form'
const SLIDER_MAX = 150

export interface Batch {
  pct: string
  scope: BatchScope
  /** 去掉没勾的套餐 */
  skipped: ReadonlySet<string>
  error?: string
}

export function BatchSheet({ batch, items, busy, onChange, onClose, onSave }: {
  batch: Batch | null
  items: readonly StorefrontItem[]
  busy: boolean
  onChange: (next: Batch) => void
  onClose: () => void
  onSave: (prices: Record<string, number>) => void
}) {
  const pct = batch?.pct ? Number(batch.pct) : null
  const next = (i: StorefrontItem) => markedUp(i.cost, pct ?? 0)
  const plans = batch ? batchPlans(items, batch.scope) : []
  const counts = { on: batchPlans(items, 'on').length, off: batchPlans(items, 'off').length }
  const picked = plans.filter((g) => !batch?.skipped.has(g.plan_id))
  const chosen = picked.flatMap((g) => g.items)
  const changes = pct === null ? [] : chosen.filter((i) => next(i) !== i.amount)
  const bad = changes.some((i) => 'error' in checkPrice(i, yuanText(next(i))))
  const label = pct === null ? '填加价比例' : chosen.length === 0 ? '先选要改的' : bad ? '有的档超过 ¥10000' : changes.length === 0 ? '价格没有变化' : `${batch?.scope === 'off' ? '上架' : '保存，改'} ${changes.length} 档`
  // 原来加得更多的会往下掉：想涨价的人不会料到，保存前写出来
  const drops = (i: StorefrontItem) => pct !== null && i.amount !== null && next(i) < i.amount
  const dropping = changes.filter(drops).length
  const profits = chosen.map((i) => next(i) - i.cost)
  const edit = (part: Partial<Batch>) => batch && onChange({ ...batch, error: undefined, ...part })

  return (
    <Sheet
      open={batch !== null}
      onClose={onClose}
      title="统一调价"
      dismissible={!busy}
      actions={
        <Btn type="submit" form={FORM} busy={busy} disabled={changes.length === 0 || bad}>
          {label}
        </Btn>
      }
    >
      {batch && (
        <form
          id={FORM}
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (!busy && changes.length > 0 && !bad) onSave(Object.fromEntries(changes.map((i) => [i.price_id, next(i)])))
          }}
        >
          {/* 只有一种可改时不让选 */}
          {counts.on > 0 && counts.off > 0 && (
            <Segmented
              label="改哪些套餐"
              className="flex w-full tabular-nums [&>button]:flex-1"
              value={batch.scope}
              onChange={(scope) => edit({ scope, skipped: new Set() })}
              options={[
                { value: 'on', label: `已上架的 ${counts.on} 个` },
                { value: 'off', label: `没上架的 ${counts.off} 个` },
              ]}
            />
          )}
          <p className="text-label">在拿货价上加多少，零头进到整元</p>
          <div className="flex items-center gap-3">
            <input
              type="range"
              min={0}
              max={SLIDER_MAX}
              step={5}
              value={Math.min(pct ?? 0, SLIDER_MAX)}
              onChange={(e) => edit({ pct: e.target.value })}
              aria-label="加价比例"
              aria-valuetext={`加 ${pct ?? 0}%`}
              className="h-11 min-w-0 flex-1 cursor-pointer accent-brand"
            />
            <Input
              fieldClassName="w-24"
              aria-label="加价百分比"
              inputMode="numeric"
              autoComplete="off"
              suffix="%"
              value={batch.pct}
              onChange={(e) => /^\d{0,3}$/.test(e.target.value) && edit({ pct: e.target.value })}
              onFocus={(e) => e.target.select()}
            />
          </div>
          <p className="flex min-h-5 justify-between gap-3 text-label text-foreground tabular-nums" aria-live="polite">
            {chosen.length > 0 && pct !== null && (
              <>
                <span>售价 {rangeText(chosen.map(next))}</span>
                <span className="text-success">
                  每份赚 {formatMoney(Math.min(...profits))}
                  {Math.max(...profits) > Math.min(...profits) && ` – ${formatMoney(Math.max(...profits))}`}
                </span>
              </>
            )}
          </p>
          {/* 有没有降价都留着这一行，拖滑块时下面不挪位 */}
          {batch.scope === 'on' && (
            <p className="min-h-5 text-label text-warn tabular-nums" aria-live="polite">
              {dropping > 0 && `其中 ${dropping} 档比现在便宜`}
            </p>
          )}
          {plans.length > 0 && (
            <Fold className="border-t border-border" title="套餐" hint={picked.length === plans.length ? `全部 ${plans.length} 个` : `选了 ${picked.length} / ${plans.length} 个`}>
              <Checkbox
                className="flex min-h-11 w-full"
                checked={picked.length === plans.length}
                indeterminate={picked.length > 0 && picked.length < plans.length}
                onChange={() => edit({ skipped: new Set(picked.length === plans.length ? plans.map((g) => g.plan_id) : []) })}
                label={<span className="text-foreground">全选</span>}
              />
              <ul className="divide-y divide-border border-t border-border tabular-nums">
                {plans.map((g) => (
                  <li key={g.plan_id}>
                    <Checkbox
                      className="flex min-h-11 w-full"
                      checked={!batch.skipped.has(g.plan_id)}
                      onChange={(e) => {
                        const skipped = new Set(batch.skipped)
                        if (e.target.checked) skipped.delete(g.plan_id)
                        else skipped.add(g.plan_id)
                        edit({ skipped })
                      }}
                      label={
                        <span className="flex min-w-0 flex-1 items-center gap-3 py-2">
                          <span className="min-w-0 flex-1 text-foreground wrap-anywhere">{g.plan_name}</span>
                          <span className="flex-none text-right">
                            {g.items.some(drops) && <span className="text-warn">会降价 </span>}
                            {pct !== null && rangeText(g.items.map(next))}
                          </span>
                        </span>
                      }
                    />
                  </li>
                ))}
              </ul>
            </Fold>
          )}
          {batch.error && (
            <p role="alert" className="text-label text-destructive">
              {batch.error}
            </p>
          )}
        </form>
      )}
    </Sheet>
  )
}
