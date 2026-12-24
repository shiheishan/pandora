import { useState, type KeyboardEvent } from 'react'
import { cn } from '@/lib/utils'
import { failureText } from '../../../core/error-ref'
import { formatMoney } from '../../../core/format'
import { useDebounced } from '../../../core/useDebounced'
import { Btn, Num, Sheet } from '../../kit'
import { methodKey, usableMethods, usePaymentMethods } from '../common/catalog'
import { endsIntent, recallPayable, useIntentKey, usePlacedOrder } from '../common/intent'
import { useOrderPayable } from '../common/orders'
import { PaymentModal, type PayState } from '../common/PayFlow'
import { armLaunch } from '../common/pay-launch'
import { PayMethodPicker, pickMethod, SHEET_END, type PickerView } from '../common/PayMethodPicker'
import { useTopup } from './queries'
import { parseTopupAmount, TOPUP_PRESETS } from './logic'

const FEE_QUOTE_DEBOUNCE_MS = 300
const CHOICES = [...TOPUP_PRESETS, 'other'] as const
const yuan = (c: number) => (c % 100 === 0 ? `¥${c / 100}` : formatMoney(c))

export function TopupSheet({ open, onClose }: { open: boolean; onClose: () => void }) {
  const topup = useTopup()
  const intentKey = useIntentKey()
  const placed = usePlacedOrder<{ orderId: string; orderNo: string; amount: number }>()
  const payable = useOrderPayable()
  const [reopening, setReopening] = useState(false)
  const [preset, setPreset] = useState<(typeof CHOICES)[number]>(100)
  const [custom, setCustom] = useState('')
  const [methodChoice, setMethodChoice] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pay, setPay] = useState<PayState | null>(null)

  const amountText = preset === 'other' ? custom : String(preset)
  const parsed = parseTopupAmount(amountText)
  const amountCents = 'error' in parsed ? undefined : parsed.cents
  const settledAmount = useDebounced(amountText, FEE_QUOTE_DEBOUNCE_MS)
  const quotedAmount = parseTopupAmount(settledAmount)
  const methods = usePaymentMethods(!('error' in quotedAmount) ? quotedAmount.cents : undefined)
  const [view, setView] = useState<PickerView>(null)
  const ready = amountCents !== undefined && amountText === settledAmount
  // 刚换了金额、手续费还没回来：点了不算；等久了才把按钮变灰
  const waiting = amountCents !== undefined && (!ready || methods.isPending)
  const slow = useDebounced(waiting, 600)
  const method = ready ? pickMethod(methods.data, methodChoice, amountCents) : null
  const picker = <PayMethodPicker methods={ready ? methods : { ...methods, data: undefined, isPending: true }} selected={method} onSelect={(m) => setMethodChoice(methodKey(m))} amount={amountCents} sheet={{ view, setView }} />
  const list = methods.data ?? []
  const floor = list.length > 0 ? Math.max(100, Math.min(...list.map((m) => m.min_amount))) : 100
  const belowMin = !('error' in parsed) && list.length > 0 && usableMethods(list, amountCents).length === 0

  // 填错了才说：正在打字时不催，停手 300 毫秒后再判
  const amountError = preset === 'other' && custom !== '' && amountText === settledAmount && 'error' in parsed ? parsed.error : null

  function choose(v: (typeof CHOICES)[number]) {
    setPreset(v)
    setError(null)
  }
  function onChoiceKey(e: KeyboardEvent<HTMLDivElement>) {
    const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
    if (step === 0) return
    e.preventDefault()
    const next = (CHOICES.indexOf(preset) + step + CHOICES.length) % CHOICES.length
    choose(CHOICES[next]!)
    e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next]?.focus()
  }

  async function recharge() {
    const p = parseTopupAmount(amountText)
    if ('error' in p) return setError(p.error)
    if (waiting) return
    if (!method) return setError('暂无可用的支付方式')
    setError(null)
    const body = { amount: p.cents }
    setReopening(true)
    const again = await recallPayable(placed, body, (o) => payable(o.orderId)).finally(() => setReopening(false))
    const toPay = (o: { orderId: string; orderNo: string; amount: number }) => {
      armLaunch(o.orderId)
      setPay({ phase: 'redirect', ...o, method })
    }
    if (again) return toPay(again)
    topup.mutate(
      { amount: p.cents, key: intentKey.keyFor(body) },
      {
        onSuccess: (order) => {
          intentKey.reset()
          const created = { orderId: order.order_id, orderNo: order.order_no, amount: order.amount }
          placed.remember(body, created)
          toPay(created)
        },
        onError: (e) => {
          if (endsIntent(e)) intentKey.reset()
          setError(failureText(e, '充值失败，请稍后重试'))
        },
      },
    )
  }

  return (
    <>
      <Sheet open={open && pay === null} onClose={view ? () => setView(null) : onClose} title={view ?? '充值'} dismissible={!topup.isPending && !reopening}>
        {view ? <div className={SHEET_END}>{picker}</div> : (
          <div data-slot="topup" className={cn('flex flex-col gap-4 text-foreground', SHEET_END)}>
            <div className="text-center">
              {/* 选「其他」时直接在大数字上输入 */}
              <label className="inline-flex items-baseline gap-1 border-b-2 border-transparent transition-colors focus-within:border-primary">
                <span aria-hidden="true" className="text-title">
                  ¥
                </span>
                {preset === 'other' ? (
                  <input
                    autoFocus
                    inputMode="decimal"
                    autoComplete="off"
                    maxLength={8}
                    placeholder="0"
                    aria-label="其他金额（元）"
                    aria-invalid={amountError !== null || undefined}
                    aria-describedby="topup-note"
                    className="border-0 bg-transparent p-0 text-center text-figure-lg text-foreground tabular-nums outline-none placeholder:text-muted-foreground"
                    style={{ width: `${Math.max(custom.length, 2)}ch` }}
                    value={custom}
                    onChange={(e) => {
                      setCustom(e.target.value.replace(/[^\d.]/g, ''))
                      setError(null)
                    }}
                  />
                ) : (
                  <Num className="text-figure-lg">{preset}</Num>
                )}
              </label>
              <p id="topup-note" role={amountError ? 'alert' : undefined} className={cn('m-0 mt-1 text-label', amountError ? 'text-destructive' : 'text-muted-foreground')}>
                {amountError ?? '用来买套餐和续费，不能提现'}
              </p>
            </div>
            <div role="radiogroup" aria-label="充值金额" onKeyDown={onChoiceKey} className="grid grid-cols-5 gap-2">
              {CHOICES.map((v) => {
                const on = preset === v
                return (
                  <button
                    key={v}
                    type="button"
                    role="radio"
                    aria-checked={on}
                    tabIndex={on ? 0 : -1}
                    onClick={() => choose(v)}
                    className={cn(
                      'h-11 cursor-pointer rounded-xl border bg-card px-0 text-body font-medium text-foreground tabular-nums outline-none transition-colors focus-visible:ring-3 focus-visible:ring-ring/50',
                      on ? 'border-primary ring-1 ring-primary' : 'border-border hover:border-border-strong',
                    )}
                  >
                    {v === 'other' ? '其他' : `¥${v}`}
                  </button>
                )
              })}
            </div>
            {amountCents !== undefined && picker}
            {error && (
              <p className="m-0 text-label text-destructive" role="alert">
                {error}
              </p>
            )}
            <Btn tone="hot" full busy={topup.isPending || reopening} disabled={waiting ? slow : !method} onClick={() => void recharge()}>
              {belowMin ? `至少充 ${yuan(floor)}` : method ? <>充值 <Num>{formatMoney(method.total!)}</Num></> : waiting ? <>充值 <Num>{formatMoney(amountCents)}</Num></> : '充值'}
            </Btn>
          </div>
        )}
      </Sheet>
      <PaymentModal
        state={pay}
        onClose={() => {
          setPay(null)
          onClose()
        }}
        onUnpayable={placed.forget}
        onOtherMethod={() => setPay(null)}
      />
    </>
  )
}
