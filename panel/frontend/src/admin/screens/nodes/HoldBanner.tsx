import { useLayoutEffect, useRef, type ReactNode } from 'react'

/**
 * 详情页横幅的外框（节点、服务器共用）。事情处理完（settled）换成的那句通常更短，
 * 保持处理前的高度，下面的内容不往上跳（设计规范第 16 节）
 */
export function HoldBanner({ settled, children }: { settled: boolean; children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const height = useRef(0)
  useLayoutEffect(() => {
    const el = box.current?.firstElementChild
    if (!(el instanceof HTMLElement)) return
    el.style.minHeight = settled ? `${height.current}px` : ''
    if (!settled) height.current = el.offsetHeight
  })
  // contents：外框不占位，横幅与下面内容的间距照旧
  return (
    <div ref={box} style={{ display: 'contents' }}>
      {children}
    </div>
  )
}
