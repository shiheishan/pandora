import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { cn } from '@/lib/utils'

// ---------------------------------------------------------------------------
// 量出来的骨架：把加载完会出现的内容用样例数据先排一遍版（看不见字），再在每行字、每个控件的位置上盖一块灰条。
// 骨架占的地方和真内容一样，数据回来时页面不跳。做法取自 skullet（https://skullet.lochie.me）；没有直接用它：
// 它的 React 版每页渲染一个内联 <style>，入口页 CSP（style-src 'self'）会拦下并报违规。这里的位置都经 style 属性
// （CSSOM 赋值）给，不受 style-src 约束。
// ---------------------------------------------------------------------------

/** 画成一整块的元素：控件与图。其余只给文字按行画条，容器的底色与边框照原样留着 */
const BLOCKS = 'button, [data-slot="button"], input, select, textarea, img, svg, canvas'

interface Bar {
  left: number
  top: number
  width: number
  height: number
  radius: string
}

function measure(ghost: HTMLElement): Bar[] {
  const origin = ghost.getBoundingClientRect()
  const bars: Bar[] = []

  for (const el of ghost.querySelectorAll<HTMLElement>(BLOCKS)) {
    // 按钮里的图标随按钮一块，不另画
    if (el.parentElement?.closest(BLOCKS)) continue
    const r = el.getBoundingClientRect()
    if (r.width < 2 || r.height < 2) continue
    // 图标、图片自己没有圆角：给一点，不画成直角方块
    const radius = getComputedStyle(el).borderRadius
    bars.push({ left: r.left - origin.left, top: r.top - origin.top, width: r.width, height: r.height, radius: parseFloat(radius) > 0 ? radius : '4px' })
  }

  const walker = document.createTreeWalker(ghost, NodeFilter.SHOW_TEXT)
  const range = document.createRange()
  let line: Bar | null = null
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const parent = node.parentElement
    if (!parent || !node.nodeValue?.trim() || parent.closest(BLOCKS)) continue
    const size = parseFloat(getComputedStyle(parent).fontSize)
    range.selectNodeContents(node)
    for (const r of range.getClientRects()) {
      // 只给读屏的字（裁成 1px）不画
      if (r.width < 2 || r.height < 2) continue
      // 灰条比行框矮：约等于字面高度，在行里居中
      const height = Math.round(size * 0.72)
      const top = r.top - origin.top + (r.height - height) / 2
      const left = r.left - origin.left
      const sameLine = line !== null && Math.abs(line.top + line.height / 2 - (top + height / 2)) < Math.max(line.height, height) / 2
      // 同一行上挨着的几段字（「每月 100G 流量」是三个文字节点）并成一条
      if (line && sameLine && left >= line.left && left - (line.left + line.width) < size) {
        const bottom = Math.max(line.top + line.height, top + height)
        line.top = Math.min(line.top, top)
        line.height = bottom - line.top
        line.width = left + r.width - line.left
      } else {
        line = { left, top, width: r.width, height, radius: '6px' }
        bars.push(line)
      }
    }
  }
  return bars
}

export interface SkeletonOfProps {
  /** 加载完会出现的内容，用样例数据渲染。里面的动效要关掉（量位置时元素得已经在原位） */
  children: ReactNode
  /** 读给读屏的话 */
  label?: string
  className?: string
}

/** 骨架屏：children 是用样例数据画的真实内容，画出来的是它的轮廓。尺寸变了（窗口变宽、字体载入）会重新量 */
export function SkeletonOf({ children, label = '加载中', className }: SkeletonOfProps) {
  const ghost = useRef<HTMLDivElement>(null)
  const [bars, setBars] = useState<readonly Bar[]>([])

  useLayoutEffect(() => {
    const el = ghost.current
    if (!el) return
    const update = () => setBars(measure(el))
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  return (
    <div data-slot="skeleton-of" role="status" aria-busy="true" aria-label={label} className={cn('relative', className)}>
      <div
        ref={ghost}
        inert
        aria-hidden="true"
        className="select-none **:text-transparent! **:data-[slot=button]:invisible! [&_:is(button,input,select,textarea,img,svg,canvas)]:invisible!"
      >
        {children}
      </div>
      {/* 灰条晚 0.3 秒出现：数据回来得快就只看到空的卡片框，不闪一下灰条 */}
      <div aria-hidden="true" className="pointer-events-none absolute inset-0 animate-skeleton opacity-0 motion-reduce:animate-none motion-reduce:opacity-100">
        {bars.map((b, i) => (
          <span key={i} className="absolute bg-[var(--surface-3)]" style={{ left: b.left, top: b.top, width: b.width, height: b.height, borderRadius: b.radius }} />
        ))}
      </div>
    </div>
  )
}
