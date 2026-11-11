import { useRef, useState, type ClipboardEvent, type DragEvent } from 'react'
import { isApiError } from '../../../core/api'
import { blobToDataUrl } from '../../../core/authImage'
import { Icon, Sheet } from '../../kit'
import { useTicketImage, useUploadImage, type Attachment } from './api'
import { IMAGE_ACCEPT_ATTR, imageFileProblem, imageSlots } from './model'
import css from './Attachments.module.css'

// 工单图片：回复框与新建工单里选图 / 粘贴 / 拖入，选中即上传（回包给 id，发送时随 attachment_ids 带上）；
// 会话里的图经带令牌的下载接口取回，转成 data: URL 显示（CSP 只放 img-src 'self' data:）

interface Draft {
  key: number
  /** 本地预览（data: URL），读出来之前为 null */
  preview: string | null
  status: 'uploading' | 'done' | 'failed'
  id?: string
  error?: string
}

/** 一个输入框里待发的图。ticketId 为空是建单前暂存 */
export function useImageDrafts(ticketId: string | undefined) {
  const upload = useUploadImage(ticketId)
  const [drafts, setDrafts] = useState<Draft[]>([])
  const [remaining, setRemaining] = useState<number | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const seq = useRef(0)
  // 一张一张传：面板同时只解码两张，并发多了只会排队超时
  const queue = useRef<Promise<void>>(Promise.resolve())

  const patch = (key: number, p: Partial<Draft>) => setDrafts((ds) => ds.map((d) => (d.key === key ? { ...d, ...p } : d)))

  function add(files: readonly File[]) {
    if (!files.length) return
    const uploading = drafts.filter((d) => d.status === 'uploading').length
    const inBox = drafts.filter((d) => d.status !== 'failed').length
    const allowed = imageSlots(inBox, remaining, uploading)
    let slots = allowed
    let skipped = 0
    const fresh: Draft[] = []
    for (const file of files) {
      const problem = imageFileProblem(file)
      if (problem) {
        fresh.push({ key: ++seq.current, preview: null, status: 'failed', error: problem })
        continue
      }
      if (slots <= 0) {
        skipped++
        continue
      }
      slots--
      const key = ++seq.current
      fresh.push({ key, preview: null, status: 'uploading' })
      blobToDataUrl(file).then(
        (preview) => patch(key, { preview }),
        () => undefined,
      )
      queue.current = queue.current.then(() =>
        upload.mutateAsync(file).then(
          (u) => {
            setRemaining(u.remaining)
            patch(key, { status: 'done', id: u.id })
          },
          (e: unknown) => {
            if (isApiError(e, 'conflict')) setRemaining(0)
            patch(key, { status: 'failed', error: (e instanceof Error && e.message) || '上传失败，请重试' })
          },
        ),
      )
    }
    setNotice(skipped ? (allowed ? `这次最多还能加 ${allowed} 张，多出的 ${skipped} 张没有加上` : '图片张数已到上限，请等客服回复后再发') : null)
    setDrafts((ds) => [...ds, ...fresh])
  }

  return {
    drafts,
    notice,
    add,
    remove: (key: number) => {
      setDrafts((ds) => ds.filter((d) => d.key !== key))
      setNotice(null)
    },
    /** 发送成功后清空（已发出的图仍算在服务端这一轮的张数里，remaining 不重置） */
    clear: () => {
      setDrafts([])
      setNotice(null)
    },
    ids: drafts.flatMap((d) => (d.status === 'done' && d.id ? [d.id] : [])),
    busy: drafts.some((d) => d.status === 'uploading'),
  }
}

export type ImageDrafts = ReturnType<typeof useImageDrafts>

const imageFiles = (list: FileList | null | undefined) => [...(list ?? [])].filter((f) => f.type.startsWith('image/'))

/** 剪贴板里的图：先看 files；有的浏览器（Safari、部分截图工具）只在 items 里给，再从 items 取 */
export function clipboardImages(data: Pick<DataTransfer, 'files' | 'items'> | null | undefined): File[] {
  const files = imageFiles(data?.files)
  if (files.length) return files
  return [...(data?.items ?? [])].flatMap((it) => {
    if (it.kind !== 'file' || !it.type.startsWith('image/')) return []
    const f = it.getAsFile()
    return f ? [f] : []
  })
}

