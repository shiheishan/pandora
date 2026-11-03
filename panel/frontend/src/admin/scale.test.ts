import { describe, expect, it } from 'vitest'
import { applyScale, autoScale, parseScalePref, resolveScale, SCALE_CHOICES } from './scale'

describe('界面大小', () => {
  it('1K、2K、4K 在系统缩放 100% 下分别放大 1.1、1.3、1.75，笔记本小屏不放大', () => {
    expect(autoScale(1366, 1)).toBe(1)
    expect(autoScale(1536, 1)).toBe(1)
    expect(autoScale(1440, 1)).toBe(1)
    expect(autoScale(1920, 1)).toBe(1.1)
    expect(autoScale(2560, 1)).toBe(1.3)
    expect(autoScale(3840, 1)).toBe(1.75)
  })

  it('4K 屏不管系统缩放设多少，实际字大小都差不多：系统放大了多少就少放大多少', () => {
    // 4K = 3840×2160 物理像素：CSS 宽度 = 3840 / 缩放比例
    expect(autoScale(3840 / 1, 1)).toBe(1.75)
    expect(autoScale(3840 / 1.25, 1.25)).toBe(1.4)
    // 最常见的 4K + Windows 150%：CSS 宽度 2560。1.35 时用户嫌主内容太大，现在放大 1.15
    expect(autoScale(3840 / 1.5, 1.5)).toBe(1.15)
    expect(autoScale(3840 / 2, 2)).toBe(1)
  })

  it('2K 与 1K 屏设了系统缩放时同样扣掉系统放大的部分', () => {
    expect(autoScale(2560 / 1.25, 1.25)).toBe(1.05)
    expect(autoScale(2560 / 1.5, 1.5)).toBe(1)
    // 1080p 笔记本常设 125%、150%：系统已经比 1.1 大，不再放大
    expect(autoScale(1920 / 1.25, 1.25)).toBe(1)
    expect(autoScale(1920 / 1.5, 1.5)).toBe(1)
  })

  it('不会给出怪倍数：结果是 1 或 0.05 的整数倍，且不小于 1', () => {
    for (const width of [1280, 1366, 1600, 1920, 2048, 2304, 2560, 3000, 3440, 3840, 5120]) {
      for (const dpr of [1, 1.1, 1.25, 1.5, 1.75, 2, 3]) {
        const z = autoScale(width, dpr)
        expect(z).toBeGreaterThanOrEqual(1)
        expect(Math.abs(z * 20 - Math.round(z * 20))).toBeLessThan(1e-9)
      }
    }
  })

  it('取不到缩放比例时按 1 算', () => {
    expect(autoScale(2560, 0)).toBe(1.3)
    expect(autoScale(2560, Number.NaN)).toBe(1.3)
  })

  it('手选的档位直接用，不看屏幕', () => {
    expect(resolveScale('1', 3840, 1)).toBe(1)
    expect(resolveScale('1.5', 1366, 1)).toBe(1.5)
    expect(resolveScale('2', 1366, 1)).toBe(2)
    expect(resolveScale('auto', 2560, 1)).toBe(1.3)
  })

  it('偏好只认固定的几个值，别的一律回到自动', () => {
    for (const c of SCALE_CHOICES) expect(parseScalePref(c.value)).toBe(c.value)
    expect(parseScalePref(null)).toBe('auto')
    expect(parseScalePref('')).toBe('auto')
    expect(parseScalePref('9')).toBe('auto')
    expect(parseScalePref('<script>')).toBe('auto')
  })

  it('applyScale 写 zoom 与 --ui-zoom，1 倍时都清掉', () => {
    const props = new Map<string, string>()
    const root = {
      style: {
        setProperty: (k: string, v: string) => props.set(k, v),
        removeProperty: (k: string) => props.delete(k),
        getPropertyValue: (k: string) => props.get(k) ?? '',
      },
    } as unknown as HTMLElement
    applyScale(1.3, root)
    expect(root.style.getPropertyValue('zoom')).toBe('1.3')
    expect(root.style.getPropertyValue('--ui-zoom')).toBe('1.3')
    applyScale(1, root)
    expect(root.style.getPropertyValue('zoom')).toBe('')
    expect(root.style.getPropertyValue('--ui-zoom')).toBe('')
  })
})
