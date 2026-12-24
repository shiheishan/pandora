import { useChurnReasons } from '../system/queries'
import { Panel } from './parts'

const LABEL = { cant_connect: '连不上', not_needed: '暂时用不着', switched: '换了别家' } as const

/** 过期第 7 天那封召回邮件里点的没续原因：近 30 天各几次，小字是累计；读不到就不出这张卡 */
export function ChurnReasons() {
  const q = useChurnReasons()
  if (!q.data) return null
  return (
    <Panel id="dash-churn" title="没续费的原因" sub="近 30 天 · 召回邮件里点的">
      <dl className="grid grid-cols-3 divide-x divide-border">
        {q.data.map((r) => (
          <div key={r.reason} className="flex min-w-0 flex-col gap-1 px-(--space-16) py-3">
            <dt className="text-label text-muted-foreground">{LABEL[r.reason]}</dt>
            <dd className="text-heading tabular-nums">{r.last_30d}</dd>
            <dd className="text-label text-muted-foreground tabular-nums">共 {r.total}</dd>
          </div>
        ))}
      </dl>
    </Panel>
  )
}
