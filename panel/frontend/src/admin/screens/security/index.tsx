import { navigate } from '../../../core/router'
import { Segmented } from '../../../ui'
import { guardBadges } from '../guard/behaviorLogic'
import { useGuardAttention } from '../guard/behaviorQueries'
import { SUBPAGES, subPageOf } from '../../modules'
import type { AdminScreenProps } from '../index'
import { AttentionBar } from '../guard/AttentionBar'
import { BehaviorTab } from '../guard/BehaviorTab'
import { CasesTab } from '../guard/CasesTab'
import { TraceTab as GuardTraceTab } from '../guard/TraceTab'
import { GeoTab } from '../guard/GeoTab'
import { ProbesTab } from '../guard/ProbesTab'
import { GuardSettingsTab } from '../guard/GuardSettingsTab'
import { ListsTab } from '../guard/ListsTab'
import { SiteTab, SubscriptionTab } from '../guard/ScopeView'
import guardCss from '../guard/guard.module.css'
import { ExemptTab } from '../defense/ExemptTab'
import { OverviewTab } from '../defense/OverviewTab'
import { RulesTab } from '../defense/RulesTab'
import { SettingsTab as NodeGuardSettingsTab } from '../defense/SettingsTab'
import { AccessTab } from './AccessTab'
import { AuditTab } from './AuditTab'
import { RiskTab } from './RiskTab'
import { SwitchesTab } from './SwitchesTab'
import { TraceTab as RankingTab } from './TraceTab'
import css from './subpages.module.css'

function body(tab: string, sub: string | null) {
  switch (`${tab}/${sub}`) {
    case 'protect/site':
      return <SiteTab />
    case 'risk/behavior':
      return <BehaviorTab />
    case 'risk/cases':
      return <CasesTab />
    case 'risk/trace':
      return <GuardTraceTab />
    case 'risk/ranking':
      return <RankingTab />
    case 'sources/geo':
      return <GeoTab />
    case 'sources/probes':
      return <ProbesTab />
    case 'sources/lists':
      return <ListsTab />
    case 'nodeguard/settings':
      return <NodeGuardSettingsTab />
    case 'nodeguard/rules':
      return <RulesTab />
    case 'nodeguard/exempt':
      return <ExemptTab />
    case 'nodeguard/overview':
      return <OverviewTab />
    case 'logs/audit':
      return <AuditTab />
    case 'logs/access':
      return <AccessTab />
    case 'settings/switches':
      return <SwitchesTab />
    case 'settings/guard':
      return <GuardSettingsTab />
    case 'risk/risk':
      return <RiskTab />
    default:
      return <SubscriptionTab />
  }
}

// 面板自己的判定（订阅防御、风险、名单）顶上放待处理条；节点防御、日志、设置不放
const WITH_ATTENTION = new Set(['protect', 'risk', 'sources'])

export default function Security({ tab, rest }: AdminScreenProps) {
  const current = tab ?? 'protect'
  const sub = subPageOf('security', current, rest)
  const subs = SUBPAGES[`security:${current}`] ?? []
  const counts = guardBadges(useGuardAttention().data).subs
  const page = body(current, sub)
  return (
    <div className={guardCss.stack}>
      {WITH_ATTENTION.has(current) && <AttentionBar />}
      {subs.length > 1 && sub && (
        <Segmented
          className={css.switch}
          size="sm"
          label="页内分类"
          value={sub}
          onChange={(next) => navigate(`/security/${current}/${next}`)}
          options={subs.map(([value, label]) => {
            const n = counts[`${current}/${value}`]
            return { value, label: n ? `${label} ${n}` : label }
          })}
        />
      )}
      {page}
    </div>
  )
}
