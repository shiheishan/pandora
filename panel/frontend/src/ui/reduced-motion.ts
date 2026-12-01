import { createContext, useContext, useSyncExternalStore } from 'react'

// ---------------------------------------------------------------------------
// 「减少动态效果」在 JS 里的唯一出处。CSS 一侧不用它：tokens.css 的 @media 已经把动效令牌降掉，
// 组件样式只引用令牌，不各自写媒体查询。只有脚本驱动的动画（长按进度、Motion）要知道这件事，
// 一律经 useReducedMotion() 取，不在组件里另写 matchMedia。
// ReducedMotionOverride 只给 Storybook 的「减少动效」开关用：它模拟不了系统设置，就由上层强制。
// ---------------------------------------------------------------------------

const QUERY = '(prefers-reduced-motion: reduce)'

function subscribe(onChange: () => void) {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return () => {}
  const mq = window.matchMedia(QUERY)
  mq.addEventListener('change', onChange)
  return () => mq.removeEventListener('change', onChange)
}

const systemReduced = () => typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia(QUERY).matches

/** null = 跟随系统；true / false = 强制（Storybook 工具栏） */
export const ReducedMotionOverride = createContext<boolean | null>(null)

/** 当前是否减少动效：上层强制了就用强制值，否则跟随系统，系统设置改了会重新渲染 */
export function useReducedMotion(): boolean {
  const forced = useContext(ReducedMotionOverride)
  const system = useSyncExternalStore(subscribe, systemReduced, () => false)
  return forced ?? system
}
