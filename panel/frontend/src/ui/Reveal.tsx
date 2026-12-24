import { useEffect, useRef, useState, type ReactNode } from 'react'
import css from './Reveal.module.css'

export interface RevealProps {
  /** 里面的内容显不显示 */
  open: boolean
  children?: ReactNode
  /** 包在内容外面那一层的 className（内容自己的排版、内边距写在这里；收起时连内边距一起压到 0） */
  className?: string
  /** 收起时内容仍然挂着（只是看不见、点不到）：里面有没保存的草稿、进行中的任务时用 */
  keepMounted?: boolean
}

/** 过渡最长等多久：令牌最长 300ms，留足余量；过渡没触发（页面在后台、祖先被隐藏、旧浏览器直接展开）时不让状态卡着 */
const END_FALLBACK_MS = 500

type Phase = 'closed' | 'open' | 'closing'

/**
 * 展开收起的容器：open 变了以后，高度在 --motion-dur-base 内变过去（用户端 220ms，后台 140ms），下面的内容跟着平滑移开，
 * 不是一帧跳过去。减少动态效果时全局降级把时长压到接近 0，等于直接切换。
 *
 * - 收起的时候不挂载内容（和 `{open && …}` 一样：里面的查询不发、输入框不进 Tab 顺序；要留着草稿就给 keepMounted）；正在收起的那一段照最后一次打开时的内容画，
 *   所以调用方可以写 `<Reveal open={!!item}>{item && <Detail item={item} />}</Reveal>`。
 * - 一挂载就是打开的（页面加载时本来就展开着）不播动画：进页面不该看到一排东西在长高。
 * - 过渡期间内容被裁在容器里；展开稳定后不裁，里面的焦点圈、阴影、下拉照常露出来。
 * - 新挂载的内容从 0 长出来靠 CSS 的 @starting-style；不认它的旧浏览器直接展开，收起照样有过渡。
 *
 * 高度过渡要重排，只用在「点一下展开一段」这种地方；整页或整组卡片的进场用 animate-enter（设计规范第 13 节）。
 */
export function Reveal({ open, children, className, keepMounted = false }: RevealProps) {
  const [phase, setPhase] = useState<Phase>(open ? 'open' : 'closed')
  // 这次展开是从收起变来的（要播）；一挂载就打开的不算
  const [entered, setEntered] = useState(false)
  // 稳定展开后才放开裁切；一挂载就打开的直接算稳定
  const [settled, setSettled] = useState(open)
  // 最后一次打开时的内容：收起的那一段照它画
  const [kept, setKept] = useState<ReactNode>(children)
  const box = useRef<HTMLDivElement>(null)

  // open 变了就在这一次渲染里把阶段改过来（照 React 文档「属性变了调整状态」的写法，不经 effect 多画一帧）
  if (open && kept !== children) setKept(children)
  if (open && phase !== 'open') {
    setPhase('open')
    setEntered(true)
    setSettled(false)
  }
  if (!open && phase === 'open') {
    setPhase('closing')
    setSettled(false)
  }

  // 过渡播完：打开的放开裁切，收起的卸载内容
  const waiting = (phase === 'open' && !settled) || phase === 'closing'
  useEffect(() => {
    if (!waiting) return
    const el = box.current
    const finish = () => {
      if (phase === 'open') setSettled(true)
      else setPhase('closed')
    }
    const onEnd = (event: TransitionEvent) => {
      if (event.target === el && event.propertyName === 'grid-template-rows') finish()
    }
    el?.addEventListener('transitionend', onEnd)
    const timer = window.setTimeout(finish, END_FALLBACK_MS)
    return () => {
      el?.removeEventListener('transitionend', onEnd)
      window.clearTimeout(timer)
    }
  }, [waiting, phase])

  if (phase === 'closed' && !keepMounted) return null
  const shown = phase === 'open'
  return (
    <div
      ref={box}
      className={css.reveal}
      data-open={shown || undefined}
      data-enter={(shown && entered) || undefined}
      data-settled={(shown && settled) || undefined}
      data-closed={phase === 'closed' || undefined}
      inert={!shown || undefined}
    >
      {/* 两层：外面这层被压扁并裁切，className 落在里面那层——内边距写在被压扁的那层上是压不掉的 */}
      <div className={css.inner}>
        <div className={className}>{open || keepMounted ? children : kept}</div>
      </div>
    </div>
  )
}
