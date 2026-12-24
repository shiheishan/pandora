import { useId, useRef, useState, type KeyboardEvent } from 'react'
import { ApiError } from '../../../core/api-error'
import { href, navigate } from '../../../core/router'
import { focusFirstError, ImageDraftStrip, Select, Skeleton, TextArea, imageDropHandlers, useImageDrafts, useToast } from '../../../ui'
import { Btn, Icon } from '../../kit'
import { endsIntent, useIntentKey } from '../common/intent'
import { orderTitle, useOrder } from '../common/orders'
import { useCategories, useCreateTicket, useRecentOrders, useTicketNotice, useUploadImage } from './queries'
import { LINE } from '../../auth-ui'
import { FormNotice } from './FormNotice'
import { ImagePick } from './Images'
import { validateTicket, type TicketErrors } from './logic'
import css from './Tickets.module.css'

const CHOICE =
  'h-9 cursor-pointer rounded-xl bg-foreground/[0.06] px-4 text-label font-medium text-foreground outline-none transition-colors hover:bg-foreground/[0.1] focus-visible:ring-3 focus-visible:ring-ring/50 aria-checked:bg-brand aria-checked:text-primary-foreground'

/** 分类接口没回来时的选项，与后端 `support/service/rules.go` 的五类同序 */
const FALLBACK_CATEGORIES = [
  { code: 'connect', name: '连不上' },
  { code: 'slow', name: '速度慢' },
  { code: 'billing', name: '支付' },
  { code: 'traffic', name: '流量' },
  { code: 'other', name: '其他' },
]

