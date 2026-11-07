/** 唤起 ⌘K 的快捷键写法：苹果设备写 ⌘K，其余写 Ctrl K（两个键位 Shell 都认） */
export function paletteShortcut(platform: string): string {
  return /Mac|iPhone|iPad|iPod/i.test(platform) ? '⌘K' : 'Ctrl K'
}

export const PALETTE_SHORTCUT = paletteShortcut(typeof navigator === 'undefined' ? '' : navigator.platform)
