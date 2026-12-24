import { QueryView, StatStrip } from '../../../ui'
import css from '../marketing/marketing.module.css'
import { useCommissionOverview } from '../marketing/queries'
import { commissionStats } from './commission-model'
import { CommissionSettings } from './CommissionSettings'

/** 佣金规则：顶上是按现在的规则攒下的四个数，下面改规则与单独设置 */
export function CommissionRules() {
  const overview = useCommissionOverview()
  return (
    <div className={css.stack}>
      <StatStrip label="佣金统计" items={overview.data ? commissionStats(overview.data) : undefined} />
      <QueryView query={overview} rows={4} isEmpty={() => false} empty={null}>
        {(data) => (
          // 数字类设置在服务端变了就换新表单；两个开关不进 key：它们选中即存，重挂会丢掉别处还没保存的输入
          <CommissionSettings
            key={`${data.rate_percent}-${data.freeze_days}-${data.min_withdraw}-${data.scope}-${data.distribution_levels.join('/')}-${data.withdraw_methods.join(',')}`}
            overview={data}
          />
        )}
      </QueryView>
    </div>
  )
}
