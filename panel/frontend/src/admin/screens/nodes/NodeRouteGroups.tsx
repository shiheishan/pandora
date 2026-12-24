import { useState } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine } from '../../../components/ui/setting-line'
import { href } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { QueryView, Tag, useToast } from '../../../ui'
import { Fold } from '../../kit'
import { ruleSummary, sourceLabel } from './routing'
import x from './infra.module.css'
import { MOVED_HINT, useOverwriteGuard, type NodeWriter } from './node-writer'
import css from './nodes.module.css'
import { PoolPicker } from './PoolPicker'
import { useEffectiveRouting, useFailure, useRouteGroups } from './queries'
import { routingSaved, type NodeRouting, type Route, type RouteGroupRef } from './routing-schemas'
import { joinIds, splitIds } from './settings-form'

/** 所属路由组：进整页的保存条，单独一个接口 */
export function NodeGroupMembership({ nodeId, write, current, latest }: { nodeId: string; write: NodeWriter; current: readonly RouteGroupRef[]; latest: () => Promise<NodeRouting> }) {
  const api = useApi()
  const fail = useFailure()
  const groups = useRouteGroups()
  const toast = useToast()
  const saved = { groups: joinIds(current.map((g) => g.id)) }
  const form = useSaveForm({
    saved,
    build: (f, was) => (f.groups === was.groups ? null : { body: splitIds(f.groups) }),
    send: async (group_ids) => {
      const now = await latest()
      if (moved({ groups: joinIds(now.groups.map((g) => g.id)) })) throw new Error(MOVED_HINT)
      await write(() => api.put(`v1/nodes/${nodeId}/route-groups`, routingSaved, { body: { row_version: now.row_version, group_ids } }))
    },
    fail: (e) => (e instanceof Error && e.message === MOVED_HINT ? toast(MOVED_HINT, 'danger') : fail(e)),
  })
  const moved = useOverwriteGuard(saved, form.form, form.dirty)
  const error = Object.entries(form.errors)
    .filter(([k]) => k !== 'row_version')
    .map(([, text]) => text)
    .join('；')

  return (
    <SettingLine
      label="所属路由组"
      hint={
        <a href={href('/nodes/routing')}>管理路由组</a>
      }
    >
      <PoolPicker
        labelHidden
        label="所属路由组"
        emptyText="还没有路由组"
        pools={(groups.data ?? []).map((g) => ({ id: g.id, name: g.name, status: 'active' }))}
        value={splitIds(form.form.groups)}
        error={error}
        disabled={form.busy}
        onChange={(next) => {
          form.clearErrors()
          form.edit({ groups: joinIds(next) })
        }}
      />
    </SettingLine>
  )
}

/** 节点私有、路由组、全局合并后下发给节点的规则：核对时才看，缺省收起 */
export function EffectivePreview({ nodeId }: { nodeId: string }) {
  const preview = useEffectiveRouting(nodeId)
  const [open, setOpen] = useState(false)
  return (
    <Fold title="实际生效的规则" hint={preview.data && `${preview.data.routes.length} 条，已合并路由组与全局`} open={open} onToggle={setOpen}>
      <QueryView query={preview} rows={3} isEmpty={() => false} empty={null}>
        {(data) => (
          <div className={css.stack}>
            {data.routes.length === 0 ? (
              <span className={css.faint}>没有生效规则，节点保持默认直出。</span>
            ) : (
              <div>
                {data.routes.map((r, i) => (
                  <div key={i} className={x.builtin}>
                    <span className={`${css.mono} ${css.faint}`}>{i + 1}</span>
                    <span className={x.builtinName}>{ruleSummary(routeToRule(r.matcher, r.outbound))}</span>
                    <span className={css.mono}>→ {r.outbound}</span>
                    {r.audit ? <Tag tone="neutral">审计 {r.audit}</Tag> : null}
                    <Tag tone="neutral">{sourceLabel(r.source)}</Tag>
                  </div>
                ))}
              </div>
            )}
            {data.outbounds.length > 0 && (
              <div>
                {data.outbounds.map((o) => (
                  <div key={o.tag} className={x.builtin}>
                    <span className={`${x.builtinName} ${css.mono}`}>{o.tag}</span>
                    <span className={`${css.mono} ${css.faint}`}>{o.type}</span>
                    <Tag tone="neutral">{sourceLabel(o.source)}</Tag>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </QueryView>
    </Fold>
  )
}

/** 预览里的规则只有 matcher 与出站，补成 Route 形状好复用 ruleSummary */
const routeToRule = (matcher: Record<string, unknown>, outbound: string): Route => ({ priority: 0, matcher, outbound_tag: outbound, enabled: true, note: '', audit: '' })
