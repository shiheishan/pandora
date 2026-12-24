import { useState } from 'react'
import { isApiError } from '../../../core/api-error'
import { Lightbox } from '../../../ui'
import { useTicketImage, type Attachment } from './queries'
import css from './AttachmentView.module.css'

// 消息里的图片：缩略图一排，点开在看图层里看原图（只有图，没有标题和尺寸说明）。字节经带令牌的下载接口取回再转 data: URL（CSP 只放 img-src 'self' data:）

export function AttachmentView({ ticketId, attachments }: { ticketId: string; attachments: readonly Attachment[] }) {
  const [open, setOpen] = useState<Attachment | null>(null)
  if (!attachments.length) return null
  return (
    <>
      <ul className={css.grid} aria-label={`${attachments.length} 张图片`}>
        {attachments.map((a, i) => (
          <li key={a.id}>
            <button type="button" className={css.thumbBtn} aria-label={`查看第 ${i + 1} 张图片`} onClick={() => setOpen(a)}>
              <Picture ticketId={ticketId} a={a} thumb />
            </button>
          </li>
        ))}
      </ul>
      <Lightbox open={open !== null} onClose={() => setOpen(null)} label="工单图片">
        {open && <Picture ticketId={ticketId} a={open} thumb={false} />}
      </Lightbox>
    </>
  )
}

function Picture({ ticketId, a, thumb }: { ticketId: string; a: Attachment; thumb: boolean }) {
  const img = useTicketImage(ticketId, a.id, thumb)
  const [w, h] = thumb ? [a.thumb_width, a.thumb_height] : [a.width, a.height]
  const cls = thumb ? css.thumb : css.full
  if (img.data) return <img className={cls} src={img.data} width={w} height={h} alt={thumb ? '' : '工单图片'} />
  return (
    // 原图的占位按原图的宽度摆（看图层里没有别的东西撑宽它），放不下由样式的上限收住
    <span className={cls} data-state={img.isError ? 'error' : 'loading'} style={{ aspectRatio: `${w} / ${h}`, width: thumb ? undefined : w }}>
      {img.isError ? (isApiError(img.error, 'not_found') ? '图片已删除' : '图片读取失败') : null}
    </span>
  )
}
