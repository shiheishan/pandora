import { forwardRef, type AnchorHTMLAttributes, type ButtonHTMLAttributes, type ReactNode, type Ref } from 'react'
import { HugeiconsIcon, type IconSvgElement } from '@hugeicons/react'
import { cx } from './cx'
import css from './Button.module.css'

// ---------------------------------------------------------------------------
// 两端唯一的按钮（D3 把用户端 kit 的 Btn 并进来）。variant：
//   primary   实心品牌色（用户端竖向渐变），每个视图最多一个
//   hot       横向三色渐变，用户端每屏最主要的一个动作（「添加到 App」「充值」）；后台不用
//   outline   强调色描边
//   secondary 白底（后台描边；用户端无边框带浅投影，即原 Btn 的 soft），最常见的次按钮
//   ghost     无底无框的弱操作（「稍后支付」）
//   danger    危险操作（用户端实心红、后台红字红框，见角色令牌 --button-danger-*）
//   link      文字链接样式的按钮（后台「查看详情」）
// size 对应角色令牌的三档高度：md = --h-control，sm = --h-control-sm，xs = --h-control-xs；
// dialog 是弹窗底部按钮，由 Modal / Drawer 的操作区使用。
// 给 href 渲染成 <a>（页面跳转用链接，不用按钮加 onClick 改地址），外观相同；链接没有 busy 与 disabled。
// ---------------------------------------------------------------------------
export type ButtonVariant = 'primary' | 'hot' | 'outline' | 'secondary' | 'ghost' | 'danger' | 'link'
export type ButtonSize = 'md' | 'sm' | 'xs' | 'dialog'

interface ButtonLook {
  variant?: ButtonVariant
  size?: ButtonSize
  /** 通栏（宽 100%） */
  block?: boolean
  /** 在横排里平分剩余宽度（flex: 1） */
  grow?: boolean
  /** 文字前的图标（样稿里「新建」的加号、详情页头操作的图标），15px */
  icon?: IconSvgElement
}

export interface ButtonProps extends ButtonLook, ButtonHTMLAttributes<HTMLButtonElement> {
  href?: undefined
  /** 进行中：禁用并显示转圈，屏幕阅读器读到 aria-busy */
  busy?: boolean
}

export interface ButtonLinkProps extends ButtonLook, AnchorHTMLAttributes<HTMLAnchorElement> {
  href: string
}

function lookClass({ variant = 'secondary', size = 'md', block = false, grow = false }: ButtonLook, busy: boolean, className?: string) {
  return cx(css.button, css[variant], css[size], block && css.block, grow && css.grow, busy && css.busy, className)
}

function Inner({ icon, busy, children }: { icon?: IconSvgElement; busy: boolean; children: ReactNode }) {
  return (
    <>
      {busy && <span className={css.spinner} aria-hidden="true" />}
      {icon && !busy && <HugeiconsIcon icon={icon} size={15} strokeWidth={1.6} aria-hidden="true" />}
      {children}
    </>
  )
}

export const Button = forwardRef<HTMLButtonElement | HTMLAnchorElement, ButtonProps | ButtonLinkProps>(function Button(props, ref) {
  if (props.href !== undefined) {
    const { variant, size, block, grow, icon, className, children, ...rest } = props
    return (
      <a ref={ref as Ref<HTMLAnchorElement>} className={lookClass({ variant, size, block, grow }, false, className)} {...rest}>
        <Inner icon={icon} busy={false}>
          {children}
        </Inner>
      </a>
    )
  }
  const { variant, size, block, grow, icon, busy = false, disabled, type = 'button', className, children, ...rest } = props
  return (
    <button
      ref={ref as Ref<HTMLButtonElement>}
      type={type}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={lookClass({ variant, size, block, grow }, busy, className)}
      {...rest}
    >
      <Inner icon={icon} busy={busy}>
        {children}
      </Inner>
    </button>
  )
})

export interface IconButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children' | 'aria-label'> {
  /** 无障碍名称，同时作为悬停提示（title） */
  label: string
  icon: IconSvgElement
  /** md 32（默认）/ sm 28 / xs 24，与 Button 的高度档一致 */
  size?: 'md' | 'sm' | 'xs'
  /** 图标像素，默认 16 */
  iconSize?: number
}

export const IconButton = forwardRef<HTMLButtonElement, IconButtonProps>(function IconButton(
  { label, icon, size = 'md', iconSize = 16, type = 'button', className, title, ...rest },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      aria-label={label}
      title={title ?? label}
      className={cx(css.button, css[size], css.icon, className)}
      {...rest}
    >
      <HugeiconsIcon icon={icon} size={iconSize} strokeWidth={1.6} aria-hidden="true" />
    </button>
  )
})
