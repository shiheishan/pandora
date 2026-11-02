import { useNow } from '../../kit'
import type { AdminScreenProps } from '../index'
import { Commission } from '../marketing/Commission'
import { AdjustTab } from './AdjustTab'
import { ArrearsTab } from './ArrearsTab'
import { OrdersTab } from './OrdersTab'
import { ProvidersTab } from './ProvidersTab'

export default function Billing({ tab, rest }: AdminScreenProps) {
  const now = useNow()
  if (tab === 'arrears') return <ArrearsTab now={now} />
  if (tab === 'providers') return <ProvidersTab now={now} />
  if (tab === 'adjust') return <AdjustTab />
  // 地址 /billing/commission/<review|withdraw|settings>?status=open|done|all（原 /marketing/commission）
  if (tab === 'commission') return <Commission rest={rest} />
  return <OrdersTab rest={rest} now={now} />
}

