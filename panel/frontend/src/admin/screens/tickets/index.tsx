import { useCallback, useState } from 'react'
import { href, navigate, useHashLocation } from '../../../core/router'
import type { AdminScreenProps } from '../index'
import { Detail } from './Detail'
import { drawerOf, ticketQuery, type TicketDrawer } from './drawer'
import { isFilter, neighbors, queueParams, type QueueFilter } from './logic'
import { useTicketQueue } from './queries'
import { Queue } from './Queue'
import { TicketSettingsDialog } from './TicketSettingsDialog'
import css from './Tickets.module.css'

export default function Tickets({ rest }: AdminScreenProps) {
  const location = useHashLocation()
  const [settings, setSettings] = useState(false)
  const rawFilter = location.query.get('f')
  const filter: QueueFilter = isFilter(rawFilter) ? rawFilter : 'active'
  const q = location.query.get('q') ?? ''
  const selected = rest[0] ?? null

  // 筛选与搜索回写地址（replace，不留历史），保留当前选中的工单
  const setQuery = useCallback(
    (next: { f?: QueueFilter; q?: string }) => {
      const f = next.f ?? filter
      navigate(selected ? `/tickets/${encodeURIComponent(selected)}` : '/tickets', {
        replace: true,
        query: { f: f === 'active' ? undefined : f, q: next.q ?? q },
      })
    },
    [filter, q, selected],
  )

  // 上一张 / 下一张：与左栏同一份队列（同一个查询，不多发请求）。记住选中工单在队列里的位置，
  // 它解决后从队列消失时，下一张就是补到这个位置上的那张
  const params = queueParams(filter, q)
  const listKey = `${filter}|${q}`
  const tickets = useTicketQueue(params).data?.pages.flatMap((p) => p.tickets) ?? []
  const at = tickets.findIndex((t) => t.id === selected)
  const [last, setLast] = useState({ key: listKey, at: -1 })
  if (last.key !== listKey || (at >= 0 && last.at !== at)) setLast({ key: listKey, at })
  const near = neighbors(tickets, selected, last.key === listKey ? last.at : -1)
  const ticketHref = (id: string | undefined) => (id ? href(`/tickets/${encodeURIComponent(id)}`, { f: filter === 'active' ? undefined : filter, q: q || undefined }) : null)

  const backHref = href('/tickets', { f: filter === 'active' ? undefined : filter, q: q || undefined })

  // 用户 / 订单抽屉：打开靠链接（留历史，浏览器后退即关上），换页签与关上回写地址（replace）
  const drawer = drawerOf(location.query)
  const base = { f: filter === 'active' ? undefined : filter, q }
  const drawerHref = (d: TicketDrawer) => href(`/tickets/${encodeURIComponent(selected ?? '')}`, ticketQuery(base, d))
  const setDrawer = (d: TicketDrawer | null) => {
    if (selected) navigate(`/tickets/${encodeURIComponent(selected)}`, { replace: true, query: ticketQuery(base, d) })
  }

  return (
    <div className={`${css.screen} ${selected ? css.pickDetail : css.pickList}`}>
      <Queue
        filter={filter}
        query={q}
        params={params}
        selected={selected}
        onFilter={(f) => setQuery({ f })}
        onSearch={(text) => setQuery({ q: text })}
        onOpenSettings={() => setSettings(true)}
      />
      <Detail id={selected} backHref={backHref} prevHref={ticketHref(near.prev?.id)} nextHref={ticketHref(near.next?.id)} drawer={drawer} drawerHref={drawerHref} onDrawer={setDrawer} />
      <TicketSettingsDialog open={settings} onClose={() => setSettings(false)} />
    </div>
  )
}

