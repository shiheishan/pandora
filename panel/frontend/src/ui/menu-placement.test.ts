import { describe, expect, it } from 'vitest'
import { menuAlign, menuPlacement } from './menu-placement'

// 可视区 0–800；菜单与按钮的缝加边距共 14px
const area = { top: 0, bottom: 800 }

describe('menuPlacement', () => {
  it('下方放得下就照偏好向下，不限高', () => {
    expect(menuPlacement({ top: 100, bottom: 130 }, area, 300, 'bottom')).toEqual({ side: 'bottom' })
  })

  it('下方差一点放不下、上方放得下时向上翻', () => {
    // 下方 800-560-14 = 226 < 240；上方 530-14 = 516
    expect(menuPlacement({ top: 530, bottom: 560 }, area, 240, 'bottom')).toEqual({ side: 'top' })
  })

  it('恰好放得下的边界不翻', () => {
    // 下方 800-546-14 = 240，等于菜单高
    expect(menuPlacement({ top: 516, bottom: 546 }, area, 240, 'bottom')).toEqual({ side: 'bottom' })
  })

  it('偏好向上但上方不够时翻到下方', () => {
    expect(menuPlacement({ top: 60, bottom: 90 }, area, 200, 'top')).toEqual({ side: 'bottom' })
  })

  it('两边都放不下：放在空间大的一边并限高到那边的空间', () => {
    // 下方 800-330-14 = 456；上方 300-14 = 286；菜单 600
    expect(menuPlacement({ top: 300, bottom: 330 }, area, 600, 'bottom')).toEqual({ side: 'bottom', maxHeight: 456 })
    // 靠下的行：上方 700-14 = 686 > 下方 56
    expect(menuPlacement({ top: 700, bottom: 730 }, area, 900, 'bottom')).toEqual({ side: 'top', maxHeight: 686 })
  })

  it('可视区被裁切容器缩小时按缩小后的区域算', () => {
    // 容器 200–500：下方 500-430-14 = 56，上方 400-200-14 = 186
    expect(menuPlacement({ top: 400, bottom: 430 }, { top: 200, bottom: 500 }, 150, 'bottom')).toEqual({ side: 'top' })
  })
})

// 视口宽 400，离边缘留 8px
describe('menuAlign', () => {
  it('右对齐、往左放得下时照偏好', () => {
    expect(menuAlign({ left: 340, right: 368 }, 180, 400, 'end')).toBe('end')
  })

  it('按钮靠左边缘、右对齐会伸出左边时改成左对齐', () => {
    // 右对齐的左边缘在 40 - 180 = -140
    expect(menuAlign({ left: 12, right: 40 }, 180, 400, 'end')).toBe('start')
  })

  it('左对齐会伸出右边、右对齐放得下时改成右对齐', () => {
    // 左对齐的右边缘在 340 + 180 = 520
    expect(menuAlign({ left: 340, right: 368 }, 180, 400, 'start')).toBe('end')
  })

  it('刚好贴着留白放得下不翻，差 1px 才翻', () => {
    expect(menuAlign({ left: 160, right: 188 }, 180, 400, 'end')).toBe('end')
    expect(menuAlign({ left: 159, right: 187 }, 180, 400, 'end')).toBe('start')
  })

  it('两边都放不下时照偏好，不来回翻', () => {
    expect(menuAlign({ left: 100, right: 128 }, 390, 400, 'end')).toBe('end')
    expect(menuAlign({ left: 100, right: 128 }, 390, 400, 'start')).toBe('start')
  })
})
