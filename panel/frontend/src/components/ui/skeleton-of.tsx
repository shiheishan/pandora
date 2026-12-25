import type { ReactNode } from 'react'
import { drawSkeleton } from '@/lib/skullet'
import 'skullet/styles.css'

export interface SkeletonOfProps {
  children: ReactNode
  label?: string
  className?: string
}

// React 19 下 skullet/react 会插入内联样式。直接用同包的绘制层与静态 CSS，保留入口页 CSP。
// 只量样例，不记录真实账号的页面。整块控件不应露出可点击的底色。
export function SkeletonOf({ children, label = '加载中', className }: SkeletonOfProps) {
  return (
    <div data-slot="skeleton-of" role="status" aria-busy="true" aria-label={label} className={className}>
      <div ref={drawSkeleton} skullet-loading="" inert aria-hidden="true">
        <div skullet-ghost="" className="**:text-transparent! **:data-[slot=button]:invisible! [&_button]:invisible!">{children}</div>
      </div>
    </div>
  )
}
