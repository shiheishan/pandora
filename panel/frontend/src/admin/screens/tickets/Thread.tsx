import { ArrowDown01Icon, ArrowTurnBackwardIcon, Copy01Icon, PencilEdit02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { memo, useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger } from '@/components/ui/context-menu'
import { cn } from '@/lib/utils'
import { copyText } from '../../../core/clipboard'
import { Empty, useToast } from '../../../ui'
import { AttachmentView } from './AttachmentView'
import { canRevise, useMessageActions } from './MessageActions'
import type { Message, TicketDetail } from './queries'
import { autoReplyText, messageView, systemText, threadDays } from './logic'

/** 离底部这么近就算「正在看最新的」：来了新消息跟着走，再远就不动，只提示有新消息 */
const NEAR_BOTTOM = 80

/**
 * 对话记录。外层是 column-reverse 的滚动容器：起点就在最底下，回复框变高、窗口变矮时最后一条也一直贴着底，
 * 不用脚本去滚。消息操作在右键菜单里（触屏长按，键盘 Tab 到最后一条、上下键选、回车打开），整段对话共用一个菜单。
 */
export function Thread({ t, now }: { t: TicketDetail; now: Date }) {
  const toast = useToast()
  const actions = useMessageActions(t.id)
  const scroller = useRef<HTMLDivElement>(null)
  const last = t.messages.at(-1)
  const seen = useRef(last?.id)
  const [unseen, setUnseen] = useState(false)

  const toBottom = () => scroller.current?.scrollTo({ top: 0 })
  useEffect(() => {
    if (!last || seen.current === last.id) return
    seen.current = last.id
    // column-reverse 里 scrollTop 从底部的 0 往上是负数
    if (last.author_kind === 'agent' || -(scroller.current?.scrollTop ?? 0) < NEAR_BOTTOM) toBottom()
    else setUnseen(true)
  }, [last])

  // 按下时先记住指着哪一条，菜单真打开了才算数（触屏上按一下就滚走的不算）
  const pressed = useRef<{ message: Message; bubble: HTMLElement } | null>(null)
  const [menu, setMenu] = useState<{ message: Message; selected: string } | null>(null)
  const [menuOpen, setMenuOpen] = useState(false)
  // 右键会让有的系统自动选中一个词，所以在按下的那一刻取选中的字；用一次就清掉，键盘打开时不会捡到旧的
  const selected = useRef('')
  // 看图层也在气泡里面，里头的右键和长按不归这个菜单
  const inViewer = (node: EventTarget) => node instanceof Element && node.closest('dialog') !== null
  const locate = (node: EventTarget): boolean => {
    const bubble = node instanceof Element && !inViewer(node) ? node.closest<HTMLElement>('[data-msg]') : null
    const message = bubble && t.messages.find((m) => m.id === bubble.dataset.msg)
    pressed.current = bubble && message ? { message, bubble } : null
    return pressed.current !== null
  }
  const copy = async (text: string) => {
    if (await copyText(text)) toast('已复制')
    else toast('复制失败，请手动选中复制', 'danger')
  }

  return (
    <div className="relative flex min-h-0 flex-1 flex-col bg-sunken">
      <ContextMenu
        open={menuOpen}
        onOpenChange={(open) => {
          if (open && pressed.current) {
            setMenu({ message: pressed.current.message, selected: selected.current })
            selected.current = ''
          }
          setMenuOpen(open)
        }}
      >
        <ContextMenuTrigger
          ref={scroller}
          role="log"
          aria-label="对话记录"
          className="flex min-h-0 flex-1 flex-col-reverse overflow-y-auto overscroll-contain px-4 max-sm:px-3"
          onPointerDownCapture={(e) => {
            const sel = window.getSelection()
            const bubble = e.target instanceof Element ? e.target.closest('[data-msg]') : null
            selected.current = sel && bubble?.contains(sel.anchorNode) ? sel.toString().trim() : ''
          }}
          onContextMenu={(e) => {
            if (!locate(e.target)) e.preventBaseUIHandler()
            // 大图上留着浏览器自己的菜单（图片另存为）：Base UI 在 document 上把整片区域的都拦了，别让它听到
            if (inViewer(e.target)) e.stopPropagation()
          }}
          onTouchStart={(e) => {
            if (!locate(e.target)) e.preventBaseUIHandler()
          }}
          onKeyDown={onThreadKey}
          onScroll={(e) => {
            if (unseen && -e.currentTarget.scrollTop < NEAR_BOTTOM) setUnseen(false)
          }}
        >
          <div className="flex flex-col gap-4 py-4">
            {t.messages.length === 0 && <Empty bare title="还没有消息" description="用户的第一条描述会出现在这里。" />}
            {threadDays(t.messages, now).map((day) => (
              <section key={day.key} aria-label={day.label} className="flex flex-col">
                <span className="mb-1 self-center rounded-full border border-border bg-card px-2.5 py-0.5 text-label text-muted-foreground">
                  {day.label}
                </span>
                {day.rows.map((row) => (
                  <Bubble
                    key={row.message.id}
                    m={row.message}
                    first={row.first}
                    last={row.last}
                    active={menuOpen && menu?.message.id === row.message.id}
                    tabbable={row.message.id === last?.id}
                    userEmail={t.user_email}
                    ticketId={t.id}
                  />
                ))}
              </section>
            ))}
          </div>
        </ContextMenuTrigger>
        {menu && (
          <ContextMenuContent aria-label="消息操作" finalFocus={() => pressed.current?.bubble ?? true}>
            {menu.selected && (
              <ContextMenuItem onClick={() => void copy(menu.selected)}>
                <HugeiconsIcon icon={Copy01Icon} size={16} strokeWidth={1.6} aria-hidden />
                复制选中的文字
              </ContextMenuItem>
            )}
            {menu.message.body && (
              <ContextMenuItem onClick={() => void copy(menu.message.body)}>
                <HugeiconsIcon icon={Copy01Icon} size={16} strokeWidth={1.6} aria-hidden />
                {menu.selected ? '复制整条' : '复制'}
              </ContextMenuItem>
            )}
            {canRevise(menu.message) && (
              <>
                <ContextMenuItem onClick={() => actions.open('edit', menu.message)}>
                  <HugeiconsIcon icon={PencilEdit02Icon} size={16} strokeWidth={1.6} aria-hidden />
                  编辑
                </ContextMenuItem>
                <ContextMenuItem danger onClick={() => actions.open('withdraw', menu.message)}>
                  <HugeiconsIcon icon={ArrowTurnBackwardIcon} size={16} strokeWidth={1.6} aria-hidden />
                  撤回
                </ContextMenuItem>
              </>
            )}
          </ContextMenuContent>
        )}
      </ContextMenu>
      {unseen && (
        <button
          type="button"
          onClick={toBottom}
          className="absolute bottom-3 left-1/2 flex h-8 -translate-x-1/2 cursor-pointer items-center gap-1 rounded-full border border-border-strong bg-card px-3 text-label text-foreground shadow-[var(--popover-shadow)] hover:bg-sunken"
        >
          <HugeiconsIcon icon={ArrowDown01Icon} size={14} strokeWidth={1.6} aria-hidden />
          有新消息
        </button>
      )}
      {actions.dialogs}
    </div>
  )
}

/** 焦点在某条消息上时：上下键换一条，回车或空格打开它的菜单（系统的菜单键、Shift+F10 本来就会触发 contextmenu） */
function onThreadKey(e: KeyboardEvent<HTMLDivElement>) {
  const el = e.target as HTMLElement
  if (!el.matches('[data-msg]')) return
  if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
    e.preventDefault()
    const all = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-msg]')]
    all[all.indexOf(el) + (e.key === 'ArrowUp' ? -1 : 1)]?.focus()
  } else if (e.key === 'Enter' || e.key === ' ') {
    e.preventDefault()
    const box = el.getBoundingClientRect()
    el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: box.left + 12, clientY: Math.min(box.bottom, window.innerHeight) - 8 }))
  }
}

