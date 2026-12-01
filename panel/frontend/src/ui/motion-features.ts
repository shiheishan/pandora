// Motion 的特性包（动画、手势、拖动、布局动画）。只由 ui/motion.tsx 经动态 import() 按需取：
// 第一次渲染 m 组件时才下载，不进任何入口块（构建守卫见 vite.config.ts 的 motionGuard）。
export { domMax as default } from 'motion/react'
