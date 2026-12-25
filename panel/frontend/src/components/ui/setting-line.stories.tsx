import type { Meta, StoryObj } from '@storybook/react-vite'
import { Input, Select, Switch, TextArea } from '../../ui'
import { SettingLine, SettingLines } from './setting-line'

const TIMEZONES = [
  { value: 'Asia/Shanghai', label: '北京时间（UTC+8）' },
  { value: 'UTC', label: '协调世界时（UTC）' },
]

const meta = {
  title: '新组件/SettingLine 设置行',
  component: SettingLine,
  args: {
    label: '站点名',
    htmlFor: 'setting-line-name',
    children: <Input id="setting-line-name" maxLength={40} defaultValue="北极星加速" />,
  },
  // 设置行都放在 SettingLines 里：行间的分隔线和宽度上限由它给
  decorators: [
    (Story) => (
      <SettingLines>
        <Story />
      </SettingLines>
    ),
  ],
} satisfies Meta<typeof SettingLine>

export default meta
type Story = StoryObj<typeof meta>

/** 名字列定宽，控件紧跟其后；只有名字的一行，名字和输入框竖向对齐 */
export const 默认: Story = {}

/** hint：名字下面一句说明 */
export const 带说明: Story = {
  args: {
    label: '时区',
    hint: '只影响之后的数据',
    htmlFor: undefined,
    children: <Select aria-label="时区" options={TIMEZONES} defaultValue="Asia/Shanghai" />,
  },
}

/** toggle：开关和别的控件左缘对齐；窄屏不换行，开关靠右 */
export const 开关: Story = {
  args: {
    toggle: true,
    label: '人机验证',
    hint: '注册、找回密码和登录前先验证是不是真人',
    htmlFor: undefined,
    children: <Switch aria-label="人机验证" defaultChecked />,
  },
}

/** 右边报错多出一行时，左边的名字留在原位，不跟着下移 */
export const 报错: Story = {
  args: {
    label: '客服邮箱',
    hint: '显示在用户端页脚',
    htmlFor: 'setting-line-support',
    children: <Input id="setting-line-support" type="email" defaultValue="support@example" error="邮箱格式不对" />,
  },
}

export const 禁用: Story = {
  args: { children: <Input id="setting-line-name" maxLength={40} defaultValue="北极星加速" disabled /> },
}

/** 右边是多行的控件：两列顶端对齐 */
export const 多行控件: Story = {
  args: {
    label: '站点描述',
    hint: '搜索结果里的简介',
    htmlFor: 'setting-line-desc',
    children: <TextArea id="setting-line-desc" rows={3} maxLength={160} defaultValue="稳定、好用的网络加速服务，支持各个平台的常用客户端。" />,
  },
}

/** 名字和说明字多时在名字列里折行，控件的位置不变 */
export const 长文字: Story = {
  args: {
    toggle: true,
    label: '到期前七天、三天、一天各发一封续费提醒邮件，并在用户端首页顶部显示横幅',
    hint: '只发给开着邮件通知的用户；同一份订阅一天至多一封，用户在邮件里点了「不再提醒」之后这一份不再发。',
    htmlFor: undefined,
    children: <Switch aria-label="续费提醒" defaultChecked />,
  },
}

/** 一组设置行：行与行之间一条分隔线，输入框、下拉、开关混排时控件的左缘在一条线上 */
export const 一组设置: Story = {
  render: () => (
    <>
      <SettingLine label="站点名" htmlFor="setting-lines-name">
        <Input id="setting-lines-name" maxLength={40} defaultValue="北极星加速" />
      </SettingLine>
      <SettingLine label="时区" hint="只影响之后的数据">
        <Select aria-label="时区" options={TIMEZONES} defaultValue="Asia/Shanghai" />
      </SettingLine>
      <SettingLine label="搜索关键词" htmlFor="setting-lines-kw">
        <Input id="setting-lines-kw" placeholder="用英文逗号分隔" maxLength={200} />
      </SettingLine>
      <SettingLine toggle label="允许搜索引擎收录首页">
        <Switch aria-label="允许搜索引擎收录首页" />
      </SettingLine>
    </>
  ),
}

/** 窄屏：名字在上、控件在下；开关那一行仍然左右排 */
export const 手机宽度: Story = { ...一组设置, globals: { viewport: { value: 'mobile1', isRotated: false } } }
