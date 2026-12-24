import { useId, type ReactNode } from 'react'
import { IconChevronDown, Reveal } from '../../ui'
import css from './Fold.module.css'

/**
 * 「高级」折叠组：标题行一直可见，点开才显示里面的卡片 / 设置。
 * 受控：open 由页面决定（有内容已配置、有校验错误时自动展开），onToggle 回报用户点开点合。
 * 折叠时里面的内容仍然挂载（只是看不见、点不到），草稿和进行中的任务不会丢；看不见的重要状态要靠页面自己强制展开。
 * 不画框（12-06，xiaobai「又是一个带框的折叠块」）：标题行和页面内容同一左缘，后面一个箭头表示能展开，
 * 展开后的内容直接接在下面，和所在的组用组内间距。
 * 展开收起经 ui 的 Reveal 过渡（12-24 之前是 <details>，一点开下面的内容一帧下移几百像素）。
 */
export function Fold({ title, hint, open, onToggle, children }: { title: string; hint?: string; open: boolean; onToggle: (open: boolean) => void; children: ReactNode }) {
  const bodyId = useId()
  return (
    <div className={css.fold} data-open={open || undefined}>
      <button type="button" className={css.head} aria-expanded={open} aria-controls={bodyId} onClick={() => onToggle(!open)}>
        <span className={css.title}>{title}</span>
        {hint && <span className={css.hint}>{hint}</span>}
        <IconChevronDown className={css.chevron} />
      </button>
      <div id={bodyId}>
        <Reveal open={open} keepMounted className={css.body}>
          {children}
        </Reveal>
      </div>
    </div>
  )
}
