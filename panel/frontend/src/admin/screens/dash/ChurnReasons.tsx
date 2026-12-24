import { StatStrip } from '../../../ui'
import { useChurnReasons } from './queries'

const LABEL = { cant_connect: '连不上', not_needed: '暂时用不着', switched: '换了别家' } as const

/** 过期第 7 天那封召回里点的没续原因：每种几次（近 30 天 / 全部）；读失败只是不显示，不挡模板编辑 */
export function ChurnReasons() {
  const q = useChurnReasons()
  if (q.isError) return null
  return (
    <StatStrip
      label="召回邮件里的没续原因"
      count={3}
      items={q.data?.map((r) => ({ label: `没续原因 · ${LABEL[r.reason]}`, value: `近 30 天 ${r.last_30d} · 共 ${r.total}` }))}
    />
  )
}
