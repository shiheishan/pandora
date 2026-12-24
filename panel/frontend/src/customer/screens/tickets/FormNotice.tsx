import { useId, useState } from 'react'
import { Icon } from '../../kit'
import css from './FormNotice.module.css'

/**
 * 建单前的自查提示卡：首行作标题，其余每行一段（后台按行写，如「1. …」）。
 * 对所有工单显示，不按分类收（xiaobai 12-24 交主线程定）：内容是管理员自己填的，可能是放假通知这类和分类无关的话。
 * 每次打开新建页都展开；收起只在这一次有效，不记住——目的就是每次提交前都看到。
 */
export function FormNotice({ text }: { text: string }) {
  const [open, setOpen] = useState(true)
  const bodyId = useId()
  const lines = text.split('\n').map((l) => l.trim())
  const title = lines[0]
  const rest = lines.slice(1).filter(Boolean)
  return (
    <section className={css.notice} aria-label="提交前请先看">
      <div className={css.noticeHead}>
        <Icon name="help" size={18} className={css.noticeIcon} />
        <strong className={css.noticeTitle}>{title}</strong>
        {rest.length > 0 && (
          <button type="button" className={css.noticeToggle} aria-expanded={open} aria-controls={bodyId} onClick={() => setOpen((v) => !v)}>
            {open ? '收起' : '展开'}
          </button>
        )}
      </div>
      {rest.length > 0 && open && (
        <div id={bodyId} className={css.noticeBody}>
          {rest.map((l, i) => (
            <p key={i}>{l}</p>
          ))}
        </div>
      )}
    </section>
  )
}
