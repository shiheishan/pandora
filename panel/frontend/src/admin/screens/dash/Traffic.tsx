import { useState } from 'react'
import { formatBytes } from '../../../core/format'
import { href } from '../../../core/router'
import { Segmented, Tag } from '../../../ui'
import { barPct, periodToQuery, sharePct, sinceNote } from '../../traffic/model'
import { PeriodPicker, useTrafficPeriod } from '../../traffic/PeriodPicker'
import { useNodeTraffic, useUserTraffic } from '../../traffic/queries'
import { TrafficChart } from '../../traffic/TrafficChart'
import { ArrowLink, CardError, Panel, PanelSkeleton } from './parts'
import css from './Rank.module.css'

type Who = 'nodes' | 'users'

const WHO_OPTIONS = [
  { value: 'nodes', label: '节点' },
  { value: 'users', label: '用户' },
] as const

interface Row {
  key: string
  name: string
  /** 已删除的节点没有详情页，不给链接 */
  path: string | null
  total: string
}

/** 「流量」：左边一段时间的走势，右边同一段时间的节点或用户排行 */
export function Traffic() {
  const [period, setPeriod] = useTrafficPeriod()
  const [who, setWho] = useState<Who>('nodes')
  const nodes = useNodeTraffic(period)
  const users = useUserTraffic(period, who === 'users')
  const q = who === 'nodes' ? nodes : users

  const rows: Row[] | null =
    who === 'nodes'
      ? (nodes.data?.items.map((n) => ({ key: n.node_id, name: n.display_name ?? n.name, path: n.deleted ? null : `/nodes/nodes/${encodeURIComponent(n.node_id)}`, total: n.total_bytes })) ?? null)
      : (users.data?.items.map((u) => ({ key: u.user_id, name: u.email_masked, path: `/users/list/${encodeURIComponent(u.user_id)}`, total: u.total_bytes })) ?? null)
  const note = q.data && !q.isPlaceholderData ? sinceNote(q.data) : null

  return (
    <Panel
      id="dash-traffic"
      title="流量"
      extra={<PeriodPicker value={period} shown={nodes.data} onChange={setPeriod} />}
      footer={
        <>
          <span>{note !== null && `${who === 'nodes' ? '节点流量' : '用户明细'}：${note}`}</span>
          <span className="ml-auto">
            {who === 'nodes' ? <ArrowLink to={{ module: 'nodes', tab: 'nodes' }}>全部节点</ArrowLink> : <ArrowLink to={{ module: 'users', tab: 'list' }}>全部用户</ArrowLink>}
          </span>
        </>
      }
    >
      <div className="grid lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <TrafficChart query={nodes} period={period} onPeriod={setPeriod} className="px-(--dash-pad) py-(--space-16)" />
        <div className="flex min-w-0 flex-col border-border max-lg:border-t lg:border-l">
          <div className="flex min-h-11 items-center gap-3 px-(--dash-pad) pt-2 text-label text-muted-foreground tabular-nums">
            {/* 数量在左、分段选择靠右（xiaobai 12-25）：选择钉在右端，数量的字数变了它也不挪 */}
            <span>{rows !== null && rows.length > 0 && (who === 'nodes' ? `${rows.length} 个节点` : `前 ${rows.length} 名`)}</span>
            <span className="ml-auto">
              <Segmented size="sm" label="排行对象" options={WHO_OPTIONS} value={who} onChange={setWho} />
            </span>
          </div>
          <div className={css.headerRow}>
            <span>{who === 'nodes' ? '节点' : '用户'}</span>
            <span className={css.alignRight}>流量</span>
            <span className={css.alignRight}>占比</span>
          </div>
          {/* 固定 8 行高、在里面滚：换时间段、换节点和用户时，下面的卡片不挪位 */}
          <div className="h-80 overflow-y-auto">
            {q.isError && !q.data ? (
              <CardError what="流量排行" error={q.error} onRetry={() => void q.refetch()} />
            ) : rows === null ? (
              <PanelSkeleton rows={8} height={20} />
            ) : rows.length === 0 ? (
              <p className="px-(--dash-pad) py-(--space-16) text-label text-muted-foreground">这段时间没有流量</p>
            ) : (
              <Rank rows={rows} total={BigInt(q.data!.total_bytes)} query={who === 'nodes' ? periodToQuery(period) : undefined} />
            )}
          </div>
        </div>
      </div>
    </Panel>
  )
}

/** rows 已按流量从大到小；query 带着时间段进节点详情，看到的是同一段 */
function Rank({ rows, total, query }: { rows: Row[]; total: bigint; query: ReturnType<typeof periodToQuery> | undefined }) {
  const max = BigInt(rows[0]!.total)
  return (
    <ol className={css.rankList}>
      {rows.map((row) => {
        const cells = (
          <>
            <span className={css.barNameCell}>
              <i className={css.bar} style={{ width: `${barPct(BigInt(row.total), max)}%` }} />
              <span className={css.nameText}>{row.name}</span>
              {row.path === null && <Tag className="relative ml-2">已删除</Tag>}
            </span>
            <span className={css.metricVal}>{formatBytes(row.total)}</span>
            <span className={css.percentVal}>{sharePct(BigInt(row.total), total)}</span>
          </>
        )
        return (
          <li key={row.key} className={css.rankItem}>
            {row.path === null ? <div className={css.rowLink}>{cells}</div> : <a href={href(row.path, query)} className={css.rowLink}>{cells}</a>}
          </li>
        )
      })}
    </ol>
  )
}
