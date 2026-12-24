import { useId } from 'react'
import { SaveScopeProvider, useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { useApi } from '../../../shell/runtime'
import { Card, Input, SkeletonView, Switch, useToast } from '../../../ui'
import { useNodeGrants } from '../users/grants'
import css from './detail.module.css'
import { NodeECH } from './NodeECH'
import { NodeGrants } from './NodeGrants'
import { NodeRelaysSection } from './NodeRelays'
import { NodeRouting } from './NodeRouting'
import { NodeTraffic } from './NodeTraffic'
import { MOVED_HINT, useNodeWriter, useOverwriteGuard } from './node-writer'
import { PoolPicker } from './PoolPicker'
import { settled, useEffectiveRouting, useFailure, useGlobalRouting, useNodeRouting, usePools, useRouteGroups } from './queries'
import { adminNodeSchema, type NodeRow } from './schemas'
import { joinIds, settingsBody, settingsFormFrom, splitIds, type NodeSettingsForm } from './settings-form'
import { useNodeECH, useNodeRelays } from './xb-queries'

/** 「设置」页签：整页一条保存条。中转、ECH、重置用量点了就生效，不进保存条 */
export function NodeSettings({ node, baseRate }: { node: NodeRow; baseRate: number | null }) {
  if (node.serving_status === 'retired') {
    return <p className={css.faint}>这个节点已下线，设置不能再改；需要的话直接删除。</p>
  }
  return <LoadedSettings node={node} baseRate={baseRate} />
}

/** 六块各读各的接口：等都有了结果（读失败也算）再一起画，免得先到的把下面的一次次顶走 */
function LoadedSettings({ node, baseRate }: { node: NodeRow; baseRate: number | null }) {
  const ready = settled(
    usePools(),
    useNodeRouting(node.id),
    useRouteGroups(),
    useGlobalRouting(),
    useEffectiveRouting(node.id),
    useNodeRelays(node.id),
    useNodeECH(node.id),
    useNodeGrants(node.id),
  )
  if (!ready) return <SkeletonView shape="settings" rows={6} />
  return (
    <SaveScopeProvider>
      <SettingsForm node={node} baseRate={baseRate} />
    </SaveScopeProvider>
  )
}

function SettingsForm({ node, baseRate }: { node: NodeRow; baseRate: number | null }) {
  const api = useApi()
  const fail = useFailure()
  const toast = useToast()
  const pools = usePools()
  const id = useId()
  const write = useNodeWriter(node)
  const saved = settingsFormFrom(node)
  const form = useSaveForm<NodeSettingsForm, Record<string, unknown>>({
    saved,
    build: (f, was) => settingsBody(f, was, node.serving_status === 'active'),
    send: async (body) => {
      if (moved(saved)) throw new Error(MOVED_HINT)
      await write((row_version) => api.request(`v1/nodes/${node.id}`, adminNodeSchema, { method: 'PATCH', body: { ...body, row_version } }))
    },
    fail: (e) => (e instanceof Error && e.message === MOVED_HINT ? toast(MOVED_HINT, 'danger') : fail(e)),
  })
  const moved = useOverwriteGuard(saved, form.form, form.dirty)

  return (
    <div className={css.settings}>
      <Card title="基本">
        <SettingLines>
          <SettingLine focus="node-pools" label="权限组" hint="绑了这些组的套餐能用它">
            <PoolPicker
              labelHidden
              pools={pools.data ?? []}
              value={splitIds(form.form.pools)}
              error={form.errors.pool_ids}
              disabled={form.busy}
              onChange={(next) => form.edit({ pools: joinIds(next) }, 'pool_ids')}
            />
          </SettingLine>
          <SettingLine toggle label="允许独立售卖" hint="用户可以单买这个节点">
            <Switch aria-label="允许独立售卖" {...form.toggle('allow_standalone_sale')} />
          </SettingLine>
          <SettingLine label="标签" hint="只在后台筛选和批量修改用" htmlFor={`${id}-tags`}>
            <Input id={`${id}-tags`} placeholder="用逗号分隔，最多 10 个" {...form.text('tags')} />
          </SettingLine>
        </SettingLines>
      </Card>
      <NodeTraffic node={node} baseRate={baseRate} form={form} />
      <NodeRouting nodeId={node.id} write={write} />
      <NodeRelaysSection node={node} relayOnly={form.toggle('relay_only')} />
      <NodeECH node={node} />
      <Card title="单独授权的用户">
        <NodeGrants nodeId={node.id} />
      </Card>
    </div>
  )
}
