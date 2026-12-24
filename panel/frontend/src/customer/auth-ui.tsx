// 登录页各表单共用的小件：子页的返回与标题、行内文字按钮、整张表单的错误。只引具体文件，首屏体积有上限（panel/web/app_test.go）
import type { ReactNode } from 'react'
import { Icon } from './kit/Icon'

const FOCUS = 'cursor-pointer rounded-sm outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring'

/** 表单的竖排间距 */
export const FORM = 'mt-4 flex flex-col gap-4'

/** 行内文字按钮：改邮箱、忘记密码、换一种方式 */
export function LinkButton({ onClick, className = '', children }: { onClick: () => void; className?: string; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className={`${FOCUS} text-label font-semibold whitespace-nowrap text-(--link) transition-colors hover:text-foreground ${className}`}>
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

/** 不属于某个输入框的错误（人机验证、整张表单） */
export function FormError({ children }: { children: ReactNode }) {
  return children ? (
    <p className="text-label text-destructive" role="alert">
      {children}
    </p>
  ) : null
}
