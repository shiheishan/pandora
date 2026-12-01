import { AnimatePresence, LazyMotion, MotionConfig, type AnimatePresenceProps, type Transition } from 'motion/react'
import type { PropsWithChildren, ReactNode } from 'react'
import { MOTION_SPRING } from '../styles/design-tokens'
import { useReducedMotion } from './reduced-motion'

// ---------------------------------------------------------------------------
// Motion（motion 包）的唯一出口（规划第 9 节「过渡动画和微反馈」，用户 11-30 定）。
// - 只给登录后的用户端页面用（customer/Shell.tsx 与 customer/screens/**），只用于 CSS 做不好的四类：
//   可打断的弹簧、手势拖动、列表重排与共享元素的布局动画、组件卸载时的退场（Presence）。
//   按下、悬停、开关这类简单反馈照样用 CSS 动效令牌。公开页（首页、登录、注册、找回）和管理后台一律不用。
//   守卫：eslint.config.js 的 no-restricted-imports（别处不许引 motion 包，也不许引这个出口）；
//   vite.config.ts 的 motionGuard（后台产物、用户端入口块及其同步依赖里不许有 Motion 的代码）。
// - 不经 ui/index.ts 转出：index 被后台和公开页引用，转出就把 Motion 带进它们的包里。
// - LazyMotion strict：只能用 m.*，写了完整的 motion.* 组件直接报错；特性包 motion-features.ts 动态取，
//   第一次渲染 m 组件时才下载。
// - 弹簧参数取动效令牌 MOTION_SPRING（与 CSS 的 --motion-ease-spring 同一组），页面不写死。
// - 减少动态效果跟 useReducedMotion() 走（Storybook 的开关也能强制）：开了就不做位移、缩放类的动画。
// - CSP：style-src 只放行 'self'。Presence 的 popLayout 模式会在运行时插 <style>，被 CSP 拦掉，所以 Presence 不收它。
// ---------------------------------------------------------------------------

const loadFeatures = () => import('./motion-features').then((mod) => mod.default)

/** 登录后页面里弹簧动画的缺省过渡（与 CSS 弹簧手感一致） */
export const SPRING: Transition = { type: 'spring', visualDuration: MOTION_SPRING.visualDuration, bounce: MOTION_SPRING.bounce }

/** 包在用到 m 组件的那一层外面（用户端外框挂一次即可）；没有它 m 组件不会动 */
export function MotionProvider({ children }: { children: ReactNode }) {
  const reduced = useReducedMotion()
  return (
    <LazyMotion features={loadFeatures} strict>
      <MotionConfig reducedMotion={reduced ? 'always' : 'never'} transition={SPRING}>
        {children}
      </MotionConfig>
    </LazyMotion>
  )
}

export type PresenceProps = PropsWithChildren<Omit<AnimatePresenceProps, 'mode'> & { mode?: 'sync' | 'wait' }>

/** 组件卸载时的退场（AnimatePresence）；mode 只有 sync / wait，popLayout 会插 <style> 被 CSP 拦掉 */
export function Presence(props: PresenceProps) {
  return <AnimatePresence {...props} />
}

export { m } from 'motion/react'
