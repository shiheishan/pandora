import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button } from '../../../ui'
import { useFailure, useInvalidateNodes } from './queries'
import { adminNodeSchema, type NodeRow } from './schemas'

/** 节点只控制售卖资格，价格与销售规则留在所属套餐。 */
export function StandaloneSale({ node }: { node: Pick<NodeRow, 'id' | 'name' | 'row_version' | 'serving_status' | 'allow_standalone_sale'> }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateNodes()
  const [busy, setBusy] = useState(false)
  const toggle = async () => {
    setBusy(true)
    try {
      await api.request(`v1/nodes/${encodeURIComponent(node.id)}`, adminNodeSchema, { method: 'PATCH', body: { row_version: node.row_version, allow_standalone_sale: !node.allow_standalone_sale } })
      await invalidate()
    } catch (e) {
      fail(e)
      await invalidate()
    } finally { setBusy(false) }
  }
  return <Button size="xs" variant="link" busy={busy} disabled={node.serving_status === 'retired'} aria-label={`${node.name} ${node.allow_standalone_sale ? '关闭' : '允许'}独立售卖`} onClick={() => void toggle()}>{node.allow_standalone_sale ? '独立售卖已开' : '允许独立售卖'}</Button>
}
