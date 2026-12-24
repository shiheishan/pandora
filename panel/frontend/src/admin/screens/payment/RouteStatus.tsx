import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from '@/components/ui/popover'
import type { Provider } from '../billing/queries'
import { Status } from '../../kit'
import { methodLabel } from '../billing/logic'
import { routesByUrgency, routeView, untrackedMethods } from './providers'

/** 列表里至多写几种方式，其余收进明细：聚合渠道能填到 8 种，全写会把行撑高 */
const SHOWN = 2

/** 一个渠道的收款方式：列表里只写「方式 状态」，样本、权重、最近异常点开看。React 事件会冒泡到行上，由调用方在外层拦住 */
export function RouteStatus({ provider }: { provider: Provider }) {
  const routes = routesByUrgency(provider.routes ?? [])
  const untracked = untrackedMethods(provider)
  // 后端没给表现数据时没有明细可看，只写方式名
  if (routes.length === 0) return untracked.length > 0 ? <span className="text-label text-muted-foreground">{untracked.map(methodLabel).join('、')}</span> : null
  const rest = routes.length - SHOWN + untracked.length
  return (
    <Popover>
      <PopoverTrigger
        aria-label={`${provider.display_name} 收款方式明细`}
        className="-mx-2 flex cursor-pointer flex-col items-start gap-0.5 rounded-md px-2 py-1 text-left text-label transition-colors outline-none hover:bg-sunken focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-sunken"
      >
        {routes.slice(0, SHOWN).map((r) => {
          const v = routeView(r)
          return (
            <Status key={r.method} tone={v.tone}>
              {v.method} <span className={r.state === 'healthy' ? 'text-muted-foreground' : 'font-medium'}>{v.label}</span>
            </Status>
          )
        })}
        {rest > 0 && <span className="text-muted-foreground">还有 {rest} 种</span>}
      </PopoverTrigger>
      <PopoverContent className="w-80">
        <PopoverTitle>{provider.display_name}</PopoverTitle>
        <ul className="flex flex-col divide-y divide-border">
          {routes.map((r) => {
            const v = routeView(r)
            return (
              <li key={r.method} className="flex flex-col gap-0.5 py-2 first:pt-0 last:pb-0">
                <span className="flex items-center justify-between gap-3 text-body">
                  {v.method}
                  <Status tone={v.tone}>{v.label}</Status>
                </span>
                <span className="text-muted-foreground tabular-nums">
                  {v.sample} · 分配权重 {r.weight}
                </span>
                {v.issue && <span className="break-words text-muted-foreground">{v.issue}</span>}
              </li>
            )
          })}
          {untracked.length > 0 && <li className="py-2 last:pb-0">{untracked.map(methodLabel).join('、')}：还没有收款表现</li>}
        </ul>
        <p className="text-muted-foreground">每位用户只计一次，没付款不算失败。</p>
      </PopoverContent>
    </Popover>
  )
}
