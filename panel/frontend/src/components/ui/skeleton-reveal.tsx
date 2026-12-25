import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { fadeIn, fadeOut } from 'skullet/internal'

// 正文直接占据最终位置。只让上一帧的占位浮在原处退场，不推挤正文，也不拦点击。
export function SkeletonReveal({ pending, fallback, children, mode = 'sweep' }: {
  pending: boolean
  fallback: ReactNode
  children?: ReactNode
  mode?: 'sweep' | 'together'
}) {
  const [phase, setPhase] = useState({ pending, show: pending, cycle: 0 })
  const placeholder = useRef<HTMLDivElement>(null)
  const content = useRef<HTMLDivElement>(null)
  const start = useRef(0)
  // 若退场中又开始加载，换掉已被固定在旧位置的那一层。
  if (pending !== phase.pending) {
    setPhase({ pending, show: true, cycle: phase.cycle + Number(pending) })
  }

  useLayoutEffect(() => {
    const old = placeholder.current
    const next = content.current
    if (!old) return
    if (!next) {
      start.current = performance.now()
      return
    }
    // 和官方 sweep 一样，短请求直接交接，慢请求才播放揭示动画。
    const done = fadeOut(old)
    void fadeIn(next, performance.now() - start.current < 150 ? { duration: 0 } : mode)
    void done.then(() => {
      if (placeholder.current === old) setPhase((prev) => ({ ...prev, show: false }))
    })
  }, [pending, mode])

  return (
    <div className="relative min-w-0">
      {phase.show && (
        <div key={phase.cycle} ref={placeholder} aria-hidden={!pending} inert={!pending}>
          <div skullet-own="">{fallback}</div>
        </div>
      )}
      {!pending && <div ref={content} skullet-pane="">{children}</div>}
    </div>
  )
}
