import { Search01Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { Input } from './input'

const meta = {
  title: '新组件/Input 输入框',
  component: Input,
  args: { 'aria-label': '邮箱', type: 'email', placeholder: 'member@example.com' },
  decorators: [
    (Story) => (
      <div data-slot="input-demo" className="max-w-xs">
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof Input>

export default meta
type Story = StoryObj<typeof meta>

/** 空着时显示占位文字 */
export const 默认: Story = {}

export const 有内容: Story = { args: { defaultValue: 'member@example.com' } }

export const 禁用: Story = { args: { defaultValue: 'member@example.com', disabled: true } }

/** aria-invalid：红色边框加一圈红；出错的原因由调用方写在输入框下面 */
export const 报错: Story = {
  args: { defaultValue: 'member@example', 'aria-invalid': true, 'aria-describedby': 'input-story-error' },
  render: (args) => (
    <div className="flex flex-col gap-1.5">
      <Input {...args} />
      <p id="input-story-error" className="text-label text-destructive">
        邮箱格式不对
      </p>
    </div>
  ),
}

/** 字比框长时在框里横向滚动，不撑宽 */
export const 长文字: Story = { args: { 'aria-label': '备注', type: 'text', defaultValue: '给家里人用的那一份，到期前提醒我续费，别和公司那份弄混' } }

/** 选文件：按钮和文件名都在框里 */
export const 选文件: Story = { args: { 'aria-label': '上传头像', type: 'file', placeholder: undefined } }

/** 用户端搜索框的做法：外面包一层放图标，输入框用类名加高、加大圆角、换成卡片底 */
export const 搜索框: Story = {
  args: { 'aria-label': '搜索节点', type: 'search', placeholder: '搜索节点' },
  render: function Render(args) {
    const [query, setQuery] = useState('')
    return (
      <label className="relative block">
        <span aria-hidden="true" className="pointer-events-none absolute top-0 left-0 grid size-10 place-items-center text-muted-foreground">
          <HugeiconsIcon icon={Search01Icon} size={18} strokeWidth={1.6} />
        </span>
        <Input {...args} className="h-10 rounded-xl bg-card pl-10 text-body" value={query} onChange={(e) => setQuery(e.target.value)} />
      </label>
    )
  },
}
