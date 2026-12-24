import { useApi } from '../../../shell/runtime'
import { useToast } from '../../../ui'
import { useFailure, useInvalidateNodes } from './queries'
import { adminNodeSchema, type NodeRow } from './schemas'

type SaleNode = Pick<NodeRow, 'id' | 'name' | 'row_version' | 'serving_status' | 'allow_standalone_sale'>

/** 切换节点的独立售卖资格；列表行菜单用（详情「设置」里的开关进保存条）。PATCH 只带 row_version 与开关，失败后刷新拿最新版本。 */
export function useToggleStandaloneSale() {
  const api = useApi()
  const fail = useFailure()
  const toast = useToast()
  const invalidate = useInvalidateNodes()
  return async (node: SaleNode): Promise<boolean> => {
    const next = !node.allow_standalone_sale
    try {
      await api.request(`v1/nodes/${encodeURIComponent(node.id)}`, adminNodeSchema, { method: 'PATCH', body: { row_version: node.row_version, allow_standalone_sale: next } })
      await invalidate()
      toast(`${node.name} 已${next ? '允许' : '关闭'}独立售卖`, 'ok')
      return true
    } catch (e) {
      fail(e)
      await invalidate()
      return false
    }
  }
}
