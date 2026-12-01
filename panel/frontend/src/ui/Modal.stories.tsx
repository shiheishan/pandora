import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, fn, userEvent, waitFor, within } from 'storybook/test'
import { Button } from './Button'
import { Drawer } from './Drawer'
import { ConfirmModal, Modal } from './Modal'

const meta = {
  title: '基础组件/Modal 弹窗',
  component: Modal,
  tags: ['!autodocs'],
  parameters: { layout: 'fullscreen' },
  args: {
    open: true,
    onClose: fn(),
    title: '导入到客户端',
    children: '订阅地址会交给客户端，导入后在客户端里选择节点即可。',
    actions: (
      <>
        <Button size="dialog">稍后</Button>
        <Button size="dialog" variant="primary">打开 Clash</Button>
      </>
    ),
  },
} satisfies Meta<typeof Modal>

export default meta
type Story = StoryObj<typeof meta>

export const 默认: Story = {}
export const 带说明: Story = { args: { subtitle: '支持 Clash、sing-box 与 Shadowrocket' } }
export const 宽: Story = { args: { size: 640, divided: true } }
export const 进行中不能关: Story = { args: { dismissible: false } }
export const 手机宽度: Story = { globals: { viewport: { value: 'mobile1', isRotated: false } } }
/** 用户端弹层：标题行右侧圆形 ×（原 kit 的 Sheet）；进行中不能关时不显示 */
export const 圆形关闭: Story = {
  args: { showClose: true, size: 440 },
  play: async ({ args, canvasElement }) => {
    const dialog = within(canvasElement.ownerDocument.body)
    await userEvent.click(dialog.getByRole('button', { name: '关闭' }))
    await expect(args.onClose).toHaveBeenCalledTimes(1)
  },
}
export const 圆形关闭进行中: Story = {
  args: { showClose: true, size: 440, dismissible: false },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement.ownerDocument.body).queryByRole('button', { name: '关闭' })).toBeNull()
  },
}

/** 可撤销或不危险的确认用 ConfirmModal；不可撤销的用 DangerConfirm */
export const 普通确认: Story = {
  render: () => (
    <ConfirmModal open title="退出登录？" body="当前设备需要重新登录，订阅地址不受影响。" confirmLabel="退出" onCancel={fn()} onConfirm={fn()} />
  ),
}

// ---------------------------------------------------------------------------
// 退场（D3）：关闭后面板留到过渡播完才卸载，弹窗沉回 --motion-shift、抽屉滑回 --motion-shift × 3，
// 减少动效时只淡出。开关照页面的常见写法由「选中的对象」决定、关闭时清掉它，退场期间内容要冻结在关闭前。
// ---------------------------------------------------------------------------
function ExitDemo() {
  const [node, setNode] = useState<string | null>(null)
  const [server, setServer] = useState<string | null>(null)
  return (
    <div style={{ display: 'flex', gap: 8, padding: 16 }}>
      <Button onClick={() => setNode('香港 01 · VLESS')}>打开弹窗</Button>
      <Button onClick={() => setServer('203.0.113.7')}>打开抽屉</Button>
      <Modal open={node !== null} onClose={() => setNode(null)} title="隐藏节点" actions={<Button size="dialog" onClick={() => setNode(null)}>关闭</Button>}>
        {node && <span>{node} 会从订阅里消失，随时可以再显示。</span>}
      </Modal>
      <Drawer open={server !== null} onClose={() => setServer(null)} title="服务器详情">
        {server && <span className="mono">{server}</span>}
      </Drawer>
    </div>
  )
}

/** 关闭后：面板还在、内容还是关闭前的；读退场终点的 transform，再等它卸载 */
async function exitTransform(canvasElement: HTMLElement, kind: '弹窗' | '抽屉', text: string) {
  const canvas = within(canvasElement)
  await userEvent.click(canvas.getByRole('button', { name: `打开${kind}` }))
  const panel = await waitFor(() => {
    const el = canvasElement.querySelector<HTMLElement>('[data-dialog-panel]')
    expect(el).not.toBeNull()
    return el!
  })
  for (const a of panel.getAnimations()) a.finish()
  const opened = panel.getBoundingClientRect()
  // 用面板里的「关闭」：testing-library 的合成 Escape 不触发原生 <dialog> 的 cancel
  await userEvent.click(within(panel).getByRole('button', { name: '关闭' }))
  expect(canvasElement.querySelector('dialog[open]')).toBeNull()
  expect(panel.isConnected).toBe(true)
  expect(panel.textContent).toContain(text)
  for (const a of panel.getAnimations()) a.finish()
  const transform = getComputedStyle(panel).transform
  // 退场终点只差 transform 的位移：面板不能变大小、不能跳位置（对齐只写在 [open] 上时会被拉满、贴到左上角）
  const { e: dx, f: dy } = new DOMMatrixReadOnly(transform === 'none' ? undefined : transform)
  const closed = panel.getBoundingClientRect()
  expect(Math.round(closed.width)).toBe(Math.round(opened.width))
  expect(Math.round(closed.height)).toBe(Math.round(opened.height))
  expect(Math.round(closed.left - dx)).toBe(Math.round(opened.left))
  expect(Math.round(closed.top - dy)).toBe(Math.round(opened.top))
  await waitFor(() => expect(canvasElement.querySelector('[data-dialog-panel]')).toBeNull(), { timeout: 2000 })
  return transform
}

const IDENTITY = ['none', 'matrix(1, 0, 0, 1, 0, 0)']

export const 退场: Story = { render: () => <ExitDemo /> }

/** 舒适：弹窗沉回 8px、抽屉滑回 24px */
export const 测试退场舒适: Story = {
  ...退场,
  globals: { density: 'comfortable' },
  play: async ({ canvasElement }) => {
    expect(await exitTransform(canvasElement, '弹窗', '香港 01 · VLESS')).toBe('matrix(1, 0, 0, 1, 0, 8)')
    expect(await exitTransform(canvasElement, '抽屉', '203.0.113.7')).toBe('matrix(1, 0, 0, 1, 24, 0)')
  },
}

/** 紧凑：弹窗 4px、抽屉 12px */
export const 测试退场紧凑: Story = {
  ...退场,
  globals: { density: 'compact' },
  play: async ({ canvasElement }) => {
    expect(await exitTransform(canvasElement, '弹窗', '香港 01 · VLESS')).toBe('matrix(1, 0, 0, 1, 0, 4)')
    expect(await exitTransform(canvasElement, '抽屉', '203.0.113.7')).toBe('matrix(1, 0, 0, 1, 12, 0)')
  },
}

/** 减少动效：退场只淡出、面板不位移，内容照样冻结到卸载 */
export const 测试退场减少动效: Story = {
  ...退场,
  globals: { density: 'comfortable', motion: 'reduce' },
  play: async ({ canvasElement }) => {
    expect(IDENTITY).toContain(await exitTransform(canvasElement, '弹窗', '香港 01 · VLESS'))
    expect(IDENTITY).toContain(await exitTransform(canvasElement, '抽屉', '203.0.113.7'))
  },
}
