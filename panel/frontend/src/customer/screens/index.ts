import type { ComponentType } from 'react'
import { parseHash } from '../../core/router'
import { preloadable } from '../../shell/preloadable'
import type { PageKey } from '../pages'

/** 页面入参：页面之后剩下的路径段（已解码），如 #/orders/<订单 id> → rest = [订单 id]；查询串用 core/router 的 useHashLocation 读 */
export interface CustomerScreenProps {
  rest: string[]
}

type Loader = () => Promise<{ default: ComponentType<CustomerScreenProps> }>

// 每页一个分包。加载函数单独留着：开机按地址先取当前页，与外框分包、恢复登录并行，不等外框渲染到页面才开始下（同后台 admin/screens/index.ts）。
const LOADERS: Readonly<Record<PageKey, Loader>> = {
  subs: () => import('./subs'),
  plans: () => import('./plans'),
  checkout: () => import('./checkout'),
  orders: () => import('./orders'),
  wallet: () => import('./wallet'),
  referral: () => import('./referral'),
  reseller: () => import('./reseller'),
  tickets: () => import('./tickets'),
  messages: () => import('./messages'),
  help: () => import('./help'),
  account: () => import('./account'),
  me: () => import('./me'),
}

const KEYS = Object.keys(LOADERS) as PageKey[]
// 同一页只真正取一次（失败后忘掉、下次重试）；已取回的直接渲染、不挂起（见 shell/preloadable.ts）
const ENTRIES = Object.fromEntries(KEYS.map((key) => [key, preloadable(() => LOADERS[key]().then((m) => m.default))])) as Record<
  PageKey,
  ReturnType<typeof preloadable<CustomerScreenProps>>
>

export const SCREENS = Object.fromEntries(KEYS.map((key) => [key, ENTRIES[key].Component])) as Readonly<
  Record<PageKey, ComponentType<CustomerScreenProps>>
>

/**
 * 按地址预取当前页的分包（认不出的页面按我的套餐，与 pages.ts 的 resolvePage 同口径；桌面打开 #/me 会多取一个包，不影响对错）。
 * 不预取的话，页面分包要等恢复登录回来、外框渲染到页面时才开始下，页面的接口跟着晚发。失败不管（真渲染时由页面边界处理）。
 */
export function preloadScreen(hash: string): Promise<unknown> {
  const [, head = ''] = parseHash(hash).path.split('/')
  return ENTRIES[Object.prototype.hasOwnProperty.call(LOADERS, head) ? (head as PageKey) : 'subs'].preload()
}
