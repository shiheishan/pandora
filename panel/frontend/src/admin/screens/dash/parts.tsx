import { ArrowRight01Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { errorRef } from '../../../core/error-ref'
import { href } from '../../../core/router'
import { Button, Skeleton } from '../../../ui'
import { type Target, targetPath } from './logic'

// 仪表盘各卡共用的小件：卡片、箭头链接、卡内空状态 / 出错 / 骨架。

export function targetHref(target: Target): string {
  return href(targetPath(target), target.query)
}

/** 整行可点的行（待办、系统状态）：悬停浅底，焦点环画在行内 */
export const ROW_LINK =
  'transition-colors duration-(--motion-dur-fast) hover:bg-sunken focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring'

/** 区块：标题行（标题、灰色小字、右侧操作）、内容、页脚。不画框；不裁切溢出，菜单与提示要能伸出去 */
export function Panel({
  id,
  title,
  sub,
  extra,
  footer,
  className,
  children,
}: {
  id: string
  title: string
  sub?: ReactNode
  extra?: ReactNode
  footer?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <section
      aria-labelledby={id}
      className={cn(
        // 不画框（xiaobai 12-25「去掉多余的线框」）：后台的内容面板已经是一层容器，区块靠间距和标题分开。
        // 行左右各留 --dash-pad 给悬停底色，内容区往外扩同样的宽度，所以行里的文字仍和标题左对齐；旧表格的两个边距量跟着取它
        'flex min-w-0 flex-col [--dash-pad:8px] [--row-pad-inline:var(--dash-pad)] [--table-edge-pad:var(--dash-pad)]',
        className,
      )}
    >
      <header className="flex min-h-10 flex-wrap items-center gap-x-2 gap-y-2 pb-1">
        <h2 id={id} className="text-heading">
          {title}
        </h2>
        {sub != null && <span className="text-label text-muted-foreground tabular-nums">{sub}</span>}
        {extra != null && <div className="ml-auto flex flex-wrap items-center gap-2">{extra}</div>}
      </header>
      <div className="-mx-(--dash-pad) flex min-w-0 flex-1 flex-col">{children}</div>
      {footer != null && (
        <footer className="flex min-h-10 flex-wrap items-center gap-x-4 gap-y-1 border-t border-border py-2 text-label text-muted-foreground">
          {footer}
        </footer>
      )}
    </section>
  )
}

const TEXT_ACTION =
  'inline-flex items-center gap-1 rounded-sm text-label whitespace-nowrap text-muted-foreground transition-colors duration-(--motion-dur-fast) hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring'

const Arrow = () => <HugeiconsIcon icon={ArrowRight01Icon} size={14} strokeWidth={1.8} aria-hidden="true" />

/** 带右箭头的灰色文字链接（「全部节点 ›」） */
export function ArrowLink({ to, children }: { to: Target; children: ReactNode }) {
  return (
    <a className={TEXT_ACTION} href={targetHref(to)}>
      {children}
      <Arrow />
    </a>
  )
}

/** 与 ArrowLink 同样式的按钮；dialog 时打开抽屉、带箭头 */
export function TextAction({ dialog, children, ...rest }: { dialog?: boolean; children: ReactNode; onClick: () => void; disabled?: boolean; 'aria-expanded'?: boolean }) {
  return (
    <button type="button" className={cn(TEXT_ACTION, 'cursor-pointer disabled:cursor-not-allowed disabled:opacity-50')} aria-haspopup={dialog ? 'dialog' : undefined} {...rest}>
      {children}
      {dialog && <Arrow />}
    </button>
  )
}

/** 卡内空状态：一句标题、一句说明、一个去处理的链接（各图的「还没有…」） */
export function CardEmpty({ title, text, link }: { title: string; text: string; link?: { label: string; to: Target } }) {
  return (
    <div className="flex min-h-40 flex-1 flex-col justify-center gap-2 px-(--dash-pad) py-6">
      <span className="text-body">{title}</span>
      <span className="text-label text-muted-foreground">{text}</span>
      {link && (
        <span>
          <ArrowLink to={link.to}>{link.label}</ArrowLink>
        </span>
      )}
    </div>
  )
}

/** 卡片内的失败：说明哪块没取到 + 服务端文案 + 重试；其它卡片不受影响（DASH-01 局部失败） */
export function CardError({ what, error, onRetry }: { what: string; error: unknown; onRetry: () => void }) {
  // 读取失败有排障编号就带上（与 ui/QueryView 同口径，不分 4xx / 5xx）
  const ref = errorRef(error)
  const message = `${error instanceof Error ? error.message : '未知错误'}${ref ? `（排障编号 ${ref}）` : ''}`
  return (
    <div className="flex flex-wrap items-center gap-2 px-(--dash-pad) py-3 text-label text-muted-foreground" role="alert">
      <span>
        {what}加载失败：{message}
      </span>
      <Button variant="secondary" size="xs" onClick={onRetry}>
        重试
      </Button>
    </div>
  )
}

/** 行列表（待办、系统状态）的骨架：两行字一行，行高与内边距同真行；lead 时行首多一个数字块 */
export function RowsSkeleton({ rows, lead = false }: { rows: number; lead?: boolean }) {
  return (
    <div role="status" aria-label="加载中" aria-busy="true">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className={cn('flex items-center gap-3 border-b border-border px-(--dash-pad) last:border-b-0', lead ? 'py-2.5' : 'py-2')}>
          {lead && <Skeleton width={32} height={32} radius={6} className="flex-none" />}
          <span className="min-w-0 flex-1">
            <span className="flex h-[1lh] items-center text-body"><Skeleton width="38%" height={12} /></span>
            <span className="flex h-[1lh] items-center text-label"><Skeleton width="62%" height={10} /></span>
          </span>
        </div>
      ))}
    </div>
  )
}

/** 卡内骨架：rows 行、每行 height 高 */
export function PanelSkeleton({ rows = 5, height = 14 }: { rows?: number; height?: number }) {
  return (
    <div className="flex flex-col gap-3 px-(--dash-pad) py-(--space-16)" role="status" aria-label="加载中">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} height={height} />
      ))}
    </div>
  )
}
