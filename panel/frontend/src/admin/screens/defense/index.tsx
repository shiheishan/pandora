import type { AdminScreenProps } from '../index'
import { AttentionBar } from '../guard/AttentionBar'
import { BehaviorTab } from '../guard/BehaviorTab'
import { CasesTab } from '../guard/CasesTab'
import { TraceTab } from '../guard/TraceTab'
import { GeoTab } from '../guard/GeoTab'
import { ProbesTab } from '../guard/ProbesTab'
import { GuardSettingsTab } from '../guard/GuardSettingsTab'
import { ListsTab } from '../guard/ListsTab'
import { SiteTab, SubscriptionTab } from '../guard/ScopeView'
import css from '../guard/guard.module.css'
import { ExemptTab } from './ExemptTab'
import { OverviewTab } from './OverviewTab'
import { RulesTab } from './RulesTab'
import { SettingsTab } from './SettingsTab'

// 防御中心：订阅防御、网站防御、行为判定、案件、溯源、名单、IP 归属、防御设置是面板自己的判定（guard 模块）；后面四个是节点端的扫描器防御（node 模块）
const GUARD_TABS = new Set(['sub', 'site', 'behavior', 'cases', 'trace', 'lists', 'geo', 'probes', 'guardset'])

export default function Defense({ tab }: AdminScreenProps) {
  const body = (() => {
    switch (tab) {
      case 'site':
        return <SiteTab />
      case 'behavior':
        return <BehaviorTab />
      case 'cases':
        return <CasesTab />
      case 'trace':
        return <TraceTab />
      case 'lists':
        return <ListsTab />
      case 'geo':
        return <GeoTab />
      case 'probes':
        return <ProbesTab />
      case 'guardset':
        return <GuardSettingsTab />
      case 'settings':
        return <SettingsTab />
      case 'rules':
        return <RulesTab />
      case 'exempt':
        return <ExemptTab />
      case 'overview':
        return <OverviewTab />
      default:
        return <SubscriptionTab />
    }
  })()
  // 待处理条只放在面板自己的防御页上，节点端那四页不需要
  if (tab === null || GUARD_TABS.has(tab)) {
    return (
      <div className={css.stack}>
        <AttentionBar />
        {body}
      </div>
    )
  }
  return body
}
