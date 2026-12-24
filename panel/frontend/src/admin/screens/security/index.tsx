import { useEffect, useState } from 'react'
import { navigate, useHashLocation } from '../../../core/router'
import { Segmented, Tabs, Toolbar } from '../../../ui'
import { Fold } from '../../kit'
import { guardBadges } from '../guard/behavior-logic'
import { useGuardAttention } from '../guard/behavior-queries'
import { useAlertCount } from './alerts-queries'
import { ADVANCED_PANES, SUBPAGES, advancedPaneOf, subPageOf } from '../../modules'
import type { AdminScreenProps } from '../index'
import { AttentionBar } from '../guard/AttentionBar'
import { BehaviorTab } from '../guard/BehaviorTab'
import { CasesTab } from '../guard/CasesTab'
import { TraceTab as GuardTraceTab } from '../guard/TraceTab'
import { GeoTab } from '../guard/GeoTab'
import { ProbesTab } from '../guard/ProbesTab'
import { GuardSettingsTab } from '../guard/GuardSettingsTab'
import { InsidersCard } from '../guard/InsidersCard'
import { ListsTab } from '../guard/ListsTab'
import { ScopeView, type ScopeViewKind } from '../guard/ScopeView'
import { WatchGroupsCard } from '../guard/WatchGroupsCard'
import guardCss from '../guard/guard.module.css'
import { ExemptTab } from '../defense/ExemptTab'
import { OverviewTab } from '../defense/OverviewTab'
import { RulesTab } from '../defense/RulesTab'
import { SettingsTab as NodeGuardSettingsTab } from '../defense/SettingsTab'
import { IPIntelTab } from '../ipintel/IPIntelTab'
import { AccessTab } from './AccessTab'
import { AlertsTab } from './AlertsTab'
import { AuditTab } from './AuditTab'
import { AuditRulesView } from './AuditRulesView'
import { HomeOverview } from './HomeOverview'
import { GatewayHistoryTab } from './GatewayHistoryTab'
import { RiskTab } from './RiskTab'
import { TraceTab as RankingTab } from './TraceTab'
import css from './subpages.module.css'

// 11-10 第五批：安全中心 4 页。待处理 = 要人处理的判定与案件；防御 = 三个范围的统计与设置；名单 = 面板与节点的名单；日志 = 两份日志。
// 「节点」分段把节点防御总览与开关放在一页。降级开关 12-24 挪到「设置 › 降级开关」。
// 12-06：防御四个子页各自太长（订阅 2173、网站 1467、节点 3188、设置 5550px，滑不到底），照设置页的做法再分一层视图，
// 内容一样不少，只是不再叠在一页；视图记在地址 ?view= 里，刷新、分享、返回都不丢。第一项是缺省视图。
const VIEWS: Readonly<Record<string, ReadonlyArray<readonly [string, string]>>> = {
  'protect/sub': [
    ['overview', '概况'],
    ['events', '最近命中的请求'],
  ],
  'protect/site': [
    ['overview', '概况'],
    ['events', '最近命中的请求'],
  ],
  'protect/node': [
    ['overview', '概况'],
    ['settings', '节点防御设置'],
  ],
  // 三张互不相干的表，12-24 起一次只看一张
  'lists/lists': [
    ['rules', '访问名单'],
    ['insiders', '内鬼名单'],
    ['watch', '观察组'],
  ],
}

function body(tab: string, sub: string | null, view: string | null) {
  if (tab === 'intel') return <IPIntelTab />
  switch (`${tab}/${sub}`) {
    case 'todo/alerts':
      return <AlertsTab />
    case 'todo/cases':
      return <CasesTab />
    case 'todo/risk':
      return <RiskTab />
    case 'todo/trace':
      return <GuardTraceTab />
    case 'protect/site':
      return <ScopeView scope="site" view={view as ScopeViewKind} />
    case 'protect/node':
      return view === 'settings' ? <NodeGuardSettingsTab /> : <OverviewTab />
    case 'protect/settings':
      return <GuardSettingsTab />
    case 'lists/rules':
      return <RulesTab />
    case 'lists/exempt':
      return <ExemptTab />
    case 'lists/lists':
      return view === 'insiders' ? <InsidersCard /> : view === 'watch' ? <WatchGroupsCard /> : <ListsTab />
    case 'logs/audit':
      return <AuditTab />
    case 'logs/access':
      return <AccessTab />
    case 'logs/history':
      return <GatewayHistoryTab />
    case 'protect/sub':
      return <ScopeView scope="subscription" view={view as ScopeViewKind} />
    default:
      return <BehaviorTab />
  }
}

