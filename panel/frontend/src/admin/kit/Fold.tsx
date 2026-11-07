import type { ReactNode } from 'react'
import css from './Fold.module.css'

/**
 * 「高级」折叠组：标题行一直可见，点开才显示里面的卡片 / 设置。
 * 受控：open 由页面决定（有内容已配置、有校验错误时自动展开），onToggle 回报用户点开点合。
 * 折叠时里面的内容不渲染，所以页面不要把「必须一起保存」的字段只放在折叠组里而不提示。
 */
export function Fold({ title, hint, open, onToggle, children }: { title: string; hint?: string; open: boolean; onToggle: (open: boolean) => void; children: ReactNode }) {
  return (
    <details className={css.fold} open={open} onToggle={(e) => onToggle(e.currentTarget.open)}>
      <summary className={css.head}>
        <span className={css.title}>{title}</span>
        {hint && <span className={css.hint}>{hint}</span>}
      </summary>
      <div className={css.body}>{children}</div>
    </details>
  )
}
