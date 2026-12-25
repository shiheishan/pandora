import { StarIcon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { Badge } from './badge'

// 还没有页面在用（状态标签目前都走旧的 ui/Tag）；这里照组件源码里的六种变体与图标槽位画出来
const meta = {
  title: '新组件/Badge 徽标',
  component: Badge,
  args: { children: '推荐' },
} satisfies Meta<typeof Badge>

export default meta
type Story = StoryObj<typeof meta>

export const 默认: Story = {}

export const 全部变体: Story = {
  render: () => (
    <div data-slot="badge-variants" className="flex flex-wrap items-center gap-2">
      <Badge>推荐</Badge>
      <Badge variant="secondary">年付</Badge>
      <Badge variant="destructive">已售罄</Badge>
      <Badge variant="outline">不限速</Badge>
      <Badge variant="ghost">草稿</Badge>
      <Badge variant="link">看详情</Badge>
    </div>
  ),
}

/** 图标放在文字前后：给图标加 data-icon，徽标那一侧的内边距会收一点 */
export const 带图标: Story = {
  render: () => (
    <div data-slot="badge-icons" className="flex flex-wrap items-center gap-2">
      <Badge>
        <HugeiconsIcon icon={StarIcon} data-icon="inline-start" aria-hidden="true" />
        推荐
      </Badge>
      <Badge variant="outline">
        三个月
        <HugeiconsIcon icon={StarIcon} data-icon="inline-end" aria-hidden="true" />
      </Badge>
    </div>
  ),
}

/** render 换成链接：悬停时底色变浅。target="_self" 只为 Storybook：预览页带 <base target="_parent">，不写的话点一下外层页面会被换掉 */
export const 做成链接: Story = {
  render: () => (
    <div data-slot="badge-links" className="flex flex-wrap items-center gap-2">
      <Badge render={<a href="#/plans" target="_self" />}>去选购</Badge>
      <Badge variant="secondary" render={<a href="#/plans" target="_self" />}>
        去选购
      </Badge>
      <Badge variant="outline" render={<a href="#/plans" target="_self" />}>
        去选购
      </Badge>
    </div>
  ),
}

/** 徽标不折行、不截断：字多就整条变宽 */
export const 长文字: Story = { args: { variant: 'outline', children: '流量每月 1 日清零，加油包不清零' } }

/** secondary 和页面底色几乎同色，放在卡片底上才看得出 */
export const 放在卡片上: Story = {
  render: () => (
    <div data-slot="badge-on-card" className="flex flex-wrap items-center gap-2 rounded-xl border border-border bg-card p-4">
      <Badge>推荐</Badge>
      <Badge variant="secondary">年付</Badge>
      <Badge variant="destructive">已售罄</Badge>
      <Badge variant="outline">不限速</Badge>
    </div>
  ),
}
