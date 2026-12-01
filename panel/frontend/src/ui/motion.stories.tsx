import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { Button } from './Button'
import { m, MotionProvider, Presence, SPRING } from './motion'

// ---------------------------------------------------------------------------
// ui/motion 出口的演示：只给登录后的用户端页面用（公开页与后台只用 CSS 令牌）。
// 列表增删走 Presence（卸载时的退场）+ m.li layout（邻行用 transform 补位，不动高度）。
// 交互测试：开了减少动效，新加的一行不做位移（Motion 的 MotionConfig reducedMotion 跟着 useReducedMotion）；
// 对照：没开时新加的一行确实从下方弹入。
// ---------------------------------------------------------------------------

let seq = 3

function Demo() {
  const [items, setItems] = useState([1, 2, 3])
  return (
    <MotionProvider>
      <div style={{ display: 'grid', gap: 12, maxWidth: 360 }}>
        <div style={{ display: 'flex', gap: 8 }}>
          <Button variant="primary" onClick={() => setItems((list) => [...list, ++seq])}>
            加一条
          </Button>
          <Button onClick={() => setItems((list) => list.slice(1))}>删第一条</Button>
        </div>
        <ul style={{ listStyle: 'none', margin: 0, padding: 0, display: 'grid', gap: 8 }}>
          <Presence initial={false}>
            {items.map((id) => (
              <m.li
                key={id}
                layout
                data-testid={`item-${id}`}
                initial={{ opacity: 0, y: 16 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0 }}
                transition={SPRING}
                style={{ padding: '12px 16px', border: '1px solid var(--border)', borderRadius: 'var(--radius-card)', background: 'var(--surface)' }}
              >
                第 {id} 份订阅
              </m.li>
            ))}
          </Presence>
        </ul>
      </div>
    </MotionProvider>
  )
}

const meta = {
  title: '基础组件/motion 出口（仅登录后的用户端）',
  component: Demo,
  tags: ['!autodocs'],
  globals: { density: 'comfortable' },
} satisfies Meta<typeof Demo>

export default meta
type Story = StoryObj<typeof meta>

export const 列表增删: Story = {}

const nextFrame = () => new Promise((r) => requestAnimationFrame(() => r(null)))

/** 加一条，等特性包加载、动画走两帧后读新行的位移 */
async function addedRowOffset(canvasElement: HTMLElement) {
  const canvas = within(canvasElement)
  // 特性包是动态 import 的：先等它到位（到位前 m 组件不动），再加行
  await new Promise((r) => setTimeout(r, 300))
  const before = canvasElement.querySelectorAll('li').length
  await userEvent.click(canvas.getByRole('button', { name: '加一条' }))
  await waitFor(() => expect(canvasElement.querySelectorAll('li').length).toBe(before + 1))
  const added = canvasElement.querySelectorAll('li')[before] as HTMLElement
  await nextFrame()
  await nextFrame()
  return new DOMMatrix(getComputedStyle(added).transform === 'none' ? undefined : getComputedStyle(added).transform).m42
}

export const 测试减少动效不位移: Story = {
  tags: ['!autodocs'],
  globals: { motion: 'reduce' },
  play: async ({ canvasElement }) => {
    expect(await addedRowOffset(canvasElement)).toBe(0)
  },
}

export const 测试正常从下方弹入: Story = {
  tags: ['!autodocs'],
  play: async ({ canvasElement }) => {
    expect(await addedRowOffset(canvasElement)).toBeGreaterThan(0)
  },
}
