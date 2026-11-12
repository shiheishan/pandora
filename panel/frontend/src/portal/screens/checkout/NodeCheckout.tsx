import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { isApiError } from '../../../core/api'
import { href, navigate } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Empty, Skeleton } from '../../../ui'
import { usePageHead } from '../../head'
import { Btn, Sticker } from '../../kit'
import { LoadError } from '../common/Blocks'
import { methodKey, usableMethods, usePaymentMethods } from '../common/catalog'
import { Callout } from '../common/Flow'
import { endsIntent, useIntentKey } from '../common/intent'
import { useNodeShop } from '../common/nodeShop'
import { orderCreatedSchema, PAID_STATUSES, useOrder } from '../common/orders'
import { day, money, periodLabel } from '../common/purchase'
import { pickMethod } from '../common/PayFlow'
import { balanceSplit, expectation, purchaseRefusal, refusalOf, sortTiers, useQuote, type QuoteRow, type RefusalInfo } from '../common/quote'
import { Bill, Refusal } from './Bill'
import css from './Checkout.module.css'
import pay from './Pay.module.css'
import { payCopy, type ConfirmCopy } from './copy'

// ---------------------------------------------------------------------------
// 买（或续）一个独立节点：#/checkout?node=<商品>。报价、余额、付款方式都走和买套餐同一套；
// 不用优惠码；买了加进自己的订阅线路，不能赠送。完成页是 #/checkout/done/<订单>?k=node。
// ---------------------------------------------------------------------------
export function NodeConfirm({ productId, requested }: { productId: string; requested: string | null }) {
  usePageHead('购买独立节点', '/plans')
  const quote = useQuote({ action: 'node', node_product_id: productId })
  const shop = useNodeShop()
  const item = shop.data?.find((i) => i.id === productId)

  if (quote.isPending) {
    return (
      <div className={css.ck} aria-busy="true">
        <Skeleton height={320} />
        <Skeleton height={320} />
      </div>
    )
  }
  if (quote.isError) {
    const e = quote.error
    if (isApiError(e, 'conflict') && e.fields.reason === 'need_subscription') {
      return <Empty title="需要先有一份套餐" description={e.message} action={<Btn href={href('/plans')} tone="soft">去选购套餐</Btn>} />
    }
    if (purchaseRefusal(e) === 'order_pending') {
      return (
        <div className={css.page}>
          <Refusal refusal={refusalOf(e, 'order_pending')} onCleared={() => void quote.refetch()} />
        </div>
      )
    }
    if (isApiError(e, 'conflict')) {
      return <Empty title="现在不能买这个节点" description={e.message} action={<Btn href={href('/plans', { kind: 'node' })} tone="soft">回到独立节点</Btn>} />
    }
    if (isApiError(e, 'not_found')) {
      return <Empty title="这个节点已经下架了" description="去看看别的。" action={<Btn href={href('/plans', { kind: 'node' })} tone="soft">回到独立节点</Btn>} />
    }
    return <LoadError error={e} onRetry={() => void quote.refetch()} what="价格" />
  }
  if (quote.data.quotes.length === 0) {
    return <Empty title="暂时没有可买的时长" description="稍后再来看看。" action={<Btn href={href('/plans', { kind: 'node' })} tone="soft">回到独立节点</Btn>} />
  }
  return <NodePriced name={item?.name ?? '独立节点'} quote={quote.data} refetch={() => quote.refetch()} requested={requested} />
}

function pickRow(tiers: readonly QuoteRow[], requested: string | null): QuoteRow {
  return tiers.find((r) => r.price_id === requested) ?? tiers[0]!
}