// 「高级」折叠里的专业分析：地址点名时才挂载（Fold 折叠时也会挂载，这里按需渲染免得白发请求）
function advanced(tab: string, pane: string) {
  switch (`${tab}/${pane}`) {
    case 'lists/geo':
      return <GeoTab />
    case 'lists/probes':
      return <ProbesTab />
    case 'logs/ranking':
      return <RankingTab />
    case 'logs/audit-rules':
      return <AuditRulesView />
    default:
      return null
  }
}

const ADVANCED_HINT: Record<string, string> = {
  'security:lists': '按来源网络看占比、看扫描器在撞什么路径',
  'security:logs': '按 IP、订阅更新和账号看访问排行，以及各分流规则审计名的命中次数',
}

// 待处理条只放「防御」页：待处理页自己的分段上已经带着各项数字（12-24 去重，「工作台」抽屉一并删掉）。
// 待处理是安全中心的首页（缺省页签），顶上放「防御概况」（2026-11-13，用户「做第 3 步」）。

/** 「高级」折叠：地址点名某个面（#/security/logs/ranking）就展开它；用户手动开合与切面只改组件状态，不写地址。换页签或地址换面时由 key 重挂 */
function AdvancedFold({ tab, panes, fromAddress }: { tab: string; panes: ReadonlyArray<readonly [string, string]>; fromAddress: string | null }) {
  const [picked, setPicked] = useState<string | 'closed' | null>(null)
  const openPane = picked === 'closed' ? null : (picked ?? fromAddress)
  const pane = openPane != null && panes.some(([k]) => k === openPane) ? openPane : panes[0]![0]
  return (
    <Fold title="高级" hint={ADVANCED_HINT[`security:${tab}`]} open={openPane != null} onToggle={(o) => setPicked(o ? pane : 'closed')}>
      {openPane != null && (
        <div className={guardCss.stack}>
          {panes.length > 1 && (
            <Segmented
              className={css.switch}
              size="sm"
              label="高级分析"
              value={pane}
              onChange={(next) => setPicked(next)}
              options={panes.map(([value, label]) => ({ value, label }))}
            />
          )}
          {advanced(tab, pane)}
        </div>
      )}
    </Fold>
  )
}

export default function Security({ tab, rest }: AdminScreenProps) {
  const current = tab ?? 'todo'
  const sub = subPageOf('security', current, rest)
  const subs = SUBPAGES[`security:${current}`] ?? []
  const panes = ADVANCED_PANES[`security:${current}`] ?? []
  const fromAddress = advancedPaneOf('security', current, rest)
  const counts = guardBadges(useGuardAttention().data, useAlertCount()).subs
  const views = VIEWS[`${current}/${sub}`] ?? []
  const asked = useHashLocation().query.get('view')
  const view = views.some(([k]) => k === asked) ? asked : (views[0]?.[0] ?? null)
  // 降级开关原来是「防御 › 设置」的一个视图，旧地址带 ?view=switches（路径改写表认不出查询串）
  const movedToSystem = `${current}/${sub}` === 'protect/settings' && asked === 'switches'
  useEffect(() => {
    if (movedToSystem) navigate('/system/switches', { replace: true })
  }, [movedToSystem])
  if (movedToSystem) return null
  const page = body(current, sub, view)
  // 地址点名了「高级」里的某一面（如风控页的「账号综合排行」链接）：放到最前面，点过来就看得到，不用翻过整页日志
  const fold = panes.length > 0 && <AdvancedFold key={`${current}/${fromAddress ?? ''}`} tab={current} panes={panes} fromAddress={fromAddress} />
  return (
    <div className={guardCss.stack}>
      {current === 'protect' && <AttentionBar />}
      {current === 'todo' && <HomeOverview />}
      {subs.length > 1 && sub && (
        <Toolbar
          end={
            views.length > 1 && view ? (
              <Segmented
                size="sm"
                label="视图"
                value={view}
                onChange={(next) => navigate(`/security/${current}/${sub}`, { query: next === views[0]![0] ? {} : { view: next } })}
                options={views.map(([value, label]) => ({ value, label }))}
              />
            ) : undefined
          }
        >
          <Tabs
            variant="section"
            label="页内分类"
            value={sub}
            onChange={(next) => navigate(`/security/${current}/${next}`)}
            items={subs.map(([value, label]) => {
              const n = counts[`${current}/${value}`]
              return { value, label, badge: n || undefined }
            })}
          />
        </Toolbar>
      )}
      {fromAddress && fold}
      {page}
      {!fromAddress && fold}
    </div>
  )
}
