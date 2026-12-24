import { useLayoutEffect, useRef, type RefObject } from 'react'
import { href, useHashLocation } from '../../../core/router'
import { SkeletonOf } from '@/components/ui/skeleton-of'
import { cn } from '@/lib/utils'
import { QueryView, Tag } from '../../../ui'
import { Btn } from '../../kit'
import type { CustomerScreenProps } from '../index'
import { useCategories, useTickets, type TicketRow } from './queries'
import { listTime, ticketRoute, ticketStatus } from './logic'
import { NewTicket } from './NewTicket'
import { TicketView } from './Thread'
import css from './Tickets.module.css'

export default function Tickets({ rest }: CustomerScreenProps) {
  const { query } = useHashLocation()
  const route = ticketRoute(rest, query)
  const tickets = useTickets()
  const names = useCategoryNames()
  const first = tickets.data?.[0]
  const selected = route.kind === 'ticket' ? route.id : route.kind === 'list' ? first?.id : undefined
  const ref = useRef<HTMLDivElement>(null)
  useViewportVars(ref)

  return (
    <div ref={ref} className={css.tk} data-view={route.kind === 'list' ? 'list' : 'detail'}>
      <div className={css.side}>
        <Btn full href={href('/tickets/new')}>
          ＋ 提交新工单
        </Btn>
        <div className={css.list}>
          {tickets.isPending ? (
            <SkeletonOf label="工单加载中">
              <div className="divide-y divide-border">
                {SAMPLE.map((t) => (
                  <TicketItem key={t.id} ticket={t} current={false} />
                ))}
              </div>
            </SkeletonOf>
          ) : (
            <QueryView query={tickets} empty={<div className="px-4 py-8 text-center text-label text-muted-foreground">还没有工单</div>}>
              {(rows) => (
                <nav aria-label="我的工单" className="animate-enter divide-y divide-border">
                  {rows.map((t) => (
                    <TicketItem key={t.id} ticket={t} current={route.kind !== 'new' && t.id === selected} />
                  ))}
                </nav>
              )}
            </QueryView>
          )}
        </div>
      </div>
      <div className={css.main}>
        {route.kind === 'new' ? (
          <NewTicket orderId={route.orderId} immersive />
        ) : selected ? (
          <TicketView key={selected} id={selected} category={names} immersive={route.kind === 'ticket'} />
        ) : tickets.isSuccess ? (
          // 宽屏且一张工单都没有：右侧直接给新建表单
          <NewTicket orderId={null} immersive={false} />
        ) : (
          <div className={css.th} aria-hidden="true" />
        )}
      </div>
    </div>
  )
}

/**
 * 像聊天应用那样把会话钉在屏幕里：
 * - 宽屏：量出工单区在页面里的起点（--tk-top），CSS 让它正好占满视口剩下的高度，页面本身不滚；
 * - 手机：全屏会话按可视区（visualViewport，键盘弹起时会变矮、iOS 还会平移）定位（--vv-top / --vv-h），输入框贴在键盘上沿。
 */
function useViewportVars(ref: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const vv = window.visualViewport
    let frame = 0
    const update = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        // offsetTop 累加：不受换页淡入等 transform 影响
        let top = 0
        for (let n: HTMLElement | null = el; n; n = n.offsetParent as HTMLElement | null) top += n.offsetTop
        el.style.setProperty('--tk-top', `${top}px`)
        if (vv) {
          el.style.setProperty('--vv-top', `${vv.offsetTop}px`)
          el.style.setProperty('--vv-h', `${vv.height}px`)
        }
      })
    }
    update()
    // 外壳上方的东西变高（如公告条）时 body 跟着变，重新量起点
    const ro = new ResizeObserver(update)
    ro.observe(document.body)
    window.addEventListener('resize', update)
    vv?.addEventListener('resize', update)
    vv?.addEventListener('scroll', update)
    return () => {
      cancelAnimationFrame(frame)
      ro.disconnect()
      window.removeEventListener('resize', update)
      vv?.removeEventListener('resize', update)
      vv?.removeEventListener('scroll', update)
    }
  }, [ref])
}

/** 分类 code → 名称；分类接口没回来时先显示 code */
function useCategoryNames(): (code: string) => string {
  const categories = useCategories()
  return (code) => categories.data?.find((c) => c.code === code)?.name ?? code
}

type ItemTicket = Pick<TicketRow, 'id' | 'subject' | 'status' | 'closed_reason' | 'last_reply_at' | 'last_message_author_kind'>

/** 骨架样例 */
const SAMPLE: ItemTicket[] = ['晚高峰节点丢包严重', '续费后日期没变', '链接添加到 App 失败'].map((subject) => ({
  id: subject,
  subject,
  status: 'open',
  closed_reason: null,
  last_reply_at: '2026-01-01T00:00:00Z',
  last_message_author_kind: 'user',
}))

/** 一行：标题最显眼，右边时间；第二行是状态，只有「客服已回复」上色（参考 X 的客服会话列表） */
function TicketItem({ ticket, current }: { ticket: ItemTicket; current: boolean }) {
  const status = ticketStatus(ticket, ticket.last_message_author_kind === 'agent')
  const replied = status.tone === 'info'
  return (
    <a
      data-slot="ticket-item"
      href={href(`/tickets/${ticket.id}`)}
      aria-current={current || undefined}
      className={cn(
        'block px-4 py-3.5 no-underline outline-none transition-colors hover:bg-foreground/[0.03] focus-visible:inset-ring-2 focus-visible:inset-ring-ring',
        current && 'min-[960px]:bg-foreground/[0.06] min-[960px]:shadow-[inset_3px_0_0_var(--foreground)]',
      )}
    >
      <span className="flex items-baseline gap-3">
        <b className={cn('min-w-0 flex-1 text-body wrap-anywhere', ticket.status === 'resolved' ? 'font-normal text-muted-foreground' : 'font-semibold text-foreground')}>{ticket.subject}</b>
        <time className="shrink-0 text-label text-muted-foreground tabular-nums" dateTime={ticket.last_reply_at}>
          {listTime(ticket.last_reply_at)}
        </time>
      </span>
      <span className="mt-1 block text-label text-muted-foreground">
        {replied ? <Tag tone="info">{status.label}</Tag> : status.label}
      </span>
    </a>
  )
}
