import { useEffect } from 'react'
import { useAppearance, type Appearance } from './queries'

// ---------------------------------------------------------------------------
// 用户端界面（skin）：生效主题带一个 skin，决定外框与各页用哪套外观。
// classic 是现有界面；qiqiyun 是七七云主题（顶部导航外框 + 各页在 <html data-skin="qiqiyun"> 下的样式）。
// 真相在 <html data-skin> 上：样式只看它；classic 不写这个属性，现有样式一条不受影响。
// 最近一次的值缓存在 localStorage：冷启动先按它选外框、预载分包，appearance 回来后以接口为准。
// ---------------------------------------------------------------------------
export type Skin = 'classic' | 'qiqiyun'

export const SKIN_STORAGE_KEY = 'pandora-portal-skin'

export const skinOf = (appearance: Appearance | undefined): Skin => (appearance?.theme?.skin === 'qiqiyun' ? 'qiqiyun' : 'classic')

interface StorageLike {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

function defaultStorage(): StorageLike | null {
  try {
    return window.localStorage
  } catch {
    return null
  }
}

/** 缓存里的界面；没有或被改过按 null（调用方决定等接口还是用缺省）。 */
export function readCachedSkin(storage: StorageLike | null = defaultStorage()): Skin | null {
  try {
    const value = storage?.getItem(SKIN_STORAGE_KEY)
    return value === 'qiqiyun' || value === 'classic' ? value : null
  } catch {
    return null
  }
}

export function writeCachedSkin(skin: Skin, storage: StorageLike | null = defaultStorage()): void {
  try {
    storage?.setItem(SKIN_STORAGE_KEY, skin)
  } catch {
    // 存不进去：下次冷启动多等一次接口
  }
}

/** 把界面写到 <html data-skin>：classic 不写属性（清掉）。 */
export function applySkinAttribute(skin: Skin, root: HTMLElement = document.documentElement): void {
  if (skin === 'classic') root.removeAttribute('data-skin')
  else root.setAttribute('data-skin', skin)
}

export interface SkinState {
  /** 已确定的界面；还没拿到接口、缓存里也没有时为 null */
  skin: Skin | null
}

/**
 * 当前界面：接口回来后以接口为准，接口失败退回 classic；回来之前用缓存，缓存也没有返回 null。
 * 副作用：同步 <html data-skin> 与缓存。
 */
export function useSkin(): SkinState {
  const { data, isError } = useAppearance()
  const skin: Skin | null = data ? skinOf(data) : isError ? 'classic' : readCachedSkin()

  useEffect(() => {
    if (!skin) return
    applySkinAttribute(skin)
    // 七七云的角色令牌覆盖按需加载：classic 站点不下载这份样式
    if (skin === 'qiqiyun') void import('./skins/qiqiyun/skin.css')
    if (data) writeCachedSkin(skin)
  }, [skin, data])

  return { skin }
}
