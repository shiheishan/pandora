import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { Checkbox, IconChevronDown, Status } from '../../ui'
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from './popover'

// 触发按钮没有自带样子，由调用方写；这里照支付渠道列表「收款方式明细」的写法。
// 按钮的名字就用里面看得见的字：另写一个和这些字对不上的 aria-label，无障碍检查会报 label-content-name-mismatch
const TRIGGER =
  '-mx-2 flex cursor-pointer flex-col items-start gap-0.5 rounded-md px-2 py-1 text-left text-label transition-colors outline-none hover:bg-sunken focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-sunken'

const ROUTES = [
  { method: '微信支付', tone: 'ok', label: '正常', sample: '近 24 小时 86 人付款', weight: 70, issue: '' },
  { method: '支付宝', tone: 'warn', label: '成功率偏低', sample: '近 24 小时 12 人付款', weight: 30, issue: '最近一次失败：渠道返回「商户余额不足」' },
] as const

/** 列表里只写「方式 状态」，样本、权重、最近异常点开看 */
function RouteDetail(props: { defaultOpen?: boolean; side?: 'top' | 'bottom' }) {
  return (
    <Popover defaultOpen={props.defaultOpen}>
      <PopoverTrigger className={TRIGGER}>
        {ROUTES.map((r) => (
          <Status key={r.method} tone={r.tone}>
            {r.method} <span className={r.tone === 'ok' ? 'text-muted-foreground' : 'font-medium'}>{r.label}</span>
          </Status>
        ))}
      </PopoverTrigger>
      <PopoverContent className="w-80" side={props.side}>
        <PopoverTitle>示例聚合支付</PopoverTitle>
        <ul className="flex flex-col divide-y divide-border">
          {ROUTES.map((r) => (
            <li key={r.method} className="flex flex-col gap-0.5 py-2 first:pt-0 last:pb-0">
              <span className="flex items-center justify-between gap-3 text-body">
                {r.method}
                <Status tone={r.tone}>{r.label}</Status>
              </span>
              <span className="text-muted-foreground tabular-nums">
                {r.sample} · 分配权重 {r.weight}
              </span>
              {r.issue && <span className="break-words text-muted-foreground">{r.issue}</span>}
            </li>
          ))}
        </ul>
        <p className="text-muted-foreground">每位用户只计一次，没付款不算失败。</p>
      </PopoverContent>
    </Popover>
  )
}

const meta = {
  title: '新组件/Popover 浮层',
  component: Popover,
  // 浮层挂在 body 上、不占版面：给画布留出它展开的地方
  decorators: [
    (Story) => (
      <div data-slot="popover-demo" className="flex min-h-72 items-start px-2">
        <Story />
      </div>
    ),
  ],
  render: (args) => <RouteDetail defaultOpen={args.defaultOpen} />,
} satisfies Meta<typeof Popover>

export default meta
type Story = StoryObj<typeof meta>

export const 收起: Story = {}

/** 点触发按钮打开：按钮留着悬停的底色，浮层带标题 */
export const 展开: Story = {
  play: async ({ canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: /微信支付/ }))
    // 浮层挂在 body 上，要到整个文档里找
    const popup = await within(document.body).findByRole('dialog', { name: '示例聚合支付' })
    // 打开有入场过渡，第一帧还是透明的
    await waitFor(() => expect(popup).toBeVisible())
  },
}

/** Esc 收起，焦点回到触发按钮 */
export const 按Esc收起: Story = {
  args: { defaultOpen: true },
  play: async ({ canvasElement }) => {
    const popup = await within(document.body).findByRole('dialog', { name: '示例聚合支付' })
    await waitFor(() => expect(popup).toBeVisible())
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(within(document.body).queryByRole('dialog')).toBeNull())
    await expect(within(canvasElement).getByRole('button', { name: /微信支付/ })).toHaveFocus()
  },
}

/** side="top"：下面放不下时会自己翻到另一边 */
export const 弹在上方: Story = {
  decorators: [
    (Story) => (
      <div className="flex min-h-72 items-end">
        <Story />
      </div>
    ),
  ],
  render: () => <RouteDetail defaultOpen side="top" />,
}

/** 注册页邮箱框下的做法：文字链接点开，浮层靠右对齐、宽度随内容。没有标题的浮层要用 aria-label 起名 */
export const 文字链接点开: Story = {
  render: () => (
    <span className="flex items-baseline gap-1 text-label">
      <span className="flex-none">不支持</span>
      <b className="font-semibold">mail.example.org</b>
      <Popover defaultOpen>
        <PopoverTrigger className="flex-none cursor-pointer rounded-sm pl-1 font-semibold whitespace-nowrap text-primary outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring">
          看看支持哪些
        </PopoverTrigger>
        <PopoverContent align="end" className="w-auto max-w-72" aria-label="支持的邮箱后缀">
          支持 example.com、example.net
        </PopoverContent>
      </Popover>
    </span>
  ),
}

const CLIENTS = ['Clash', 'sing-box', 'Shadowrocket', 'Surge'] as const

/** 域名改写规则里「适用客户端」的做法：浮层里放一组勾选，没有标题时用 aria-label 起名 */
function ClientPicker({ disabled = false, defaultOpen = false }: { disabled?: boolean; defaultOpen?: boolean }) {
  const [value, setValue] = useState<readonly string[]>(['Clash'])
  const text = value.length === 0 ? '选客户端' : value.length === CLIENTS.length ? '全部客户端' : value.length === 1 ? value[0]! : `${value.length} 种客户端`
  return (
    <Popover defaultOpen={defaultOpen}>
      <PopoverTrigger
        disabled={disabled}
        aria-label={`适用客户端：${text}`}
        className="inline-flex h-8 min-w-36 cursor-pointer items-center justify-between gap-2 rounded-lg border border-border-strong bg-card px-3 text-body text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50"
      >
        <span className="truncate">{text}</span>
        <IconChevronDown />
      </PopoverTrigger>
      <PopoverContent align="end" aria-label="适用客户端">
        {CLIENTS.map((c) => (
          <Checkbox key={c} small label={c} checked={value.includes(c)} onChange={(e) => setValue(e.target.checked ? [...value, c] : value.filter((x) => x !== c))} />
        ))}
      </PopoverContent>
    </Popover>
  )
}

export const 里面放选项: Story = { render: () => <ClientPicker defaultOpen /> }

/** 触发按钮禁用：点不开 */
export const 触发按钮禁用: Story = {
  render: () => <ClientPicker disabled />,
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('button', { name: '适用客户端：Clash' })).toBeDisabled()
  },
}

/** 说明很长时在浮层里折行，浮层不超过 288px，也不超出屏幕 */
export const 长文字: Story = {
  render: () => (
    <Popover defaultOpen>
      <PopoverTrigger className={TRIGGER}>
        <Status tone="danger">
          微信支付 <span className="font-medium">收不了款</span>
        </Status>
      </PopoverTrigger>
      <PopoverContent>
        <PopoverTitle>示例聚合支付（微信支付、支付宝、云闪付三种方式都走它）</PopoverTitle>
        <p className="break-words text-muted-foreground">
          最近一次失败：渠道返回「下单接口超时，请稍后重试，如果一直这样请联系渠道客服并提供商户号与下单时间」，回调地址 https://pay.example.com/v1/notify/0123456789abcdef0123456789abcdef
        </p>
      </PopoverContent>
    </Popover>
  ),
}
