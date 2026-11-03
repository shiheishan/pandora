import type { AdminScreenProps } from '../index'
import { GeoTab } from '../guard/GeoTab'
import { GuardSettingsTab } from '../guard/GuardSettingsTab'
import { ListsTab } from '../guard/ListsTab'
import { SiteTab, SubscriptionTab } from '../guard/ScopeView'
import { ExemptTab } from './ExemptTab'
import { OverviewTab } from './OverviewTab'
import { RulesTab } from './RulesTab'
import { SettingsTab } from './SettingsTab'

// 防御中心：订阅防御、网站防御、名单、IP 归属、防御设置是面板自己的判定（guard 模块）；后面四个是节点端的扫描器防御（node 模块）
export default function Defense({ tab }: AdminScreenProps) {
  switch (tab) {
    case 'site':
      return <SiteTab />
    case 'lists':
      return <ListsTab />
    case 'geo':
      return <GeoTab />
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
}
