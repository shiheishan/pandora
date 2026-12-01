import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { Button, Checkbox, Modal, Segmented, Switch, useToast } from '../ui'
import { DENSITIES, REDUCED_MOTION, type Density } from './design-tokens'

// ---------------------------------------------------------------------------
// 「设计规范/动效」：同一组有反馈的组件，舒适与紧凑并排；工具栏「动效」切到「减少动效」看降级。
// 说明页在 Motion.mdx。交互测试钉住：开了减少动效后令牌降成 REDUCED_MOTION、弹窗进场没有位移；
// 没开时（对照）舒适密度的弹窗确实有位移，免得测试因为「本来就不动」而假绿。
// ---------------------------------------------------------------------------

const DENSITY_LABEL: Record<Density, string> = { comfortable: '舒适（用户端）', compact: '紧凑（管理后台）' }

function Pane({ density }: { density: Density }) {
  const [on, setOn] = useState(true)
  const [checked, setChecked] = useState(false)
  const [seg, setSeg] = useState('month')
  const [open, setOpen] = useState(false)
  const toast = useToast()
  return (
    <section data-density={density} data-testid={density} style={{ display: 'grid', alignContent: 'start', gap: 16, padding: 16, border: '1px solid var(--border)', borderRadius: 12, background: 'var(--bg)' }}>
      <h3 style={{ margin: 0, fontSize: 'var(--fs-h3)' }}>{DENSITY_LABEL[density]}</h3>
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
        <Button variant="primary" onClick={() => toast('已保存')}>
          按下回弹 · 提示条
        </Button>
        <Button onClick={() => setOpen(true)}>打开弹窗</Button>
        <Button busy>提交中</Button>
      </div>
      <div style={{ display: 'flex', gap: 16, alignItems: 'center', flexWrap: 'wrap' }}>
        <Switch checked={on} onChange={(e) => setOn(e.target.checked)} label="开关" />
        <Checkbox checked={checked} onChange={(e) => setChecked(e.target.checked)} label="勾选" />
        <Segmented
          label="周期"
          value={seg}
          onChange={setSeg}
          options={[
            { value: 'month', label: '月付' },
            { value: 'year', label: '年付' },
          ]}
        />
      </div>
      <Modal open={open} onClose={() => setOpen(false)} title={`${DENSITY_LABEL[density]}的弹窗`} actions={<Button onClick={() => setOpen(false)}>关闭</Button>}>
        进场：遮罩淡入、面板上浮 --motion-shift；关闭时遮罩淡出。
      </Modal>
    </section>
  )
}

const meta = {
  title: '设计规范/动效',
  tags: ['!autodocs'],
  parameters: { layout: 'padded' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

export const 并排: Story = {
  render: () => (
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))', gap: 16 }}>
      {DENSITIES.map((d) => (
        <Pane key={d} density={d} />
      ))}
    </div>
  ),
}

/** 打开某一栏的弹窗，把面板的进场动画拨回第 0 帧，读那一刻的 transform */
async function panelTransformAtStart(canvasElement: HTMLElement, density: Density) {
  const pane = within(canvasElement).getByTestId(density)
  await userEvent.click(within(pane).getByRole('button', { name: '打开弹窗' }))
  const panel = await waitFor(() => {
    const el = pane.querySelector<HTMLElement>('[data-dialog-panel]')
    expect(el).not.toBeNull()
    return el!
  })
  const animations = panel.getAnimations()
  expect(animations.length).toBeGreaterThan(0)
  for (const a of animations) {
    a.pause()
    a.currentTime = 0
  }
  const transform = getComputedStyle(panel).transform
  for (const a of animations) a.finish()
  await userEvent.keyboard('{Escape}')
  return transform
}

const IDENTITY = ['none', 'matrix(1, 0, 0, 1, 0, 0)']

/** 减少动效：两种密度的动效令牌都降成 REDUCED_MOTION（位移、缩放、回弹归零，时长 ≤ 120ms） */
export const 测试减少动效令牌: Story = {
  ...并排,
  globals: { motion: 'reduce' },
  play: async ({ canvasElement }) => {
    for (const d of DENSITIES) {
      const style = getComputedStyle(within(canvasElement).getByTestId(d))
      for (const [name, value] of Object.entries(REDUCED_MOTION)) {
        expect(`${d} ${name}: ${style.getPropertyValue(name).trim()}`).toBe(`${d} ${name}: ${value}`)
      }
    }
  },
}

/** 减少动效：弹窗进场第 0 帧没有位移（只淡入） */
export const 测试减少动效没有位移: Story = {
  ...并排,
  globals: { motion: 'reduce' },
  play: async ({ canvasElement }) => {
    for (const d of DENSITIES) expect(IDENTITY).toContain(await panelTransformAtStart(canvasElement, d))
  },
}

/** 对照：没开减少动效时，舒适密度的弹窗第 0 帧在下方 8px（--motion-shift），紧凑 4px */
export const 测试正常有位移: Story = {
  ...并排,
  play: async ({ canvasElement }) => {
    expect(await panelTransformAtStart(canvasElement, 'comfortable')).toBe('matrix(1, 0, 0, 1, 0, 8)')
    expect(await panelTransformAtStart(canvasElement, 'compact')).toBe('matrix(1, 0, 0, 1, 0, 4)')
  },
}
