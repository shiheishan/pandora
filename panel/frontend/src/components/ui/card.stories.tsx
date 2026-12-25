import type { Meta, StoryObj } from '@storybook/react-vite'
import { Badge } from './badge'
import { Button } from './button'
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from './card'

// 还没有页面在用（用户端的套餐卡是各自手写的）；这里照组件源码里的部件与尺寸画出来
const meta = {
  title: '新组件/Card 卡片',
  component: Card,
  decorators: [
    (Story) => (
      <div data-slot="card-demo" className="max-w-sm">
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof Card>

export default meta
type Story = StoryObj<typeof meta>

const usage = (
  <dl className="flex flex-col gap-2 text-body">
    <div className="flex justify-between gap-4">
      <dt className="text-muted-foreground">每月流量</dt>
      <dd className="tabular-nums">100 GB</dd>
    </div>
    <div className="flex justify-between gap-4">
      <dt className="text-muted-foreground">同时在线</dt>
      <dd className="tabular-nums">3 台设备</dd>
    </div>
  </dl>
)

export const 默认: Story = {
  render: (args) => (
    <Card {...args}>
      <CardHeader>
        <CardTitle>轻量套餐</CardTitle>
        <CardDescription>适合一个人日常用</CardDescription>
      </CardHeader>
      <CardContent>{usage}</CardContent>
    </Card>
  ),
}

/** CardAction 放在标题右上角 */
export const 标题旁带操作: Story = {
  render: (args) => (
    <Card {...args}>
      <CardHeader>
        <CardTitle>轻量套餐</CardTitle>
        <CardDescription>适合一个人日常用</CardDescription>
        <CardAction>
          <Badge variant="outline">推荐</Badge>
        </CardAction>
      </CardHeader>
      <CardContent>{usage}</CardContent>
    </Card>
  ),
}

/** 页脚有一条分隔线和浅一层的底，卡片自己的下内边距让给它 */
export const 带页脚: Story = {
  render: (args) => (
    <Card {...args}>
      <CardHeader>
        <CardTitle>轻量套餐</CardTitle>
        <CardDescription>适合一个人日常用</CardDescription>
      </CardHeader>
      <CardContent>{usage}</CardContent>
      <CardFooter className="justify-between gap-3">
        <span className="text-body tabular-nums">¥15.00 / 月</span>
        <Button>立即购买</Button>
      </CardFooter>
    </Card>
  ),
}

/** size="sm"：内边距和标题都小一档 */
export const 小号: Story = {
  args: { size: 'sm' },
  render: (args) => (
    <Card {...args}>
      <CardHeader>
        <CardTitle>轻量套餐</CardTitle>
        <CardDescription>适合一个人日常用</CardDescription>
      </CardHeader>
      <CardContent>{usage}</CardContent>
      <CardFooter className="justify-end">
        <Button size="sm">立即购买</Button>
      </CardFooter>
    </Card>
  ),
}

export const 只有内容: Story = {
  render: (args) => (
    <Card {...args}>
      <CardContent>{usage}</CardContent>
    </Card>
  ),
}

/** 标题和说明字多时折行，不截断；右上角的操作不被挤走 */
export const 长文字: Story = {
  render: (args) => (
    <Card {...args}>
      <CardHeader>
        <CardTitle>家庭共享套餐（年付，含三个月的加油包和一个独立节点）</CardTitle>
        <CardDescription>流量每月 1 日清零，加油包不清零；到期前七天会发邮件到 member@example.com 提醒续费。</CardDescription>
        <CardAction>
          <Badge variant="outline">推荐</Badge>
        </CardAction>
      </CardHeader>
      <CardContent>{usage}</CardContent>
    </Card>
  ),
}