/** 只选分类、写正文，没有标题框（xiaobai 12-24 定）：后端取正文首行作标题（support/service/rules.go 的 subjectFromBody） */
export function NewTicket({ orderId, immersive }: { orderId: string | null; immersive: boolean }) {
  const toast = useToast()
  const categories = useCategories()
  const notice = useTicketNotice()
  const create = useCreateTicket()
  const upload = useUploadImage(null)
  const images = useImageDrafts(upload.mutateAsync, '提交工单最多带 10 张图片')
  const intentKey = useIntentKey()
  const catId = useId()
  const formRef = useRef<HTMLDivElement>(null)
  // 分类必选：后端不补默认分类，起始不选，提交前提示
  const [category, setCategory] = useState('')
  const [order, setOrder] = useState(orderId ?? '')
  const [body, setBody] = useState('')
  const [errors, setErrors] = useState<TicketErrors & { order?: string; form?: string }>({})

  function submit() {
    const found = validateTicket({ category, body })
    setErrors(found)
    if (found.category || found.body) return focusFirstError(formRef.current ?? undefined)
    if (images.busy) return setErrors({ form: '图片还在上传，传完再提交' })
    const request = { category, body: body.trim(), attachment_ids: images.ids, ...(order ? { order_id: order } : {}) }
    create.mutate(
      { body: request, key: intentKey.keyFor(request) },
      {
        onSuccess: (t) => {
          intentKey.reset()
          toast('工单已提交')
          navigate(`/tickets/${t.id}`, { replace: true })
        },
        onError: (e) => {
          if (endsIntent(e)) intentKey.reset()
          const f = e instanceof ApiError ? e.fields : {}
          if (f.body || f.order_id || f.category || f.attachment_ids) {
            setErrors({ body: f.body, order: f.order_id, category: f.category, form: f.attachment_ids })
            focusFirstError(formRef.current ?? undefined)
          } else setErrors({ form: e.message || '提交失败，请稍后重试' })
        },
      },
    )
  }

  const cats = categories.data ?? FALLBACK_CATEGORIES
  const pick = (code: string) => {
    setCategory(code)
    setErrors((x) => ({ ...x, category: undefined, form: undefined }))
  }

  // 方向键在分类之间移动并聚焦（radiogroup 约定）
  const onCatsKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const delta = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
    if (!delta) return
    e.preventDefault()
    const codes = cats.map((c) => c.code)
    const at = codes.indexOf(category)
    const next = at < 0 ? (delta > 0 ? 0 : codes.length - 1) : (at + delta + codes.length) % codes.length
    pick(codes[next]!)
    e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next]?.focus()
  }

  return (
    // 打开了新建页（不是宽屏空列表顺带显示的表单）：与会话一样带 data-immersive，手机上外壳藏起底部导航
    <article className={css.th} data-immersive={immersive || undefined}>
      <a href={href('/tickets')} className={css.back}>
        <Icon name="chev" size={24} className={css.backIcon} />
        <span className={css.backText}>全部工单</span>
      </a>
      <h2 data-slot="ticket-form-title" className="flex min-h-15 shrink-0 items-center pr-4 pl-12 text-body font-semibold min-[960px]:px-6 min-[960px]:pt-2">
        提交新工单
      </h2>
      {/* 中间滚动，提交固定在底部：提示再长、键盘弹起时都看得见（参考 X 客服页固定在底部的主按钮） */}
      <div ref={formRef} data-slot="ticket-form" className="min-h-0 flex-1 overflow-y-auto px-4 pb-6 min-[960px]:px-6" {...imageDropHandlers(images)}>
        {/* 自查提示与分类同一个接口回来：等它到了再画表单，不先画再被提示往下推 */}
        {categories.isPending ? (
          <div role="status" aria-busy="true" aria-label="加载中" className="flex flex-col gap-5">
            <Skeleton height={36} />
            <Skeleton height={190} />
          </div>
        ) : (
          <div className="flex animate-enter flex-col gap-5">
            {notice.data ? <FormNotice text={notice.data} /> : null}
            <div>
              {/* 没选的提醒写在标题右边：胶囊和下面的输入框都不挪 */}
              <div className="mb-2 flex items-baseline gap-3 text-label">
                <span className="text-muted-foreground" id={catId}>
                  问题分类
                </span>
                {errors.category && (
                  <span id={`${catId}-error`} className="animate-enter text-destructive" role="alert">
                    {errors.category}
                  </span>
                )}
              </div>
              <div
                className="flex flex-wrap gap-2 outline-none"
                role="radiogroup"
                aria-labelledby={catId}
                aria-invalid={errors.category ? true : undefined}
                aria-describedby={errors.category ? `${catId}-error` : undefined}
                tabIndex={-1}
                onKeyDown={onCatsKeyDown}
              >
                {cats.map((c) => (
                  <button key={c.code} type="button" role="radio" aria-checked={category === c.code} className={CHOICE} onClick={() => pick(c.code)}>
                    {c.name}
                  </button>
                ))}
              </div>
            </div>
            <TextArea
              label="问题描述"
              rows={6}
              placeholder="哪个 App、哪个节点、什么时候出现的…"
              maxLength={5000}
              value={body}
              error={errors.body}
              hint={LINE}
              onChange={(e) => {
                setBody(e.target.value)
                setErrors((x) => ({ ...x, body: undefined }))
              }}
            />
            <div className="-mt-2 flex flex-col gap-2">
              <ImageDraftStrip drafts={images} />
              <ImagePick drafts={images} />
            </div>
            <OrderPicker value={order} onChange={setOrder} error={errors.order} />
          </div>
        )}
      </div>
      <div
        data-slot="ticket-form-foot"
        className="flex shrink-0 flex-col gap-3 border-t border-border px-4 pt-3 pb-[calc(12px+env(safe-area-inset-bottom,0px))] min-[960px]:flex-row min-[960px]:items-center min-[960px]:justify-end min-[960px]:px-6 min-[960px]:py-4"
      >
        {errors.form && (
          <p className="text-label text-destructive min-[960px]:mr-auto" role="alert">
            {errors.form}
          </p>
        )}
        <Btn tone="hot" busy={create.isPending} onClick={submit}>
          提交
        </Btn>
      </div>
    </article>
  )
}

/** 关联订单（可选）：最近 20 张；从订单页带进来的订单不在其中时单独取一次拿订单号 */
function OrderPicker({ value, onChange, error }: { value: string; onChange: (id: string) => void; error?: string }) {
  const recent = useRecentOrders()
  const list = recent.data ?? []
  const missing = value && recent.isSuccess && !list.some((o) => o.id === value) ? value : undefined
  const extra = useOrder(missing)
  // 「不关联」是一个可选回的选项，不用 Select 的占位（占位项不可再选）
  const options = [
    { value: '', label: recent.isPending ? '不关联订单（订单读取中…）' : '不关联订单' },
    ...(missing ? [{ value: missing, label: extra.data ? `${extra.data.order_no} · ${orderTitle(extra.data)}` : '订单读取中…' }] : []),
    ...list.map((o) => ({ value: o.id, label: `${o.order_no} · ${orderTitle(o)}` })),
  ]
  return <Select label="关联订单（可选）" options={options} value={value} error={error} onChange={(e) => onChange(e.target.value)} />
}
