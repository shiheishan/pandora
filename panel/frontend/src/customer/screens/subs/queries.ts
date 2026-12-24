import { useMutation, useQueryClient } from '@tanstack/react-query'
import { noContent } from '../../../core/api'
import { useApi } from '../../../shell/runtime'
import { SUBSCRIPTIONS_KEY, type Subscription } from '../../queries'
import { orderBy } from './logic'

// ---------------------------------------------------------------------------
// PATCH v1/me/subscriptions/{id} {label}（设计稿 2.8）：空串或 null 清除；同一用户下不分大小写唯一，
// 撞名 409；不合规 422 fields.label。不幂等、不推进节点纪元。响应 {label, client_name}
// ---------------------------------------------------------------------------
import { renameSchema } from './schemas'

export function useRename() {
  const api = useApi()
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ id, label }: { id: string; label: string }) => api.request(`v1/me/subscriptions/${encodeURIComponent(id)}`, renameSchema, { method: 'PATCH', body: { label: label.trim() || null } }),
    onSuccess: () => void client.invalidateQueries({ queryKey: SUBSCRIPTIONS_KEY }),
  })
}

// POST v1/me/subscriptions/{id}/resume（12-08）：只能恢复长期未用被系统暂停的；204，不是这种暂停回 409
export function useResume() {
  const api = useApi()
  const client = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post(`v1/me/subscriptions/${encodeURIComponent(id)}/resume`, noContent),
    onSuccess: () => void client.invalidateQueries({ queryKey: SUBSCRIPTIONS_KEY }),
  })
}

// PUT v1/me/subscriptions/order {ids}：自己几份的顺序，整份覆盖，同值重发无副作用；204。
// 顺序存在账号上，换设备、换浏览器打开还是它。scope 让连着拖几次时按先后一个个发，最后一次说了算
export function useSaveOrder() {
  const api = useApi()
  const client = useQueryClient()
  return useMutation({
    scope: { id: 'subscriptions-order' },
    mutationFn: (ids: string[]) => api.put('v1/me/subscriptions/order', noContent, { body: { ids } }),
    onSuccess: async (_, ids) => {
      await client.cancelQueries({ queryKey: SUBSCRIPTIONS_KEY, exact: true })
      client.setQueryData<{ subscriptions: Subscription[] }>(SUBSCRIPTIONS_KEY, (old) => old && { ...old, subscriptions: orderBy(old.subscriptions, ids) })
    },
    onSettled: () => void client.invalidateQueries({ queryKey: SUBSCRIPTIONS_KEY }),
  })
}
