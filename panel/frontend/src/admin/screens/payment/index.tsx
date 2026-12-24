import { useNow } from '../../kit'
import type { AdminScreenProps } from '../index'
import { CommissionRules } from './CommissionRules'
import { ProvidersTab } from './ProvidersTab'
import { ReviewEntries } from './ReviewEntries'
import { Withdrawals } from './Withdrawals'

// 支付模块（11-10 从「订单与收款」拆出）；页面都在本目录（12-07 从 billing/ 与 marketing/ 搬来），与订单、营销共用的 api、model、logic、queries、schemas 与样式仍在原处。
// 地址 /payment/providers、/payment/withdraw?status=done|all、/payment/review、/payment/rules；12-24 起佣金三块各是一个页签，旧地址 /payment/commission/… 由 LEGACY_TABS 改写。
export default function Payment({ tab }: AdminScreenProps) {
  const now = useNow()
  if (tab === 'withdraw') return <Withdrawals />
  if (tab === 'review') return <ReviewEntries />
  if (tab === 'rules') return <CommissionRules />
  return <ProvidersTab now={now} />
}
