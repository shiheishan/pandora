import { ArrowTurnBackwardIcon, Copy01Icon, PencilEdit02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { useRef, useState } from 'react'
import { expect, fireEvent, waitFor, within } from 'storybook/test'
import { cn } from '@/lib/utils'
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger } from './context-menu'

interface Message {
  id: string
  /** 客服自己发的：能编辑、撤回；用户发的只能复制 */
  mine: boolean
  body: string
}

const MESSAGES: readonly Message[] = [
  { id: 'm1', mine: false, body: '付款之后套餐没有到账，登录邮箱是 member@example.com。' },
  { id: 'm2', mine: true, body: '查到了，这笔已经补到账，刷新一下就能看到。' },
]

/** 照工单对话的用法：一片区域共用一个菜单，右键时认出点的是哪一条；空白处不出菜单 */
function Thread() {
  const pressed = useRef<Message | null>(null)
  const [menu, setMenu] = useState<Message | null>(null)
  const [open, setOpen] = useState(false)
  const [done, setDone] = useState('')
  const locate = (node: EventTarget): boolean => {
    const bubble = node instanceof Element ? node.closest<HTMLElement>('[data-msg]') : null
    pressed.current = MESSAGES.find((m) => m.id === bubble?.dataset.msg) ?? null
    return pressed.current !== null
  }
  return (
    <div data-slot="context-menu-demo" className="flex max-w-xl flex-col gap-2">
      <ContextMenu
        open={open}
        onOpenChange={(next) => {
          if (next && pressed.current) setMenu(pressed.current)
          setOpen(next)
        }}
      >
        <ContextMenuTrigger
          role="log"
          aria-label="对话记录"
          className="flex min-h-64 flex-col gap-4 rounded-xl bg-sunken p-4"
          onContextMenu={(e) => {
            if (!locate(e.target)) e.preventBaseUIHandler()
          }}
          onTouchStart={(e) => {
            if (!locate(e.target)) e.preventBaseUIHandler()
          }}
        >
          {MESSAGES.map((m) => (
            <div
              key={m.id}
              role="group"
              aria-label={m.mine ? '客服的消息' : '用户的消息'}
              data-msg={m.id}
              tabIndex={0}
              className={cn(
                'max-w-[80%] rounded-xl border px-3 py-2 text-body outline-offset-2 focus-visible:outline-2 focus-visible:outline-ring',
                m.mine ? 'self-end border-transparent bg-brand-soft' : 'self-start border-border bg-card',
              )}
            >
              {m.body}
            </div>
          ))}
        </ContextMenuTrigger>
        {menu && (
          <ContextMenuContent aria-label="消息操作">
            <ContextMenuItem onClick={() => setDone('复制')}>
              <HugeiconsIcon icon={Copy01Icon} size={16} strokeWidth={1.6} aria-hidden />
              复制
            </ContextMenuItem>
            {menu.mine && (
              <>
                <ContextMenuItem onClick={() => setDone('编辑')}>
                  <HugeiconsIcon icon={PencilEdit02Icon} size={16} strokeWidth={1.6} aria-hidden />
                  编辑
                </ContextMenuItem>
                <ContextMenuItem danger onClick={() => setDone('撤回')}>
                  <HugeiconsIcon icon={ArrowTurnBackwardIcon} size={16} strokeWidth={1.6} aria-hidden />
                  撤回
                </ContextMenuItem>
              </>
            )}
          </ContextMenuContent>
        )}
      </ContextMenu>
      <p className="text-label text-muted-foreground">
        在消息上点右键（触屏长按）打开菜单。
        <output aria-label="刚才点的操作">{done && `刚才点了「${done}」`}</output>
      </p>
    </div>
  )
}

const meta = {
  title: '新组件/ContextMenu 右键菜单',
  component: ContextMenu,
  render: () => <Thread />,
} satisfies Meta<typeof ContextMenu>

export default meta
type Story = StoryObj<typeof meta>

/** 在某一条消息上点右键；菜单挂在 body 上，要到整个文档里找 */
async function openOn(canvasElement: HTMLElement, id: string) {
  const bubble = canvasElement.querySelector<HTMLElement>(`[data-msg="${id}"]`)!
  const box = bubble.getBoundingClientRect()
  await fireEvent.contextMenu(bubble, { clientX: box.left + 24, clientY: box.top + 16 })
  const menu = await within(document.body).findByRole('menu', { name: '消息操作' })
  // 打开有入场过渡，第一帧还是透明的
  await waitFor(() => expect(menu).toBeVisible())
  return menu
}

export const 收起: Story = {}

/** 自己发的消息：复制、编辑，撤回是危险项（红字） */
export const 展开: Story = {
  play: async ({ canvasElement }) => {
    const menu = await openOn(canvasElement, 'm2')
    await expect(within(menu).getAllByRole('menuitem').map((el) => el.textContent)).toEqual(['复制', '编辑', '撤回'])
  },
}

/** 菜单里放什么由点的那一条定：用户发的消息只能复制 */
export const 只有一项: Story = {
  play: async ({ canvasElement }) => {
    const menu = await openOn(canvasElement, 'm1')
    await expect(within(menu).getAllByRole('menuitem').map((el) => el.textContent)).toEqual(['复制'])
  },
}

/** 点了某一项：菜单收起，动作执行 */
export const 点一项后收起: Story = {
  play: async ({ canvasElement }) => {
    const menu = await openOn(canvasElement, 'm2')
    await fireEvent.click(within(menu).getByRole('menuitem', { name: '编辑' }))
    await waitFor(() => expect(within(document.body).queryByRole('menu')).toBeNull())
    await expect(canvasElement.querySelector('output')!.textContent).toBe('刚才点了「编辑」')
  },
}

/** 不该出菜单的地方（消息之间的空白）在 onContextMenu 里调 preventBaseUIHandler，不弹 */
export const 空白处不出菜单: Story = {
  play: async ({ canvasElement }) => {
    const log = within(canvasElement).getByRole('log', { name: '对话记录' })
    const box = log.getBoundingClientRect()
    await fireEvent.contextMenu(log, { clientX: box.left + 4, clientY: box.bottom - 4 })
    await new Promise((r) => setTimeout(r, 100))
    await expect(within(document.body).queryByRole('menu')).toBeNull()
  },
}