/**
 * 一条消息。时间在气泡里右下角：末行放得下就并在末行，放不下另起一行。同一个人连着发的靠拢成一组，名字只写在组头；
 * 用户只有一个，名字在对话头和右栏，这里不写。
 * memo 按内容比对：回复后详情重拉，react-query 会给每条消息换新对象，内容没变的不必重渲染，
 * 否则对话越长回复越慢（av4 改版后踩过）。
 */
const Bubble = memo(
  function Bubble({
    m,
    first,
    last,
    active,
    tabbable,
    userEmail,
    ticketId,
  }: {
    m: Message
    first: boolean
    last: boolean
    active: boolean
    tabbable: boolean
    userEmail: string
    ticketId: string
  }) {
    const v = messageView(m, userEmail)
    const auto = autoReplyText(m)
    if (auto !== null) {
      return (
        <div role="group" aria-label={`自动回复 ${v.at}`} className="mt-2 max-w-[min(80%,44rem)] self-end rounded-xl border border-border-strong px-3 py-2 text-body whitespace-pre-wrap [overflow-wrap:anywhere] max-sm:max-w-[88%]">
          <span className="block text-label font-semibold text-muted-foreground">自动回复</span>
          {auto}
          <span className="float-right mt-1 ml-3 text-label tabular-nums text-muted-foreground select-none">{v.at}</span>
        </div>
      )
    }
    if (v.kind === 'system') {
      return (
        <p className="m-0 max-w-[88%] self-center py-2 text-center text-label text-muted-foreground">
          {systemText(m.body)} · {v.at}
        </p>
      )
    }
    const agent = v.kind === 'agent'
    const label = `${agent ? '客服' : '用户'} ${v.who} ${v.at}`
    const shape = cn(
      'max-w-[min(80%,44rem)] rounded-xl px-3 py-2 text-body max-sm:max-w-[88%]',
      first ? 'mt-2' : 'mt-0.5',
      agent ? 'self-end' : 'self-start',
      !first && (agent ? 'rounded-tr-sm' : 'rounded-tl-sm'),
      !last && (agent ? 'rounded-br-sm' : 'rounded-bl-sm'),
    )
    const time = <span className="float-right mt-1 ml-3 text-label tabular-nums text-muted-foreground select-none">{v.at}</span>
    if (m.withdrawn) {
      return (
        <div role="group" aria-label={label} className={cn(shape, 'border border-dashed border-border-strong text-muted-foreground')}>
          客服已撤回这条消息
          {time}
        </div>
      )
    }
    return (
      <div
        role="group"
        aria-label={`${label}，按回车打开操作`}
        data-msg={m.id}
        tabIndex={tabbable ? 0 : -1}
        className={cn(
          shape,
          'border whitespace-pre-wrap [overflow-wrap:anywhere] outline-offset-2 transition-colors duration-(--motion-dur-fast) focus-visible:outline-2 focus-visible:outline-ring pointer-coarse:select-none',
          agent ? 'border-transparent bg-brand-soft' : 'border-border bg-card',
          active && 'border-brand-line',
        )}
      >
        {agent && first && <span className="block text-label font-semibold text-brand-ink">{v.who}</span>}
        {m.body}
        <AttachmentView ticketId={ticketId} attachments={m.attachments} />
        <span className="float-right mt-1 ml-3 text-label tabular-nums text-muted-foreground select-none">
          {m.edited && '已编辑 '}
          {v.at}
        </span>
      </div>
    )
  },
  (a, b) =>
    a.m.id === b.m.id &&
    a.m.version === b.m.version &&
    a.m.withdrawn === b.m.withdrawn &&
    a.m.edited === b.m.edited &&
    a.first === b.first &&
    a.last === b.last &&
    a.active === b.active &&
    a.tabbable === b.tabbable &&
    a.userEmail === b.userEmail &&
    a.ticketId === b.ticketId,
)
