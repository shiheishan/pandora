import { lazy, type ComponentType, type LazyExoticComponent } from 'react'
import type { ModuleKey } from '../modules'

/** 页面入参：当前标签（无标签模块为 null）与标签之后剩下的路径段（已解码），如 #/users/list/<id> → rest = [id] */
export interface AdminScreenProps {
  tab: string | null
  rest: string[]
}

type AdminScreen = LazyExoticComponent<ComponentType<AdminScreenProps>>
type Loader = () => Promise<{ default: ComponentType<AdminScreenProps> }>

// 每个模块一个分包。加载函数单独留着，外框空闲时按它预取：切模块时分包已经在本地，不再出现「骨架 → 内容」的闪一下。
const LOADERS: Readonly<Record<ModuleKey, Loader>> = {
  dash: () => import('./dash'),
  setup: () => import('./setup'),
  tickets: () => import('./tickets'),
  users: () => import('./users'),
  plans: () => import('./plans'),
  billing: () => import('./billing'),
  marketing: () => import('./marketing'),
  nodes: () => import('./nodes'),
  defense: () => import('./defense'),
  content: () => import('./content'),
  system: () => import('./system'),
  security: () => import('./security'),
}

// 同一个加载函数只真正调一次：lazy 与预取共用同一个 promise
const pending = new Map<ModuleKey, ReturnType<Loader>>()
function load(key: ModuleKey): ReturnType<Loader> {
  let p = pending.get(key)
  if (!p) {
    p = LOADERS[key]()
    pending.set(key, p)
    // 失败时忘掉这次结果，下次点进去可以重试
    p.catch(() => pending.delete(key))
  }
  return p
}

export const SCREENS = Object.fromEntries((Object.keys(LOADERS) as ModuleKey[]).map((key) => [key, lazy(() => load(key))])) as Record<ModuleKey, AdminScreen>

/** 空闲时把还没加载的模块分包都取回来；失败不管（真点进去时由页面边界处理） */
export function preloadScreens(): () => void {
  const keys = (Object.keys(LOADERS) as ModuleKey[]).filter((k) => !pending.has(k))
  let i = 0
  let handle = 0
  const idle = typeof requestIdleCallback === 'function' ? requestIdleCallback : (cb: () => void) => window.setTimeout(cb, 300)
  const cancel = typeof cancelIdleCallback === 'function' ? cancelIdleCallback : window.clearTimeout
  const step = () => {
    const key = keys[i++]
    if (key === undefined) return
    load(key).catch(() => undefined)
    handle = idle(step) as unknown as number
  }
  handle = idle(step) as unknown as number
  return () => cancel(handle)
}
