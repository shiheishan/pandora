import { Add01Icon, Delete02Icon, MoreHorizontalIcon } from '@hugeicons-pro/core-stroke-rounded'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn } from 'storybook/test'
import { Button, IconButton } from './Button'

const meta = {
  title: '基础组件/Button 按钮',
  component: Button,
  args: { children: '复制订阅地址', onClick: fn() },
  argTypes: {
    variant: { control: 'inline-radio', options: ['primary', 'hot', 'outline', 'secondary', 'ghost', 'danger', 'link'] },
    size: { control: 'inline-radio', options: ['md', 'sm', 'xs', 'dialog'] },
  },
} satisfies Meta<typeof Button>

export default meta
type Story = StoryObj<typeof meta>

export const 默认: Story = {}
export const 主按钮: Story = { args: { variant: 'primary', children: '立即续费' } }
export const 描边: Story = { args: { variant: 'outline', children: '立即续费' } }
export const 弱操作: Story = { args: { variant: 'ghost', children: '稍后支付' } }
export const 危险: Story = { args: { variant: 'danger', children: '吊销身份' } }
export const 链接: Story = { args: { variant: 'link', children: '查看详情' } }
export const 带图标: Story = { args: { variant: 'primary', icon: Add01Icon, children: '新建节点' } }
export const 禁用: Story = { args: { variant: 'primary', disabled: true, children: '不可用' } }
export const 加载中: Story = { args: { variant: 'primary', busy: true, children: '发布中' } }
export const 聚焦: Story = {
  args: { variant: 'primary', children: '立即续费' },
  play: async ({ canvas }) => canvas.getByRole('button').focus(),
}
export const 超长文字: Story = { args: { children: '把这台服务器名下的全部节点迁到新机器并重新签发证书' } }
export const 通栏: Story = { args: { variant: 'primary', block: true, children: '立即支付 ¥89.00' } }
/** 用户端每屏最主要的一个动作（原 kit Btn 的 hot） */
export const 横向渐变: Story = { args: { variant: 'hot', children: '添加到 App' } }

/** 给 href 渲染成链接，外观与按钮相同；页面跳转用它，不用按钮加 onClick 改地址 */
export const 链接按钮: Story = {
  render: () => (
    <div style={{ display: 'flex', gap: 8 }}>
      <Button href="#/plans" variant="primary">去选购</Button>
      <Button href="#/help">看帮助</Button>
    </div>
  ),
  play: async ({ canvas }) => {
    const link = canvas.getByRole('link', { name: '去选购' })
    await expect(link.tagName).toBe('A')
    await expect(link).toHaveAttribute('href', '#/plans')
    await expect(canvas.queryByRole('button')).toBeNull()
  },
}

/** grow：横排里平分整行（钱包「充值 / 兑换卡」） */
export const 平分: Story = {
  render: () => (
    <div style={{ display: 'flex', gap: 10, width: 320 }}>
      <Button variant="hot" grow>充值</Button>
      <Button grow>兑换卡</Button>
    </div>
  ),
  play: async ({ canvas }) => {
    const [a, b] = canvas.getAllByRole('button').map((el) => el.getBoundingClientRect().width)
    await expect(Math.abs(a! - b!)).toBeLessThan(1)
  },
}

export const 尺寸: Story = {
  render: (args) => (
    <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
      <Button {...args} size="md">md</Button>
      <Button {...args} size="sm">sm</Button>
      <Button {...args} size="xs">xs</Button>
      <Button {...args} size="dialog">dialog</Button>
    </div>
  ),
}

export const 只有图标: Story = {
  render: () => (
    <div style={{ display: 'flex', gap: 8 }}>
      <IconButton label="更多操作" icon={MoreHorizontalIcon} />
      <IconButton label="删除" icon={Delete02Icon} size="sm" />
      <IconButton label="不可用" icon={Delete02Icon} disabled />
    </div>
  ),
}

/** 同一组按钮在两种密度下并排（每一列自己写 data-density） */
export const 两种密度并排: Story = {
  render: () => (
    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 24 }}>
      {(['comfortable', 'compact'] as const).map((d) => (
        <div key={d} data-density={d} style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <Button variant="primary">立即续费</Button>
          <Button>复制订阅地址</Button>
          <Button variant="danger">删除</Button>
        </div>
      ))}
    </div>
  ),
}
