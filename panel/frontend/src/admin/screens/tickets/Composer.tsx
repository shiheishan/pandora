import { ArrowUp01Icon, Image01Icon } from '@hugeicons-pro/core-stroke-rounded'
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { useApi } from '../../../shell/runtime'
import { Button, Empty, IMAGE_ACCEPT_ATTR, ImageDraftStrip, imageDropHandlers, useImageDrafts, useToast, type ImageDrafts } from '../../../ui'
import { useFailure, useIntentKey } from '../../actions'
import { SUBMIT_SHORTCUT } from '../../shortcut'
import { okSchema, useInvalidateTickets, useMacros, useUploadImage, type Macro, type TicketDetail } from './queries'
import css from './Composer.module.css'
import { MacroManager } from './MacroManager'
import { insertText, MESSAGE_MAX, replyToast } from './logic'

type Mode = 'reply' | 'resolve'

/** 回复框够宽时直接露几条快捷回复，其余点「快捷回复」找 */
const MACRO_CHIPS = 4

/** nextHref：队列里的下一张，解决后提示条上给「下一张」 */
export function Composer({ ticket, nextHref }: { ticket: TicketDetail; nextHref: string | null }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateTickets()
  const macros = useMacros()
  const replyKey = useIntentKey()
  const resolveKey = useIntentKey()
  const errorId = useId()
  const [body, setBody] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<Mode | null>(null)
  // 「回复并解决」第一步已成功、第二步失败时记下来：重试只补第二步，不重复回复
  const [replied, setReplied] = useState<string | null>(null)
  const [managing, setManaging] = useState(false)
  const [picking, setPicking] = useState(false)
  const input = useRef<HTMLTextAreaElement>(null)
  const upload = useUploadImage(ticket.id)
  // 客服的图不受用户那边「每轮 10 张」的限制，只受整张工单 50 张；到顶时说清楚
  const images = useImageDrafts(upload.mutateAsync, '这张工单的图片已到上限')

  const text = body.trim()
  const length = [...text].length
  const tooLong = length > MESSAGE_MAX
  const displayError = error ?? (tooLong ? `最多 ${MESSAGE_MAX} 字（现在 ${length}）` : null)

  const submit = async (mode: Mode) => {
    if (busy) return
    if (images.busy) return setError('图片还在上传，传完再发')
    // 带图时正文可以为空（与后端同口径）
    if (length === 0 && images.ids.length === 0) return setError('回复内容不能为空')
    if (tooLong) return setError(`最多 ${MESSAGE_MAX} 字`)
    const reply = { body: text, attachment_ids: images.ids }
    const intent = [ticket.id, reply]
    const fingerprint = JSON.stringify(intent)
    // state 在这次提交里是旧值，用局部变量记「这次意图的回复是否已送达」
    let delivered = replied === fingerprint
    setBusy(mode)
    setError(null)
    try {
      if (!delivered) {
        await api.post(`v1/tickets/${encodeURIComponent(ticket.id)}/reply`, okSchema, { body: reply, idempotencyKey: replyKey.keyFor(intent) })
        delivered = true
        setReplied(fingerprint)
      }
      if (mode === 'resolve') {
        await api.post(`v1/tickets/${encodeURIComponent(ticket.id)}/status`, okSchema, {
          body: { status: 'resolved' },
          idempotencyKey: resolveKey.keyFor(intent),
        })
      }
      replyKey.reset()
      resolveKey.reset()
      setReplied(null)
      setBody('')
      images.clear()
      toast(
        replyToast(mode),
        'ok',
        mode === 'resolve' && nextHref ? { action: { label: '下一张', onClick: () => { window.location.hash = nextHref } } } : undefined,
      )
    } catch (e) {
      // 422 的 body 键标在输入框；其它错误 Toast。第一步已成功时说清楚只差解决。
      // 失败的是哪一步就交哪一把键：回复已送达时失败的只可能是标记解决
      const handled = fail(e, { fields: (f) => setError(f.body ?? Object.values(f)[0] ?? '提交失败'), intent: delivered ? resolveKey : replyKey })
      if (!handled && delivered && mode === 'resolve') setError('回复已发出，但标记解决失败，可以再点一次「回复并解决」')
    } finally {
      setBusy(null)
      void invalidate()
    }
  }

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
      e.preventDefault()
      void submit('reply')
    }
  }

  const applyMacro = (m: Macro) => {
    const el = input.current
    const next = insertText(body, m.body, el?.selectionStart ?? body.length, el?.selectionEnd ?? body.length)
    setBody(next.body)
    setError(null)
    // 等新正文渲染出来再放光标，接着就能往下写
    requestAnimationFrame(() => {
      input.current?.focus()
      input.current?.setSelectionRange(next.caret, next.caret)
    })
  }

  const all = macros.data ?? []
  const chips = all.slice(0, MACRO_CHIPS)

  return (
    <div className={css.composer} {...imageDropHandlers(images)}>
      {picking && (
        <MacroPicker
          macros={all}
          failed={macros.isError}
          onUse={applyMacro}
          onClose={() => setPicking(false)}
          onManage={() => {
            setPicking(false)
            setManaging(true)
          }}
        />
      )}
      <textarea
        ref={input}
        className={css.textarea}
        aria-label="回复内容"
        aria-invalid={displayError ? true : undefined}
        aria-describedby={displayError ? errorId : undefined}
        rows={3}
        value={body}
        onChange={(e) => {
          setBody(e.target.value)
          setError(null)
        }}
        onKeyDown={onKeyDown}
        placeholder={`回复用户，${SUBMIT_SHORTCUT} 发送；可粘贴或拖入图片`}
      />
      <div className={css.images}>
        <ImageDraftStrip drafts={images} />
      </div>
      {displayError && (
        <p id={errorId} role="alert" className={css.error}>
          {displayError}
        </p>
      )}
      <div className={css.bar}>
        <ImagePick drafts={images} disabled={busy !== null} />
        <button
          type="button"
          className={css.pick}
          aria-haspopup="dialog"
          aria-expanded={picking}
          data-macro-toggle
          onClick={() => setPicking((v) => !v)}
        >
          快捷回复
          <HugeiconsIcon icon={ArrowUp01Icon} size={14} strokeWidth={1.6} className={css.pickCaret} aria-hidden />
        </button>
        {chips.map((m) => (
          <button key={m.id} type="button" className={css.macro} title={m.body} onClick={() => applyMacro(m)}>
            {m.title}
          </button>
        ))}
        <span className={css.spacer} aria-hidden="true" />
        <Button size="sm" busy={busy === 'resolve'} disabled={busy !== null} onClick={() => void submit('resolve')}>
          回复并解决
        </Button>
        <Button size="sm" variant="primary" busy={busy === 'reply'} disabled={busy !== null} onClick={() => void submit('reply')}>
          发送回复
        </Button>
      </div>
      <MacroManager open={managing} onClose={() => setManaging(false)} macros={all} />
    </div>
  )
}

