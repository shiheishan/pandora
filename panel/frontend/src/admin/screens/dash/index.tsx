import { navigate, useHashLocation } from '../../../core/router'
import { Fold } from '../../kit'
import { useAdminMe } from '../../me'
import { useNodeTraffic, useOverview } from './queries'
import { ChurnReasons } from './ChurnReasons'
import { RenewalsCard, SourcesCard } from './Growth'
import { Kpis } from './Kpis'
import { asOfText, greeting } from './logic'
import { Sales } from './Sales'
import { SetupHint } from './SetupHint'
import { SystemStatus } from './SystemStatus'
import { Tasks } from './Tasks'
import { TrafficRank } from './TrafficRank'
import { Trend } from './Trend'

// 仪表盘是无标签的落地页，不读登记表传入的 tab 与 rest（AdminScreenProps），所以不声明参数。
// 第一屏从上到下：有没有事（要处理、系统状态并排）→ 今天怎么样（数字条）→ 走势。
// 销售与续费、流量排行是分析用的，收进底部「更多数据」，点开才请求，开合记在地址上（?more=1）。
export default function Dash() {
  const overview = useOverview()
  const me = useAdminMe()
  const loc = useHashLocation()
  const more = loc.query.get('more') === '1'
  const g = greeting(new Date(), me.data)

  return (
    <div data-slot="dash" className="flex flex-col gap-4">
      {/* 上线清单的提示晚一步才有：电脑上在问候右边；手机上排到页尾，不把待办推下去 */}
      <div className="flex flex-wrap items-end justify-between gap-3 max-sm:contents">
        <div>
          <h1 className="text-title">{g.hello}</h1>
          <p className="mt-0.5 text-label text-muted-foreground tabular-nums">
            {g.date}
            {overview.data && ` · ${asOfText(new Date(overview.dataUpdatedAt))}`}
          </p>
        </div>
        <SetupHint />
      </div>
      {/* 上下排时各按各的高；并排时等高 */}
      <div className="grid gap-4 lg:grid-cols-2">
        <Tasks />
        <SystemStatus />
      </div>
      <Kpis overview={overview} />
      <Trend />
      <Fold
        title="更多数据"
        hint="销售、到期、来源、续费与没续原因、流量排行"
        open={more}
        onToggle={(open) => navigate(loc.path, { query: { more: open ? '1' : null }, replace: true })}
      >
        {more && <MoreData nodesOnline={overview.data?.nodes} />}
      </Fold>
    </div>
  )
}

/** 「更多数据」里的分析卡：只在展开时挂载，折着不发请求 */
function MoreData({ nodesOnline }: { nodesOnline: { online: number; total: number } | undefined }) {
  const nodeTraffic = useNodeTraffic()
  return (
    <>
      <Sales />
      {/* 宽屏并排：续费批次固定 12 行，左边两张短表叠起来与它差不多高 */}
      <div className="grid items-start gap-4 min-[1800px]:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-4">
          <SourcesCard />
          <ChurnReasons />
          <TrafficRank nodes={nodeTraffic} nodesOnline={nodesOnline} />
        </div>
        <RenewalsCard />
      </div>
    </>
  )
}
