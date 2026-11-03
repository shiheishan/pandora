import { useSyncExternalStore } from 'react'

// ---------------------------------------------------------------------------
// 后台界面大小：大屏上整体放大，不让页面缩在一小块里。
// 用 CSS zoom 整体缩放（字、间距、侧栏一起变），并把缩放系数写到 --ui-zoom：
// zoom 会把 100vh 一并放大，所以全部 vh 写成 calc(100vh / var(--ui-zoom, 1)) 补回来。
// 缩放只在后台外框挂上期间生效（Shell 挂载时调 useApplyUiScale），登录页与用户端不受影响。
// 偏好存 localStorage，取值只有下面五个固定字符串，不含任何秘密。
// ---------------------------------------------------------------------------
export type ScalePref = 'auto' | '1' | '1.2' | '1.4' | '1.6'

export const SCALE_STORAGE_KEY = 'pandora-admin-scale'

export const SCALE_CHOICES: ReadonlyArray<{ value: ScalePref; label: string }> = [
  { value: 'auto', label: '自动' },
  { value: '1', label: '标准' },
  { value: '1.2', label: '大' },
  { value: '1.4', label: '特大' },
  { value: '1.6', label: '超大' },
]

/** 任何不认识的值（缺失、旧值、被篡改）都按自动。 */
export function parseScalePref(value: string | null | undefined): ScalePref {
  return SCALE_CHOICES.some((c) => c.value === value) ? (value as ScalePref) : 'auto'
}

/**
 * 自动档：按屏幕的 CSS 宽度分档。系统已经放大过（缩放比例 ≥ 1.5，例如 4K 屏设了 150%）时不再叠加。
 * 1920 宽（常见 1080p）放大一点点，2560（27 寸 2K）放大到 1.3 倍，4K 不缩放时放大到 1.5 倍。
 */
export function autoScale(width: number, dpr: number): number {
  if (dpr >= 1.5) return 1
  if (width >= 3200) return 1.5
  if (width >= 2400) return 1.3
  if (width >= 1800) return 1.1
  return 1
}

export function resolveScale(pref: ScalePref, width: number, dpr: number): number {
  return pref === 'auto' ? autoScale(width, dpr) : Number(pref)
}

const listeners = new Set<() => void>()
let current: ScalePref | null = null

function read(): ScalePref {
  if (current !== null) return current
  try {
    current = parseScalePref(window.localStorage.getItem(SCALE_STORAGE_KEY))
  } catch {
    current = 'auto'
  }
  return current
}

export function setScalePref(pref: ScalePref): void {
  current = pref
  try {
    window.localStorage.setItem(SCALE_STORAGE_KEY, pref)
  } catch {
    // 存不进去也照样生效，只是刷新后回到自动
  }
  listeners.forEach((notify) => notify())
}

function subscribe(notify: () => void): () => void {
  listeners.add(notify)
  return () => listeners.delete(notify)
}

export function useScalePref(): ScalePref {
  return useSyncExternalStore(subscribe, read, () => 'auto')
}

/** 把缩放系数写到 <html>：zoom 本身 + 供 CSS 补偿 vh 的 --ui-zoom；1 倍时两样都清掉。 */
export function applyScale(scale: number, root: HTMLElement = document.documentElement): void {
  if (scale === 1) {
    root.style.removeProperty('zoom')
    root.style.removeProperty('--ui-zoom')
    return
  }
  root.style.setProperty('zoom', String(scale))
  root.style.setProperty('--ui-zoom', String(scale))
}