/** 「添加图片」：点开系统选图（可多选）；也可以往回复框里粘贴或拖入 */
function ImagePick({ drafts, disabled }: { drafts: ImageDrafts; disabled: boolean }) {
  const input = useRef<HTMLInputElement>(null)
  return (
    <>
      <button type="button" className={css.pick} aria-label="添加图片" title="添加图片" disabled={disabled} onClick={() => input.current?.click()}>
        <HugeiconsIcon icon={Image01Icon} size={16} strokeWidth={1.6} aria-hidden />
        <span className={css.pickText}>图片</span>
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

/**
 * 快捷回复面板：与回复框同宽、贴着它往上弹，窄栏里也不会被左边的列表切掉。
 * 打开就能打字搜；上下键选、回车插入；Esc、点外面收起（Esc 不冒泡，别把外层弹窗一起关了）。
 */
function MacroPicker({
  macros,
  failed,
  onUse,
  onClose,
  onManage,
}: {
  macros: readonly Macro[]
  failed: boolean
  onUse: (m: Macro) => void
  onClose: () => void
  onManage: () => void
}) {
  const root = useRef<HTMLDivElement>(null)
  const listId = useId()
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)

  useEffect(() => {
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Element | null
      // 触发按钮自己负责开合
      if (!root.current?.contains(target) && !target?.closest('[data-macro-toggle]')) onClose()
    }
    document.addEventListener('pointerdown', onPointer)
    return () => document.removeEventListener('pointerdown', onPointer)
  }, [onClose])

  const text = query.trim().toLowerCase()
  const matched = macros.filter((m) => !text || `${m.title}${m.body}`.toLowerCase().includes(text))
  const optionId = (i: number) => `${listId}-${i}`

  const use = (m: Macro) => {
    onUse(m)
    onClose()
  }
  const move = (to: number) => {
    if (matched.length === 0) return
    const next = (to + matched.length) % matched.length
    setActive(next)
    document.getElementById(optionId(next))?.scrollIntoView({ block: 'nearest' })
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.stopPropagation()
      onClose()
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      move(active + (e.key === 'ArrowDown' ? 1 : -1))
    }
  }

  return (
    <div ref={root} role="dialog" aria-label="快捷回复" className={css.picker} onKeyDown={onKeyDown}>
      <div className={css.pickerHead}>
        <input
          autoFocus
          role="combobox"
          aria-expanded="true"
          aria-controls={listId}
          aria-activedescendant={matched[active] ? optionId(active) : undefined}
          className={css.pickerSearch}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            setActive(0)
          }}
          onKeyDown={(e) => {
            // 输入法选词的回车不算
            const hit = matched[active]
            if (e.key === 'Enter' && !e.nativeEvent.isComposing && hit) {
              e.preventDefault()
              use(hit)
            }
          }}
          placeholder="搜索快捷回复"
          aria-label="搜索快捷回复"
        />
        <Button size="xs" variant="text" onClick={onManage}>
          管理
        </Button>
      </div>
      <div id={listId} role="listbox" aria-label="快捷回复" className={css.pickerList}>
        {matched.map((m, i) => (
          <div
            key={m.id}
            id={optionId(i)}
            role="option"
            aria-selected={i === active}
            className={css.pickerItem}
            onPointerMove={() => setActive(i)}
            onClick={() => use(m)}
          >
            <span className={css.pickerTitle}>{m.title}</span>
            <span className={css.pickerBody}>{m.body}</span>
          </div>
        ))}
      </div>
      {matched.length === 0 && (
        <Empty
          bare
          title={failed ? '快捷回复读取失败' : macros.length === 0 ? '还没有快捷回复' : '没有匹配的快捷回复'}
          description={failed ? '稍后再打开试试。' : macros.length === 0 ? '点「管理」把常用的答复存下来。' : '换个关键词。'}
        />
      )}
    </div>
  )
}
