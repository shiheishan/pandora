import { useEffect, useState } from 'react'
import { href, navigate, useHashLocation } from '../../../core/router'
import { Empty } from '../../../ui'
import { usePageHead } from '../../head'
import { Btn } from '../../kit'
import { LoadError } from '../common/Blocks'
import { confirmedMethod, paymentQuery, usePaymentMethods, type PaymentMethod } from '../common/catalog'
import { isPayable, PAID_STATUSES, useCancelOrder, useOrder } from '../common/orders'
import { PayPanel, PayPanelSkeleton } from '../common/PayPanel'
import { armLaunch } from '../common/pay-launch'
import { Choose, SwitchToBalance } from '../common/PayMethodPicker'
import { placedOrders } from './logic'
import { PAGE_CARD } from './Parts'
import { ReportNotice } from '../../../shell/ReportNotice'

/** 收银台付完回跳到完成页（相对入口页解析，用户端在子路径下也成立） */
function doneReturnUrl(orderId: string, query: URLSearchParams, base = window.location.href): string {
  const q = new URLSearchParams(query)
  q.delete('m')
  q.delete('expected_total')
  const search = q.toString()
  return new URL(`./#/checkout/done/${encodeURIComponent(orderId)}${search ? `?${search}` : ''}`, base).href
}

/**
 * 付款（原型 pay）：#/checkout/pay/<订单>?m=<付款方式>&<完成页上下文>。付完自动去完成页；
 * 「换个付款方式」就在这一页重选（与订单页「去支付」同一个 Choose），选完换成新方式再发起，还是这张单。
 * 不退回确认页：那里报价会被这张没付的单拦下（409 order_pending），只剩「取消它 / 去付款」。
 */
export function Pay({ orderId }: { orderId: string }) {
  usePageHead('付款', '/orders')
  const { query } = useHashLocation()
  const order = useOrder(orderId)
  const methods = usePaymentMethods(order.data?.payable_amount)
  const cancel = useCancelOrder()
  const [choosing, setChoosing] = useState(false)
  const doneTo = () => navigate(`/checkout/done/${orderId}`, { query: Object.fromEntries([...query].filter(([k]) => k !== 'm' && k !== 'expected_total')), replace: true })
  const paid = order.data !== undefined && PAID_STATUSES.has(order.data.status)
  useEffect(() => {
    if (paid) doneTo()
  }, [paid]) // eslint-disable-line react-hooks/exhaustive-deps
  if (order.isPending || methods.isPending || paid) {
    return (
      <div className={PAGE_CARD}>
        <PayPanelSkeleton />
      </div>
    )
  }
  const failed = order.isError ? order : methods.isError ? methods : null
  if (failed) return <LoadError error={failed.error} onRetry={() => void failed.refetch()} what="订单" />
  const o = order.data!
  const method = confirmedMethod(methods.data ?? [], query, o.payable_amount)
  if (!method && isPayable(o)) return (
    <div className={PAGE_CARD}>
      <Empty title="付款方式或实付金额已变" description="请回到订单刷新后重新选择付款方式。" action={<Btn href={href(`/orders/${orderId}`)}>回订单重选</Btn>} />
    </div>
  )
  if (!isPayable(o) || !method) {
    // 还挂着待支付、但过了付款期限：给「取消这张单」，取消后回选购页（A 路：发起支付会回 409）
    const lapsed = method !== undefined && o.status === 'pending_payment'
    return (
      <div className={PAGE_CARD}>
        <ReportNotice kind={!method ? 'pay.no_method' : lapsed ? 'pay.lapsed' : 'pay.unpayable'} />
        <Empty
          title={!method ? '暂时没有能用的付款方式' : lapsed ? '这张单已超过付款期限' : '这单已经不能付了'}
          description={!method ? '稍后再试，或者在确认页打开余额付。' : lapsed ? '取消它（不会扣钱），再重新下单就行。' : '可能已经超过 30 分钟自动取消了，没有扣钱。回去重新确认一次就行。'}
          action={
            lapsed ? (
              <Btn busy={cancel.isPending} onClick={() => cancel.mutate(orderId, { onSuccess: () => navigate('/plans', { replace: true }) })}>
                取消这张单，重新下单
              </Btn>
            ) : (
              <Btn href={href('/subs')} tone="soft">
                回到我的套餐
              </Btn>
            )
          }
        />
      </div>
    )
  }
  const switchTo = (m: PaymentMethod) => navigate(`/checkout/pay/${orderId}`, { query: { ...Object.fromEntries(query), ...paymentQuery(m) }, replace: true })
  if (choosing) return (
    <div className={PAGE_CARD}>
      <Choose
        state={{ phase: 'choose', orderId, orderNo: o.order_no, amount: o.payable_amount }}
        onPick={(m) => {
          armLaunch(orderId)
          setChoosing(false)
          switchTo(m)
        }}
        onLater={() => setChoosing(false)}
      />
    </div>
  )
  return (
    <div className={PAGE_CARD}>
      <PayPanel
        key={orderId}
        orderId={orderId}
        amount={o.payable_amount}
        method={method}
        returnUrl={doneReturnUrl(orderId, query)}
        onPaid={doneTo}
        onReplaced={switchTo}
        onUnpayable={() => placedOrders.forget()}
        onOtherMethod={() => setChoosing(true)}
        afterCancel={() => navigate('/plans', { replace: true })}
        extra={<SwitchToBalance order={o} />}
      />
    </div>
  )
}
