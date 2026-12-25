import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { Switch } from '../../ui'
import { RowMenu } from './row-menu'

const meta = {
  title: '新组件/RowMenu 行内更多',
  component: RowMenu,
  args: {
    name: '订单通知',
    entries: [
      { key: 'edit', label: '编辑', onSelect: fn() },
      { key: 'test', label: '发送测试', onSelect: fn() },
      { kind: 'separator', key: 'sep' },
      { key: 'delete', label: '删除', danger: true, onSelect: fn() },
    ],
  },
  // 菜单浮在按钮下面、不占版面：给画布留出它展开的地方。按钮照真实用法放在一行的右端，菜单和按钮右对齐、往左展开
  decorators: [
    (Story) => (
      <div data-slot="row-menu-demo" className="flex min-h-48 max-w-xl items-start justify-end">
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof RowMenu>

export default meta
type Story = StoryObj<typeof meta>

/** 点「⋯」，等菜单的入场动画播完 */
async function openMenu(canvasElement: HTMLElement, name: string) {
  await userEvent.click(within(canvasElement).getByRole('button', { name: `${name}的更多操作` }))
  const menu = await within(canvasElement).findByRole('menu', { name: `${name}的操作` })
  await waitFor(() => expect(menu).toBeVisible())
  return menu
}

export const 收起: Story = {}

/** 危险项（删除）用红字，和别的操作之间隔一条线 */
export const 展开: Story = {
  play: async ({ canvasElement, args }) => {
    const menu = await openMenu(canvasElement, args.name)
    await expect(within(menu).getAllByRole('menuitem')).toHaveLength(3)
  },
}

/** 进行中的那一项置灰、换成「发送中…」，别的照常能点 */
export const 有一项置灰: Story = {
  args: {
    entries: [
      { key: 'edit', label: '编辑', onSelect: fn() },
      { key: 'test', label: '发送中…', disabled: true, onSelect: fn() },
      { kind: 'separator', key: 'sep' },
      { key: 'delete', label: '删除', danger: true, onSelect: fn() },
    ],
  },
  play: async ({ canvasElement, args }) => {
    await openMenu(canvasElement, args.name)
  },
}

/** 只有一个操作也收在「⋯」里：表格每行的入口长得一样 */
export const 只有一项: Story = {
  args: { name: 'cdn.example.com', entries: [{ key: 'remove', label: '移除', danger: true, onSelect: fn() }] },
  play: async ({ canvasElement, args }) => {
    await openMenu(canvasElement, args.name)
  },
}

/** 放在列表行右侧：行上只露最常用的开关，其余收在「⋯」里；菜单从按钮往左下展开时不被行裁掉 */
export const 放在行里: Story = {
  decorators: [
    (Story) => (
      <ul className="w-full max-w-xl divide-y divide-border rounded-xl border border-border bg-card">
        {['订单通知', '工单通知'].map((name) => (
          <li key={name} className="flex items-center gap-3 px-4 py-3 text-body">
            <span className="mr-auto min-w-0">
              {name}
              <span className="block text-label text-muted-foreground">https://hooks.example.com/{name === '订单通知' ? 'orders' : 'tickets'}</span>
            </span>
            <Switch aria-label={`启用钩子 ${name}`} defaultChecked />
            {name === '订单通知' ? <Story /> : <RowMenu name={name} entries={[{ key: 'edit', label: '编辑', onSelect: () => {} }]} />}
          </li>
        ))}
      </ul>
    ),
  ],
}

/** 按钮贴着屏幕左边：右对齐会伸出屏幕，菜单改成和按钮左对齐、往右展开 */
export const 靠左边缘: Story = {
  decorators: [
    (Story) => (
      <div data-slot="row-menu-demo" className="fixed top-4 left-1 min-h-48">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement, args }) => {
    const menu = await openMenu(canvasElement, args.name)
    const rect = menu.getBoundingClientRect()
    await expect(rect.left).toBeGreaterThanOrEqual(0)
    await expect(rect.right).toBeLessThanOrEqual(window.innerWidth)
  },
}
