import { useSyncExternalStore } from 'react'

// ---------------------------------------------------------------------------
// 后台界面大小：大屏上整体放大，不让页面缩在一小块里。
// 用 CSS zoom 整体缩放（字、间距、侧栏一起变），并把缩放系数写到 --ui-zoom：
// zoom 会把 100vh 一并放大，所以全部 vh 写成 calc(100vh / var(--ui-zoom, 1)) 补回来。
// 缩放只在后台外框挂上期间生效（Shell 挂载时调 useApplyUiScale），登录页与用户端不受影响。
// 偏好存 localStorage，取值只有下面五个固定字符串，不含任何秘密。
// ---------------------------------------------------------------------------
export type ScalePref = 'auto' | '1' | '1.25' | '1.5' | '1.75' | '2'

export const SCALE_STORAGE_KEY = 'pandora-admin-scale'

export const SCALE_CHOICES: ReadonlyArray<{ value: ScalePref; label: string }> = [
  { value: 'auto', label: '自动' },
  { value: '1', label: '标准' },
  { value: '1.25', label: '大' },
  { value: '1.5', label: '特大' },
  { value: '1.75', label: '超大' },
  { value: '2', label: '最大' },
]

/** 任何不认识的值（缺失、旧值、被篡改）都按自动。 */
export function parseScalePref(value: string | null | undefined): ScalePref {
  return SCALE_CHOICES.some((c) => c.value === value) ? (value as ScalePref) : 'auto'
}

/**
 * 自动档：按屏幕的物理像素（CSS 宽度 × 系统缩放比例）定「总放大倍数」，再扣掉系统已经放大的部分。
 * 1K（1920×1080）总放大 1.1，2K（2560×1440）1.3，4K（3840×2160）1.75；1366、1536 这类笔记本屏保持 1。
 * 所以 4K 屏不管系统缩放设成 100%、125%、150% 还是 200%，字实际显示的大小都差不多：
 * 系统缩放 100% → 页面放大 1.75；150%（最常见）→ 1.15；200% → 不再放大（系统已经放大够了）。
 */
export const TOTAL_SCALE_TIERS: ReadonlyArray<readonly [minPhysicalWidth: number, total: number]> = [
  [3600, 1.75],
  [2400, 1.3],
  [1800, 1.1],
]

export function autoScale(width: number, dpr: number): number {
  const ratio = dpr > 0 ? dpr : 1
  const physical = width * ratio
  const total = TOTAL_SCALE_TIERS.find(([min]) => physical >= min)?.[1] ?? 1
  const zoom = total / ratio
  // 差不到 4% 就不动；其余取 0.05 的整数倍，免得出现 1.0833 这种放大后字体发虚的倍数
  return zoom < 1.04 ? 1 : Math.round(zoom * 20) / 20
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
