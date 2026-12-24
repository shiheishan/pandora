// 登录页各表单共用的小件：子页的返回与标题、行内文字按钮、整张表单的错误。只引具体文件，首屏体积有上限（panel/web/app_test.go）
import { useEffect, useRef, type ReactNode } from 'react'
import { Icon } from './kit/Icon'

const FOCUS = 'cursor-pointer rounded-sm outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring'

/** 表单的竖排间距。每个字段下面固定占一行（没有提示时用 LINE 占着），所以字段之间只再留一点 */
export const FORM = 'mt-4 flex flex-col gap-2'

/** 字段下面那一行空着时的占位：报错写进同一行，下面的字段和按钮不挪（design-spec.md 第 16 节） */
export const LINE = '\u00a0'

/** 这张表单从页面上消失（换页签、返回、后退）时中止的信号，在事件里取 */
export function useLeaveSignal(): () => AbortSignal {
  const controller = useRef<AbortController | null>(null)
  useEffect(() => {
    const mine = new AbortController()
    controller.current = mine
    return () => mine.abort()
  }, [])
  return () => controller.current!.signal
}

/** 行内文字按钮的样子；弹层的触发按钮这类不能直接用 LinkButton 的地方用它 */
export const LINK = `${FOCUS} text-label font-semibold whitespace-nowrap text-(--link) transition-colors hover:text-foreground`

/** 行内文字按钮：改邮箱、忘记密码、换一种方式 */
export function LinkButton({ onClick, className = '', children }: { onClick: () => void; className?: string; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className={`${LINK} ${className}`}>
      {children}
    </button>
  )
}

/** 子页的头：返回、标题、至多一句说明 */
export function SubpageHead({ title, onBack, children }: { title: string; onBack?: () => void; children?: ReactNode }) {
  return (
    <>
      {onBack && (
        <button type="button" onClick={onBack} className={`${FOCUS} mb-3 -ml-1 inline-flex items-center gap-1 p-1 text-label text-muted-foreground transition-colors hover:text-foreground`}>
          <Icon name="chev" size={16} className="rotate-180" />
          返回
        </button>
      )}
      <h2 className="text-heading">{title}</h2>
      {children && <p className="mt-1.5 text-label text-muted-foreground [&_b]:font-semibold [&_b]:break-all [&_b]:text-foreground">{children}</p>}
    </>
  )
}

/** 不属于某个输入框的错误：写在主按钮下面，按钮不挪 */
export function FormError({ children }: { children: ReactNode }) {
  return children ? (
    <p className="mt-3 animate-enter text-label text-destructive" role="alert">
      {children}
    </p>
  ) : null
}

/** 人机验证与它自己的错误：错误占验证下面固定的一行。没开验证时什么都不画 */
export function CaptchaSlot({ element, error }: { element: ReactNode; error?: ReactNode }) {
  return element ? (
    <div className="flex flex-col gap-1">
      {element}
      <p className="min-h-[1lh] text-label text-destructive" role={error ? 'alert' : undefined}>
        {error}
      </p>
    </div>
  ) : null
}
