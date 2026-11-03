import { describe, expect, it } from 'vitest'
import { applyScale, autoScale, parseScalePref, resolveScale, SCALE_CHOICES } from './scale'

describe('界面大小', () => {
  it('自动档按屏幕宽度分档', () => {
    expect(autoScale(1366, 1)).toBe(1)
    expect(autoScale(1440, 1)).toBe(1)
    expect(autoScale(1920, 1)).toBe(1.1)
    expect(autoScale(2560, 1)).toBe(1.3)
    expect(autoScale(3840, 1)).toBe(1.5)
  })

  it('系统已经放大过（缩放比例 ≥ 1.5）就不再叠加', () => {
    expect(autoScale(2560, 1.5)).toBe(1)
    expect(autoScale(3840, 2)).toBe(1)
    expect(autoScale(2560, 1.25)).toBe(1.3)
  })

  it('手选的档位直接用，不看屏幕', () => {
    expect(resolveScale('1', 3840, 1)).toBe(1)
    expect(resolveScale('1.4', 1366, 1)).toBe(1.4)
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
