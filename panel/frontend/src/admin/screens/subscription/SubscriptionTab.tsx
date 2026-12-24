import { useId } from 'react'
import { SaveScopeProvider, useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { useApi } from '../../../shell/runtime'
import { Card, Input, QueryView, Reveal, Select, Switch } from '../../../ui'
import {
  extrasFormFrom,
  extrasSaveBody,
  IMPORT_GUARD_OPTIONS,
  subscriptionExtrasSchema,
  type SubscriptionExtras,
} from './subscription'
import { useFailure, useInvalidateSubscription, useSubscriptionExtras } from './subscription-queries'
import { ClashMetaDNS } from './ClashMetaDNS'
import { CoverHosts } from './CoverHosts'
import { DohKeys } from './DohKeys'
import { HostRewrites } from './HostRewrites'
import { ImportStats } from './ImportStats'
import { InactivityPause } from './InactivityPause'
import { RuleGroups } from './RuleGroups'
import { SubscriptionDomains } from './SubscriptionDomains'
import { SubscriptionTemplates } from './SubscriptionTemplates'
import css from './subscription.module.css'

// 四个页签（modules.ts）：下发设置 = 订阅内容长什么样；模板与域名 = 链接用哪个域名、给谁什么格式；
// 节点地址 = 伪装域名、替换映射、DoH 密钥（都管订阅里节点地址写什么）；导入页 = 浏览器打开订阅链接时的统计。
// 前两个页签的设置共用一条保存条；域名、映射、密钥这些逐条增删的列表仍然点了就生效
export function SubscriptionTab({ tab }: { tab: string | null }) {
  switch (tab) {
    case 'templates':
      return (
        <SaveScopeProvider>
          <div className={css.stack}>
            <SubscriptionDomains />
            <ClashMetaDNS />
            <SubscriptionTemplates />
          </div>
        </SaveScopeProvider>
      )
    case 'cover':
      return (
        <div className={css.stack}>
          <CoverHosts />
          <RewritesSection />
          <DohKeys />
        </div>
      )
    case 'import':
      return <ImportStats />
    default:
      return (
        <SaveScopeProvider>
          <div className={css.stack}>
            <ExtrasSection />
            <RuleGroups />
            <InactivityPause />
          </div>
        </SaveScopeProvider>
      )
  }
}

function ExtrasSection() {
  const settings = useSubscriptionExtras()
  return (
    <QueryView query={settings} rows={4} empty={null}>
      {(saved) => <ExtrasFormView saved={saved} />}
    </QueryView>
  )
}

function RewritesSection() {
  const settings = useSubscriptionExtras()
  return (
    <QueryView query={settings} rows={3} empty={null}>
      {(saved) => <HostRewrites list={saved.host_rewrites} />}
    </QueryView>
  )
}

function ExtrasFormView({ saved }: { saved: SubscriptionExtras }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateSubscription()
  const id = useId()
  const form = useSaveForm({
    saved: extrasFormFrom(saved),
    build: (f) => extrasSaveBody(f, saved),
    send: async (body: Partial<SubscriptionExtras>) => {
      await api.post('v1/settings/subscription', subscriptionExtrasSchema, { body })
      await invalidate()
    },
    fail,
  })
  const guard = form.form.importGuard

  return (
    <>
      <Card title="订阅内容" flush aria-label="订阅内容">
        <SettingLines>
          <SettingLine toggle label="显示流量与到期" hint="节点列表最前面加几条只看不连的信息节点">
            <Switch aria-label="显示流量与到期" {...form.toggle('infoNodes')} />
          </SettingLine>
          <SettingLine toggle label="节点名前加协议" hint="如 [vless] 香港 01">
            <Switch aria-label="节点名前加协议" {...form.toggle('protocolPrefix')} />
          </SettingLine>
          <SettingLine
            toggle
            label="Clash Meta 用 fake-ip"
            hint={saved.clash_meta_dns !== '' ? '已填自定义 DNS，这个开关不起作用' : '防 DNS 泄漏，少数手机 App 可能联网异常'}
          >
            <Switch aria-label="Clash Meta 用 fake-ip" {...form.toggle('clashFakeIP')} />
          </SettingLine>
        </SettingLines>
      </Card>
      <Card title="拉取与导入" flush aria-label="拉取与导入">
        <SettingLines>
          <SettingLine label="每条链接拉取上限" htmlFor={`${id}-limit`}>
            <Input id={`${id}-limit`} suffix="次/小时" inputMode="numeric" {...form.text('fetchLimit', 'fetch_limit_per_hour')} />
          </SettingLine>
          <SettingLine label="订阅防泄露" hint="第三方客户端只在用户点添加后可导入">
            <Select aria-label="订阅防泄露" options={IMPORT_GUARD_OPTIONS} {...form.text('importGuard', 'import_guard')} />
          </SettingLine>
          <Reveal open={guard !== 'off'}>
            <SettingLine label="导入窗口" hint={guard === 'first' ? '没人导入时也到点关' : undefined} htmlFor={`${id}-minutes`}>
              <Input id={`${id}-minutes`} suffix="分钟" inputMode="numeric" {...form.text('importMinutes', 'import_guard_minutes')} />
            </SettingLine>
          </Reveal>
          <SettingLine label="短链转换网站" hint="导入失败时在导入页推荐" htmlFor={`${id}-short`}>
            <Input id={`${id}-short`} inputMode="url" placeholder="https://" {...form.text('shortlink', 'import_shortlink_url')} />
          </SettingLine>
          <SettingLine label="导入页 Telegram 群" htmlFor={`${id}-tg`}>
            <Input id={`${id}-tg`} inputMode="url" placeholder="https://t.me/" {...form.text('telegram', 'import_telegram_url')} />
          </SettingLine>
        </SettingLines>
      </Card>
    </>
  )
}
