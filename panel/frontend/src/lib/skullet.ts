import { useLayoutEffect, useRef } from 'react'

const DELAY = 300
let loaded: typeof import('./skullet-paint') | undefined

// 延迟的是占位，不是请求和内容。短请求省掉逐行测量和动画。
export function drawSkeleton(node: HTMLElement | null) {
  if (!node) return
  let active = true
  let ghost: import('skullet/internal').Ghost | undefined
  const timer = window.setTimeout(async () => {
    node.style.opacity = '1'
    // 动画不进首屏包，下载失败也不影响正文。
    loaded ??= await import('./skullet-paint').catch(() => undefined)
    if (active) ghost = loaded?.paint(node)
  }, window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : DELAY)
  return () => {
    active = false
    clearTimeout(timer)
    ghost?.destroy()
  }
}

// 已经显示过占位才过渡；缓存命中、快速返回和后台刷新都直接显示。
export function useSkeletonReveal(pending: boolean) {
  const ref = useRef<HTMLDivElement>(null)
  const start = useRef<number | null>(null)
  useLayoutEffect(() => {
    if (pending) {
      start.current = performance.now()
      return
    }
    const node = ref.current
    if (node && start.current !== null && performance.now() - start.current >= DELAY) {
      void loaded?.fadeIn(node, 'together')
    }
    start.current = null
  }, [pending])
  return ref
}
