import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect } from 'storybook/test'
import { NodeChip } from './NodeChip'

const meta = {
  title: '显示规范/NodeChip 节点标签',
  component: NodeChip,
  args: { name: '香港-IPLC-01', protocol: 'VLESS' },
} satisfies Meta<typeof NodeChip>

export default meta
type Story = StoryObj<typeof meta>

export const 默认: Story = {}

/** 档位或权限组是单独的标签，不拼进名称（反例：「标准 | 香港-IPLC-01 · VLESS」） */
export const 带档位: Story = { args: { tier: '标准' } }

/** 名称两端的空白去掉、连续空格合并；协议照对照表写 */
export const 名称规整: Story = {
  args: { name: '  东京   直连 02 ', protocol: 'Hysteria2' },
  play: async ({ canvasElement }) => {
    expect(canvasElement).toHaveTextContent('东京 直连 02·Hysteria2')
  },
}

export const 超长名称: Story = {
  args: { name: '洛杉矶-CN2GIA-高速专线-备用线路-0001', protocol: 'TUIC' },
  decorators: [(Story) => <div style={{ width: 220 }}><Story /></div>],
}
