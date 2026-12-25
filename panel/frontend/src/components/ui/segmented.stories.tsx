import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { Segmented } from './segmented'

const meta = {
  title: '新组件/Segmented 分段选择',
  component: Segmented,
  args: {
    label: '套餐类型',
    value: 'subscription',
    onChange: () => {},
    options: [
      { value: 'subscription', label: '按时间' },
      { value: 'one_time', label: '一次性' },
      { value: 'node', label: '独立节点' },
    ],
  },
  render: function Render(args) {
    const [value, setValue] = useState(args.value)
    return <Segmented {...args} value={value} onChange={setValue} />
  },
} satisfies Meta<typeof Segmented<string>>

export default meta
type Story = StoryObj<typeof meta>

/** 选中块是白色的一块，点别的项时滑过去 */
export const 默认: Story = {}

export const 两项: Story = {
  args: {
    label: '外观',
    value: 'light',
    options: [
      { value: 'light', label: '浅色' },
      { value: 'dark', label: '深色' },
    ],
  },
}

/** 选中的不是第一项：进来时选中块直接在位，不从左边滑过来 */
export const 选中后面的项: Story = { args: { value: 'node' } }

/** 字多的那项宽一些，各项不等宽；选项文字不折行 */
export const 长文字: Story = {
  args: {
    options: [
      { value: 'subscription', label: '按时间' },
      { value: 'one_time', label: '一次性 ¥50 起' },
      { value: 'node', label: '独立节点（香港、日本、新加坡）' },
    ],
  },
}

/** 弹层里的做法：加类名让各项平分整行 */
export const 占满整行: Story = {
  args: {
    label: '添加到哪台设备',
    value: 'here',
    options: [
      { value: 'here', label: '这台设备' },
      { value: 'other', label: '另一台设备' },
    ],
    className: 'flex w-full [&>button]:flex-1',
  },
  decorators: [
    (Story) => (
      <div data-slot="segmented-full" className="max-w-sm">
        <Story />
      </div>
    ),
  ],
}

/** 底槽放在白卡片上：选中块和底槽照样分得开 */
export const 放在卡片上: Story = {
  decorators: [
    (Story) => (
      <div data-slot="segmented-on-card" className="rounded-xl border border-border bg-card p-4">
        <Story />
      </div>
    ),
  ],
}

/** 一组只占一个 Tab 位；方向键换项并跟着选中，到头接着按会绕回第一项 */
export const 键盘换项: Story = {
  play: async ({ canvasElement }) => {
    const group = within(canvasElement).getByRole('radiogroup', { name: '套餐类型' })
    const radio = (name: string) => within(group).getByRole('radio', { name })
    radio('按时间').focus()
    await userEvent.keyboard('{ArrowRight}')
    await expect(radio('一次性')).toBeChecked()
    await expect(radio('一次性')).toHaveFocus()
    await userEvent.keyboard('{ArrowRight}{ArrowRight}')
    await expect(radio('按时间')).toBeChecked()
    await userEvent.keyboard('{ArrowLeft}')
    await expect(radio('独立节点')).toBeChecked()
    await expect(radio('按时间')).toHaveAttribute('tabindex', '-1')
  },
}

/** 点已经选中的那一项不触发 onChange：同单选框 */
export const 点一下换项: Story = {
  play: async ({ canvasElement }) => {
    const group = within(canvasElement).getByRole('radiogroup', { name: '套餐类型' })
    await userEvent.click(within(group).getByRole('radio', { name: '独立节点' }))
    await expect(within(group).getByRole('radio', { name: '独立节点' })).toBeChecked()
    await expect(within(group).getByRole('radio', { name: '按时间' })).not.toBeChecked()
  },
}
