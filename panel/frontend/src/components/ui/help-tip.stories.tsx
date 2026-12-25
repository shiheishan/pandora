import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { HelpTip } from './help-tip'

const meta = {
  title: '新组件/HelpTip 问号说明',
  component: HelpTip,
  args: {
    title: '同时更新老用户',
    children: '勾上：在用的订阅马上换成新的流量、设备数、连接数和限速，送的流量和已用流量都保留。不勾：老用户下个周期再换。',
  },
  // 问号跟在它说明的那个名字后面，单独一个问号看不出是谁的说明
  render: (args) => (
    <div data-slot="help-tip-demo" className="flex min-h-56 items-start">
      <span className="flex h-6 items-center gap-1 text-body">
        {args.title}
        <HelpTip {...args} />
      </span>
    </div>
  ),
} satisfies Meta<typeof HelpTip>

export default meta
type Story = StoryObj<typeof meta>

/** 点问号；浮层挂在 body 上，要到整个文档里找 */
async function openTip(canvasElement: HTMLElement, title: string) {
  await userEvent.click(within(canvasElement).getByRole('button', { name: `${title}说明` }))
  const tip = await within(document.body).findByRole('dialog', { name: title })
  // 打开有入场过渡，第一帧还是透明的
  await waitFor(() => expect(tip).toBeVisible())
  return tip
}

export const 收起: Story = {}

export const 展开: Story = {
  play: async ({ canvasElement, args }) => {
    await openTip(canvasElement, args.title)
  },
}

/** 说明分几段、带列表：段与段之间的间距由浮层给 */
export const 多段说明: Story = {
  args: {
    title: '收款角色',
    children: (
      <>
        <p>决定微信支付和支付宝的单子先走哪个渠道。</p>
        <ul className="flex flex-col gap-1">
          <li>
            <b className="font-semibold">优先</b>：先走它，全站至多一个
          </li>
          <li>
            <b className="font-semibold">自动</b>：由系统按收款表现分配
          </li>
          <li>
            <b className="font-semibold">备用</b>：别的渠道都不可用时才用
          </li>
        </ul>
      </>
    ),
  },
  play: async ({ canvasElement, args }) => {
    await openTip(canvasElement, args.title)
  },
}

/** 跟在一行指标的名字后面（次要文字色），问号不把这一行撑高 */
export const 跟在指标名后: Story = {
  args: { title: '开出', children: '开了就算，含还没激活和后来销毁的。' },
  render: (args) => (
    <dl data-slot="help-tip-stat" className="flex min-h-56 items-start gap-8 text-label">
      <div>
        <dt className="flex h-6 items-center text-muted-foreground">
          {args.title}
          <HelpTip {...args} />
        </dt>
        <dd className="font-semibold tabular-nums">12 份</dd>
      </div>
      <div>
        <dt className="flex h-6 items-center text-muted-foreground">续费</dt>
        <dd className="font-semibold tabular-nums">3 份</dd>
      </div>
      <div>
        <dt className="flex h-6 items-center text-muted-foreground">销毁</dt>
        <dd className="font-semibold tabular-nums">1 份</dd>
      </div>
    </dl>
  ),
}

/** Esc 收起，焦点回到问号上 */
export const 按Esc收起: Story = {
  play: async ({ canvasElement, args }) => {
    await openTip(canvasElement, args.title)
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(within(document.body).queryByRole('dialog')).toBeNull())
    await expect(within(canvasElement).getByRole('button', { name: `${args.title}说明` })).toHaveFocus()
  },
}