function NodePriced({ name, quote, refetch, requested }: { name: string; quote: NonNullable<ReturnType<typeof useQuote>['data']>; refetch: () => Promise<unknown>; requested: string | null }) {
  const api = useApi()
  const client = useQueryClient()
  const intentKey = useIntentKey()
  const tiers = sortTiers(quote.quotes)
  const [priceId, setPriceId] = useState<string | null>(() => pickRow(tiers, requested).price_id)
  const [useBalance, setUseBalance] = useState(true)
  const [methodChoice, setMethodChoice] = useState<string | null>(null)
  const [updated, setUpdated] = useState(false)
  const [priceGone, setPriceGone] = useState(false)
  const [refusal, setRefusal] = useState<RefusalInfo | null>(null)
  const [busy, setBusy] = useState(false)

  const row = pickRow(tiers, priceId)
  const renewal = row.previous_end !== null
  const split = balanceSplit(row, useBalance)
  const methods = usePaymentMethods(split.payable > 0 ? split.payable : undefined)
  const methodList = methods.data ?? []
  const method = pickMethod(methodList, methodChoice ?? '', split.payable)
  const verb = renewal ? '续费' : '购买'
  const payText = payCopy(quote, row, split, useBalance, verb, usableMethods(methodList, split.payable).map((m) => m.label).join('、'))
  const blocked = payText.tooSmall ? payText.button : payText.needsMethod && !method ? '暂时没有能用的付款方式' : null

  const copy: ConfirmCopy = {
    title: verb,
    item: { name, facts: renewal ? '在原来的到期日上接着算' : '加进你自己的套餐' },
    verb,
    callout: renewal
      ? ['这个节点已经在你的套餐里，续费后到期日往后顺延，节点和链接都不变。']
      : ['付款后这个节点会出现在你的套餐里，在 App 里更新一下就能用；到期自动消失。', '独立非独享，套餐之外隔离使用，稳定性有保证。'],
    rows: [
      { k: '节点', v: name },
      { k: '时长', v: periodLabel(row.interval, row.interval_count) },
      ...(row.period_end ? [{ k: renewal ? '续到' : '用到', v: day(row.period_end) }] : []),
      { k: '价格', v: money(row.subtotal) },
    ],
    notes: ['购买独立节点暂不支持优惠码。', '已付款不自动退款，需要退款请提交工单。'],
  }

  const create = useMutation({
    mutationFn: ({ body, key }: { body: Record<string, unknown>; key: string }) => api.post('v1/me/node-orders', orderCreatedSchema, { body, idempotencyKey: key }),
  })

  async function submit() {
    if (blocked || !row.price_id) return
    setRefusal(null)
    setPriceGone(false)
    const body: Record<string, unknown> = { price_id: row.price_id, ...expectation(quote, row, split) }
    if (split.applied > 0) body.use_balance = split.applied
    const toPay = (orderId: string) => navigate(`/checkout/pay/${orderId}`, { query: { k: 'node', m: method ? methodKey(method) : '' } })
    setBusy(true)
    try {
      const intent = { path: 'v1/me/node-orders', body: { price_id: row.price_id, use_balance: split.applied } }
      const order = await create.mutateAsync({ body, key: intentKey.keyFor(intent) })
      intentKey.reset()
      void client.invalidateQueries({ queryKey: ['portal'] })
      if (order.status === 'fulfilled') return navigate(`/checkout/done/${order.order_id}`, { query: { k: 'node' } })
      toPay(order.order_id)
    } catch (e) {
      if (endsIntent(e)) intentKey.reset()
      const kind = purchaseRefusal(e)
      if (kind === 'quote_changed') {
        setUpdated(true)
        await refetch()
      } else if (kind === 'price_gone') {
        setPriceGone(true)
        setUpdated(false)
        setPriceId(null)
        await refetch()
      } else {
        setRefusal(refusalOf(e, kind))
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className={css.page} data-screen="confirm-node">
      <div className={css.ck}>
        <div className={css.left}>
          <div className={css.item}>
            <Sticker size="md">{copy.item!.name}</Sticker>
            <small className={css.facts}>{copy.item!.facts}</small>
          </div>
          <Callout id="what-happens">
            {copy.callout.map((line, i) => (
              <p key={i} className={css.line}>
                {line}
              </p>
            ))}
          </Callout>
          {tiers.length > 1 && (
            <>
              <h3 className={css.h3}>买多久</h3>
              <div className={css.tiers} role="radiogroup" aria-label="买多久">
                {tiers.map((r) => {
                  const on = r.price_id === row.price_id
                  return (
                    <button key={r.price_id} type="button" role="radio" aria-checked={on} tabIndex={on ? 0 : -1} className={css.tier} onClick={() => setPriceId(r.price_id)} id={`period-${r.price_id}`}>
                      <span className={css.dot} aria-hidden="true" />
                      <b>{periodLabel(r.interval, r.interval_count)}</b>
                      <small>{r.period_end ? `到 ${day(r.period_end)}` : ''}</small>
                      <span className={css.tierPrice}>{money(r.subtotal)}</span>
                    </button>
                  )
                })}
              </div>
            </>
          )}
          <ul className={css.notes}>
            {copy.notes.map((n, i) => (
              <li key={i}>{typeof n === 'string' ? n : `${n.b}${n.rest}`}</li>
            ))}
          </ul>
        </div>
        <Bill
          copy={copy}
          pay={payText}
          coupon={null}
          onUseBalance={setUseBalance}
          amount={split.payable}
          methods={methods}
          methodChoice={methodChoice}
          onMethodChoice={setMethodChoice}
          refusal={refusal}
          onRefusalCleared={() => setRefusal(null)}
          updated={updated}
          priceGone={priceGone}
          busy={busy}
          blocked={blocked}
          onSubmit={() => void submit()}
        />
      </div>
    </div>
  )
}

/** 完成页（#/checkout/done/<订单>?k=node）：付款结果 3 秒查一次、最多 2 分钟；成功后说明节点已加进订阅 */
export function NodeDone({ orderId }: { orderId: string }) {
  usePageHead('完成', '/plans')
  const [timedOut, setTimedOut] = useState(false)
  const order = useOrder(orderId, timedOut ? false : 3000)
  const client = useQueryClient()
  const paid = order.data !== undefined && PAID_STATUSES.has(order.data.status)
  useEffect(() => {
    const timer = setTimeout(() => setTimedOut(true), 120_000)
    return () => clearTimeout(timer)
  }, [])
  useEffect(() => {
    if (paid) void client.invalidateQueries({ queryKey: ['portal'] })
  }, [paid, client])

  if (order.isPending) return <Skeleton height={220} />
  if (order.isError) return <LoadError error={order.error} onRetry={() => void order.refetch()} what="订单" />
  const o = order.data
  if (!paid) {
    const closed = o.status === 'cancelled' || o.status === 'expired'
    return (
      <div className={pay.card}>
        <Empty
          bare
          title={closed ? '这单没有付成' : timedOut ? '还没收到付款结果' : '正在确认付款结果…'}
          description={closed ? '订单已经取消了，没有扣钱；如果已付款，钱会进你的钱包余额。' : timedOut ? '如果已经付了，过一会儿在订单里看看；30 分钟内没付会自动取消，不会扣钱。' : '付完一般几秒就到，这一页会自己更新。'}
          action={<Btn href={href(closed ? '/plans' : `/orders/${orderId}`)} tone="soft">{closed ? '回到选购' : '去订单里看看'}</Btn>}
        />
      </div>
    )
  }
  return (
    <div className={pay.card}>
      <Empty
        bare
        title="节点已加进你的套餐"
        description="在 App 里点一次更新，就能看到这个节点。到期后会自动消失，想继续用到期前续费就行。"
        action={<Btn href={href('/subs')} tone="primary">回到我的套餐</Btn>}
      />
    </div>
  )
}
