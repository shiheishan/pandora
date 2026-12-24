import type { CSSProperties } from 'react'
import { cx } from './cx'
import css from './Skeleton.module.css'

export interface SkeletonProps {
  width?: CSSProperties['width']
  height?: CSSProperties['height']
  radius?: CSSProperties['borderRadius']
  className?: string
}

export function Skeleton({ width = '100%', height = 12, radius, className }: SkeletonProps) {
  return <span aria-hidden="true" className={cx(css.skeleton, className)} style={{ width, height, borderRadius: radius }} />
}

/**
 * 加载占位的形状：照加载完会出现的内容选，数据回来时页面不跳。
 * rows 列表行（图标 + 两行字 + 行尾）；table 表格（表头 + 几列）；detail 详情页（标题 + 两栏事实）；
 * settings 设置页（分组标题 + 左字右控件）；thread 对话（左右气泡）
 */
export type SkeletonShape = 'rows' | 'table' | 'detail' | 'settings' | 'thread'

export interface SkeletonViewProps {
  shape?: SkeletonShape
  /** 行数（detail 是事实条数），默认 3 */
  rows?: number
  /** 读屏念的名字，默认「加载中」 */
  label?: string
  className?: string
}

// 每行宽度错开一点，不像一排一样长的条；按行号取，渲染结果固定
const WIDTHS = ['62%', '48%', '71%', '55%', '66%', '44%']
const width = (i: number, shift = 0) => WIDTHS[(i + shift) % WIDTHS.length]
const each = <T,>(n: number, f: (i: number) => T) => Array.from({ length: n }, (_, i) => f(i))

/** 页面一块内容的加载占位，带读屏状态。新做的 Tailwind 页面要形状完全对上时用 components/ui/skeleton-of */
export function SkeletonView({ shape = 'rows', rows = 3, label = '加载中', className }: SkeletonViewProps) {
  return (
    <div className={cx(css.view, css[shape], className)} role="status" aria-busy="true" aria-label={label} data-shape={shape}>
      {shape === 'rows' &&
        each(rows, (i) => (
          <div key={i} className={css.row}>
            <Skeleton width={36} height={36} radius="var(--radius-control)" />
            <span className={css.lines}>
              <Skeleton width={width(i)} height={14} />
              <Skeleton width={width(i, 3)} height={10} />
            </span>
            <Skeleton width={64} height={14} />
          </div>
        ))}
      {shape === 'table' && (
        <>
          <div className={cx(css.tr, css.th)}>
            {each(4, (c) => (
              <Skeleton key={c} width={c === 0 ? 72 : 48} height={10} />
            ))}
          </div>
          {each(rows, (i) => (
            <div key={i} className={css.tr}>
              {each(4, (c) => (
                <Skeleton key={c} width={width(i, c)} height={14} />
              ))}
            </div>
          ))}
        </>
      )}
      {shape === 'detail' && (
        <>
          <div className={css.head}>
            <Skeleton width="38%" height={22} />
            <Skeleton width="24%" height={12} />
          </div>
          <div className={css.facts}>
            {each(rows * 2, (i) => (
              <span key={i} className={css.fact}>
                <Skeleton width={56} height={10} />
                <Skeleton width={width(i)} height={14} />
              </span>
            ))}
          </div>
        </>
      )}
      {shape === 'settings' && (
        <>
          <Skeleton width={96} height={12} />
          {each(rows, (i) => (
            <div key={i} className={css.setting}>
              <span className={css.lines}>
                <Skeleton width={width(i, 1)} height={14} />
                <Skeleton width={width(i, 4)} height={10} />
              </span>
              <Skeleton width={i % 2 === 0 ? 40 : 160} height={i % 2 === 0 ? 22 : 32} radius={i % 2 === 0 ? 'var(--radius-pill)' : 'var(--radius-control)'} />
            </div>
          ))}
        </>
      )}
      {shape === 'thread' &&
        each(rows, (i) => (
          <div key={i} className={cx(css.bubble, i % 2 === 1 && css.mine)}>
            <Skeleton width={width(i)} height={i % 2 === 0 ? 56 : 40} radius="var(--radius-card)" />
          </div>
        ))}
    </div>
  )
}
