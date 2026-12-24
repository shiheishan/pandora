import { useId, useState } from 'react'
import { Reveal } from '../../../ui'
import { Icon } from '../../kit'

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
    <section data-slot="form-notice" aria-label="提交前请先看" className="rounded-xl bg-warn-soft px-4 py-3 text-label text-foreground">
      <div className="flex items-start gap-2">
        <Icon name="help" size={18} className="mt-0.5 shrink-0 text-warn" />
        <strong className="min-w-0 flex-1 font-semibold wrap-anywhere">{title}</strong>
        {rest.length > 0 && (
          <button
            type="button"
            className="shrink-0 cursor-pointer rounded-md px-1 text-warn outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
            aria-expanded={open}
            aria-controls={bodyId}
            onClick={() => setOpen((v) => !v)}
          >
            {open ? '收起' : '展开'}
          </button>
        )}
      </div>
      <div id={bodyId}>
        <Reveal open={open && rest.length > 0} className="flex flex-col gap-1 pt-2 wrap-anywhere">
          {rest.map((l, i) => (
            <p key={i}>{l}</p>
          ))}
        </Reveal>
      </div>
    </section>
  )
}
