import type { HTMLAttributes } from 'react'
import { cx } from './cx'
import css from './Tag.module.css'

// 状态五种，各有固定颜色：ok 正常、在线、已支付（绿）；info 进行中、处理中（蓝）；warn 要处理、快到限（橙黄）；
// danger 出错、离线、失败（红）；neutral 关闭、已结束、草稿（灰）。
// 另有 brand 当前套餐；brandSolid 推荐；outline 协议名等等宽文本
export type TagTone = 'ok' | 'warn' | 'danger' | 'info' | 'neutral' | 'brand' | 'brandSolid' | 'outline'
/** 状态标签用的五种（不含品牌色与描边） */
export type StatusTagTone = Extract<TagTone, 'ok' | 'warn' | 'danger' | 'info' | 'neutral'>

export interface TagProps extends HTMLAttributes<HTMLSpanElement> {
  tone?: TagTone
}

export function Tag({ tone = 'neutral', className, ...rest }: TagProps) {
  return <span className={cx(css.tag, css[tone], className)} {...rest} />
}

export interface CountBadgeProps extends HTMLAttributes<HTMLSpanElement> {
  count: number
  /** 超过即显示「max+」 */
  max?: number
}

/** 未读、待办数量的圆角标；0 不渲染 */
export function CountBadge({ count, max = 99, className, ...rest }: CountBadgeProps) {
  if (count <= 0) return null
  return (
    <span className={cx(css.count, className)} {...rest}>
      {count > max ? `${max}+` : count}
    </span>
  )
}