/** 给输入区挂上粘贴与拖入：剪贴板或拖进来的有图片时接走，纯文字照常粘贴 */
export function dropHandlers(drafts: Pick<ImageDrafts, 'add'>) {
  return {
    onPaste: (e: ClipboardEvent) => {
      const files = clipboardImages(e.clipboardData)
      if (!files.length) return
      e.preventDefault()
      drafts.add(files)
    },
    onDragOver: (e: DragEvent) => {
      if (e.dataTransfer.types.includes('Files')) e.preventDefault()
    },
    onDrop: (e: DragEvent) => {
      const files = imageFiles(e.dataTransfer.files)
      if (!files.length) return
      e.preventDefault()
      drafts.add(files)
    },
  }
}

/** 「添加图片」按钮：点开系统选图（可多选） */
export function ImagePickButton({ drafts, disabled, label = '添加图片' }: { drafts: ImageDrafts; disabled?: boolean; label?: string }) {
  const input = useRef<HTMLInputElement>(null)
  return (
    <>
      <button type="button" className={css.pick} aria-label={label} title={label} disabled={disabled} onClick={() => input.current?.click()}>
        <Icon name="image" size={20} />
      </button>
      <input
        ref={input}
        type="file"
        accept={IMAGE_ACCEPT_ATTR}
        multiple
        hidden
        tabIndex={-1}
        onChange={(e) => {
          drafts.add([...(e.target.files ?? [])])
          e.target.value = ''
        }}
      />
    </>
  )
}

/** 待发图片一排：上传中、失败（带原因）、可移除 */
export function DraftStrip({ drafts }: { drafts: ImageDrafts }) {
  if (!drafts.drafts.length && !drafts.notice) return null
  return (
    <div className={css.strip}>
      {drafts.drafts.length > 0 && (
        <ul className={css.drafts} aria-label="待发送的图片">
          {drafts.drafts.map((d, i) => (
            <li key={d.key} className={css.draft} data-status={d.status}>
              {d.preview ? <img src={d.preview} alt="" /> : <span className={css.ph} aria-hidden="true" />}
              {d.status === 'uploading' && <span className={css.badge}>上传中</span>}
              {d.status === 'failed' && <span className={css.badge}>未上传</span>}
              <button type="button" className={css.remove} aria-label={`移除第 ${i + 1} 张图片`} onClick={() => drafts.remove(d.key)}>
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      {[...new Set([drafts.notice, ...drafts.drafts.map((d) => d.error)].filter(Boolean))].map((msg) => (
        <p key={msg} className={css.err} role="alert">
          {msg}
        </p>
      ))}
    </div>
  )
}

/** 会话里一条消息的图：缩略图一排，点开看大图 */
export function MessageImages({ ticketId, attachments }: { ticketId: string; attachments: readonly Attachment[] }) {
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
      <Sheet open={open !== null} onClose={() => setOpen(null)} title="查看图片" size={760} bodyClassName={css.viewer}>
        {open && <Picture ticketId={ticketId} a={open} thumb={false} />}
      </Sheet>
    </>
  )
}

function Picture({ ticketId, a, thumb }: { ticketId: string; a: Attachment; thumb: boolean }) {
  const img = useTicketImage(ticketId, a.id, thumb)
  const [w, h] = thumb ? [a.thumb_width, a.thumb_height] : [a.width, a.height]
  const cls = thumb ? css.thumb : css.full
  if (img.data) return <img className={cls} src={img.data} width={w} height={h} alt={thumb ? '' : '工单图片'} />
  return (
    <span className={cls} data-state={img.isError ? 'error' : 'loading'} style={{ aspectRatio: `${w} / ${h}` }}>
      {img.isError ? (isApiError(img.error, 'not_found') ? '图片已删除' : '图片读取失败') : null}
    </span>
  )
}
