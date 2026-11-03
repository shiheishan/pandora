import type { AdminScreenProps } from '../index'
import { SignupGrowth } from '../users/SignupGrowth'
import { SignupSecurity } from '../users/SignupSecurity'
import { Coupons } from './Coupons'
import { Gifts } from './Gifts'

/**
 * 地址：/marketing/coupons[/<券 id>]?status=active|paused、/marketing/gifts/<视图>[/<批次 id>]、
 * /marketing/signup、/marketing/protect（注册防护，原 /security/signup）。佣金与提现已挪到 /billing/commission。
 */
export default function Marketing({ tab, rest }: AdminScreenProps) {
  if (tab === 'gifts') return <Gifts rest={rest} />
  if (tab === 'signup') return <SignupGrowth />
  if (tab === 'protect') return <SignupSecurity />
  return <Coupons rest={rest} />
}
