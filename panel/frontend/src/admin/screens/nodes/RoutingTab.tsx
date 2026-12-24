import { PlusSignIcon } from '@hugeicons-pro/core-stroke-rounded'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { SaveScopeProvider } from '../../../components/ui/save-scope'
import type { SaveResult } from '../../../components/ui/save-scope-logic'
import { isApiError } from '../../../core/api-error'
import { navigate } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, FilterTabs, QueryView, Toolbar, useToast } from '../../../ui'
import { PageActions } from '../../kit'
import { GroupFormModal, RouteGroupPanel } from './RouteGroupPanel'
import { ScopeRoutingEditor, type RoutingPayload } from './ScopeRouting'
import css from './nodes.module.css'
import { endsIntent, useFailure, useGlobalRouting, useIntentKey, useInvalidateNodes, useRouteGroups } from './queries'
import { globalRoutingSaved, type GlobalRouting } from './routing-schemas'

const GLOBAL = 'global'

export function RoutingTab({ rest }: { rest: readonly string[] }) {
  const groups = useRouteGroups()
  const [creating, setCreating] = useState(false)
  const picked = rest[0] ?? GLOBAL
  const current = groups.data?.find((g) => g.id === picked)
  const scope = current ? current.id : GLOBAL
  const items = [
    { value: GLOBAL, label: '全局' },
    // 成员数走 FilterTabs 的计数（与别的筛选页签同一种写法），不再拼进名字
    ...(groups.data ?? []).map((g) => ({ value: g.id, label: g.name, count: g.members.length })),
  ]

  return (
    <div className={css.stackLg}>
      <PageActions>
        <Button variant="primary" icon={PlusSignIcon} onClick={() => setCreating(true)}>
          新建路由组
        </Button>
      </PageActions>
      <Toolbar>
        <FilterTabs<string>
          label="路由范围"
          value={scope}
          items={items}
          onChange={(v) => navigate(v === GLOBAL ? '/nodes/routing' : `/nodes/routing/${v}`, { replace: true })}
        />
      </Toolbar>
      {current ? <RouteGroupPanel key={current.id} group={current} /> : <GlobalRouting />}
      {creating && (
        <GroupFormModal
          onClose={() => setCreating(false)}
          onSaved={(id) => {
            setCreating(false)
            navigate(`/nodes/routing/${id}`, { replace: true })
          }}
        />
      )}
    </div>
  )
}

function GlobalRouting() {
  const routing = useGlobalRouting()
  return (
    <QueryView query={routing} rows={6} isEmpty={() => false} empty={null}>
      {(data) => <GlobalEditor key={data.revision} data={data} />}
    </QueryView>
  )
}

function GlobalEditor({ data }: { data: GlobalRouting }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateNodes()
  const intent = useIntentKey()
  const [formError, setFormError] = useState<string | null>(null)
  // 点了发布、等着长按确认的那一份；done 把结果交回发布条
  const [confirming, setConfirming] = useState<{ body: Record<string, unknown>; done: (r: SaveResult) => void } | null>(null)

  const publish = useMutation({
    mutationFn: (body: Record<string, unknown>) => api.put('v1/nodes/routing', globalRoutingSaved, { body, idempotencyKey: intent.keyFor(body) }),
    // 等列表重取完，发布条才收起
    onSuccess: () => {
      intent.reset()
      return invalidate()
    },
    onError: (error) => {
      if (endsIntent(error)) intent.reset()
      if (isApiError(error, 'conflict') && error.fields.expected_revision) {
        toast('全局路由已被其他管理员修改，已刷新到最新（这次的修改没有发布）', 'danger')
        void invalidate()
        return
      }
      if (isApiError(error, 'conflict') || (isApiError(error) && error.status === 422)) return setFormError(Object.values(error.fields).join('；') || error.message)
      fail(error)
    },
  })

  const submit = (p: RoutingPayload) => {
    setFormError(null)
    return new Promise<SaveResult>((done) => setConfirming({ body: { expected_revision: data.revision, outbounds: p.outbounds, routes: p.routes }, done }))
  }

  return (
    <SaveScopeProvider wording={{ verb: '发布', button: '发布到全部节点', done: '已发布到全部节点' }}>
      <ScopeRoutingEditor
        outbounds={data.outbounds}
        routes={data.routes}
        emptyHint="没有全局规则。加的规则会下发到全部节点。"
        busy={publish.isPending}
        formError={formError}
        onSubmit={submit}
      />
      <ConfirmModal
        open={confirming !== null}
        title="发布路由到全部节点？"
        tone="danger"
        body={`${(confirming?.body.routes as unknown[] | undefined)?.length ?? 0} 条规则会下发到 ${data.online_nodes} 个在线节点；离线节点上线后拉到同一份。`}
        confirmLabel="发布"
        onConfirm={() => {
          setConfirming(null)
          // 错误已在 onError 里提示；没发成时改动留着
          if (confirming) void publish.mutateAsync(confirming.body).then((r) => confirming.done(`路由已发布，${r.affected_nodes} 个节点会拉到新配置`), () => confirming.done(false))
        }}
        onCancel={() => {
          setConfirming(null)
          confirming?.done(false)
        }}
      />
    </SaveScopeProvider>
  )
}
