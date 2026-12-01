import type { Meta, StoryObj } from '@storybook/react-vite'
import { RichText } from './RichText'

const meta = {
  title: '基础组件/RichText 套餐介绍',
  component: RichText,
  args: {
    source: '## 适合谁\n日常浏览与**高清视频**。\n- 每月 200 GB\n- 3 台设备同时在线\n- 全部地区可用',
  },
} satisfies Meta<typeof RichText>

export default meta
type Story = StoryObj<typeof meta>

export const 默认: Story = {}
export const 只有特性: Story = { args: { source: '- 不限速\n- 支持 IPv6' } }
