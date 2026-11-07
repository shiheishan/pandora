import { describe, expect, it } from 'vitest'
import { paletteShortcut } from './shortcut'

describe('paletteShortcut', () => {
  it('苹果设备写 ⌘K', () => {
    expect(paletteShortcut('MacIntel')).toBe('⌘K')
    expect(paletteShortcut('iPhone')).toBe('⌘K')
  })

  it('Windows、Linux 与未知平台写 Ctrl K', () => {
    expect(paletteShortcut('Win32')).toBe('Ctrl K')
    expect(paletteShortcut('Linux x86_64')).toBe('Ctrl K')
    expect(paletteShortcut('')).toBe('Ctrl K')
  })
})
