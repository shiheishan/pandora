import { Add01Icon, ArrowRight01Icon, Copy01Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { cn } from '@/lib/utils'
import { Button, buttonVariants } from './button'

const meta = {
  title: '新组件/Button 按钮',
  component: Button,
  args: { children: '立即购买' },
} satisfies Meta<typeof Button>

export default meta
type Story = StoryObj<typeof meta>

export const 默认: Story = {}

/** 一屏里实心品牌色按钮至多一个，这里并排只为对照 */
export const 全部变体: Story = {
  render: () => (
    <div data-slot="button-variants" className="flex flex-wrap items-center gap-3">
      <Button>立即购买</Button>
      <Button variant="outline">续费</Button>
      <Button variant="secondary">换套餐</Button>
      <Button variant="ghost">取消</Button>
      <Button variant="destructive">删除</Button>
      <Button variant="link">看全部订单</Button>
    </div>
  ),
}

export const 全部尺寸: Story = {
  render: () => (
    <div data-slot="button-sizes" className="flex flex-wrap items-center gap-3">
      <Button size="xs">复制</Button>
      <Button size="sm">复制</Button>
      <Button>复制</Button>
      <Button size="lg">复制</Button>
    </div>
  ),
}

/** 图标放在文字前后：给图标加 data-icon，按钮那一侧的内边距会收一点 */
export const 带图标: Story = {
  render: () => (
    <div data-slot="button-icons" className="flex flex-wrap items-center gap-3">
      <Button>
        <HugeiconsIcon icon={Add01Icon} data-icon="inline-start" aria-hidden="true" />
        新建套餐
      </Button>
      <Button variant="outline">
        去付款
        <HugeiconsIcon icon={ArrowRight01Icon} data-icon="inline-end" aria-hidden="true" />
      </Button>
    </div>
  ),
}

/** 只有图标的按钮必须给 aria-label */
export const 只有图标: Story = {
  render: () => (
    <div data-slot="button-icon-only" className="flex flex-wrap items-center gap-3">
      {(['icon-xs', 'icon-sm', 'icon', 'icon-lg'] as const).map((size) => (
        <Button key={size} size={size} variant="outline" aria-label="复制订阅链接">
          <HugeiconsIcon icon={Copy01Icon} aria-hidden="true" />
        </Button>
      ))}
    </div>
  ),
}

export const 禁用: Story = {
  render: () => (
    <div data-slot="button-disabled" className="flex flex-wrap items-center gap-3">
      <Button disabled>立即购买</Button>
      <Button variant="outline" disabled>
        续费
      </Button>
      <Button variant="secondary" disabled>
        换套餐
      </Button>
      <Button variant="ghost" disabled>
        取消
      </Button>
      <Button variant="destructive" disabled>
        删除
      </Button>
      <Button variant="link" disabled>
        看全部订单
      </Button>
    </div>
  ),
}

/** 按钮管着一个弹层时：弹层开着（aria-expanded），按钮留着悬停的底色 */
export const 弹层开着: Story = {
  render: () => (
    <div data-slot="button-expanded" className="flex flex-wrap items-center gap-3">
      <Button variant="outline" aria-haspopup="menu" aria-expanded="true">
        更多操作
      </Button>
      <Button variant="ghost" aria-haspopup="menu" aria-expanded="true">
        更多操作
      </Button>
    </div>
  ),
}

/** aria-invalid：红色边框加一圈红 */
export const 报错: Story = { args: { variant: 'outline', 'aria-invalid': true, children: '选择付款方式' } }

/** 按钮不折行：字多就整条变宽 */
export const 长文字: Story = { args: { variant: 'outline', children: '续费三个月 · 到 2027年3月25日' } }

/** 选购卡的做法：链接套上 buttonVariants 的样子，再用类名加高、占满整行。target="_self" 只为 Storybook（预览页带 <base target="_parent">） */
export const 链接做成按钮: Story = {
  render: () => (
    <div data-slot="button-links" className="flex max-w-xs flex-col gap-3 rounded-xl border border-border bg-card p-4">
      <a href="#/checkout" target="_self" data-slot="button" className={cn(buttonVariants({ variant: 'default' }), 'h-11 w-full rounded-xl text-body')}>
        立即购买
      </a>
      <a href="#/checkout" target="_self" data-slot="button" className={cn(buttonVariants({ variant: 'outline' }), 'h-11 w-full rounded-xl bg-card text-body')}>
        续费
      </a>
    </div>
  ),
}
