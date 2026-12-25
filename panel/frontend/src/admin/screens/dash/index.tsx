import { navigate, useHashLocation } from '../../../core/router'
import { Fold } from '../../kit'
import { useAdminMe } from '../../me'
import { useOverview } from './queries'
import { ChurnReasons } from './ChurnReasons'
import { RenewalsCard, SourcesCard } from './Growth'
import { Kpis } from './Kpis'
import { asOfText, greeting } from './logic'
import { Sales } from './Sales'
import { SetupHint } from './SetupHint'
import { SystemStatus } from './SystemStatus'
import { Tasks } from './Tasks'
import { Traffic } from './Traffic'
import { Trend } from './Trend'

// 仪表盘是无标签的落地页，不读登记表传入的 tab 与 rest（AdminScreenProps），所以不声明参数。
// 从上到下：今天的数字 → 有没有事（要处理、系统状态并排）→ 收入与注册的走势 → 流量。
// 销售与续费是隔段时间才看的，收在底部，点开才请求，开合记在地址上（?more=1）。
export default function Dash() {
  const overview = useOverview()
  const me = useAdminMe()
  const loc = useHashLocation()
  const more = loc.query.get('more') === '1'
  const g = greeting(new Date(), me.data)

  return (
    <div data-slot="dash" className="flex flex-col gap-8">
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
      <Kpis overview={overview} />
      {/* 上下排时各按各的高；并排时等高 */}
      <div className="grid gap-x-12 gap-y-8 lg:grid-cols-2">
        <Tasks />
        <SystemStatus />
      </div>
      <Trend />
      <Traffic />
      <Fold
        title="销售与续费"
        hint="收入构成、到期、来源、续费与没续原因"
        open={more}
        onToggle={(open) => navigate(loc.path, { query: { ...Object.fromEntries(loc.query), more: open ? '1' : null }, replace: true })}
      >
        {more && <SalesData />}
      </Fold>
    </div>
  )
}

/** 「销售与续费」里的分析卡：只在展开时挂载，折着不发请求 */
function SalesData() {
  return (
    <>
      <Sales />
      {/* 宽屏并排：续费批次固定 12 行，左边两张短表叠起来 */}
      <div className="grid items-start gap-4 min-[1800px]:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-4">
          <SourcesCard />
          <ChurnReasons />
        </div>
        <RenewalsCard />
      </div>
    </>
  )
}
