import { describe, expect, it } from 'vitest'
import { ticketDetailSchema, ticketRowSchema, type TicketDetail } from './api'
import { clipboardImages } from './Attachments'
import {
  authorLabel,
  canClose,
  canReply,
  canWithdraw,
  IMAGE_MAX_BYTES,
  imageFileProblem,
  imageSlots,
  listTime,
  messageTime,
  ticketRoute,
  ticketStatus,
  validateTicket,
} from './model'

const ROW = {
  id: 't1',
  ticket_no: 'TK20260924-ABCD1234',
  subject: '香港节点晚高峰丢包',
  category: 'technical',
  priority: 'normal',
  status: 'open',
  created_at: '2026-09-24T01:00:00Z',
  updated_at: '2026-09-24T01:00:00Z',
  resolved_at: null,
  message_count: 1,
  last_reply_at: '2026-09-24T01:00:00Z',
  closed_reason: null,
  related_order: null,
}

function detail(over: Partial<TicketDetail> = {}): TicketDetail {
  return ticketDetailSchema.parse({
    ...ROW,
    message_count: 0,
    last_reply_at: '0001-01-01T00:00:00Z',
    reply_blocked: false,
    messages: [{ id: 'm1', author_kind: 'user', author_name: null, body: 'x', created_at: ROW.created_at, attachments: [] }],
    ...over,
  })
}

describe('工单 schema', () => {
  it('列表行：related_order 恒为 null；R60 两个字段 Go 不带 omitempty，缺席即不符约定', () => {
    expect(ticketRowSchema.parse(ROW).related_order).toBeNull()
    for (const key of ['closed_reason', 'related_order']) {
      const missing: Record<string, unknown> = { ...ROW }
      delete missing[key]
      expect(ticketRowSchema.safeParse(missing).success).toBe(false)
    }
    expect(ticketRowSchema.safeParse({ ...ROW, status: 'withdrawn' }).success).toBe(false)
  })

  it('详情：related_order 是对象或 null，messages 不收 null，reply_blocked 恒在', () => {
    expect(detail({ related_order: { id: 'o1', order_no: 'PD-1' } }).related_order?.order_no).toBe('PD-1')
    expect(ticketDetailSchema.safeParse({ ...ROW, messages: null }).success).toBe(false)
    expect(ticketDetailSchema.safeParse({ ...detail(), reply_blocked: undefined }).success).toBe(false)
  })
})

describe('子路由', () => {
  const q = (s = '') => new URLSearchParams(s)
  it('列表 / 新建（可带订单）/ 某张工单', () => {
    expect(ticketRoute([], q())).toEqual({ kind: 'list' })
    expect(ticketRoute(['new'], q('order=o1'))).toEqual({ kind: 'new', orderId: 'o1' })
    expect(ticketRoute(['new'], q())).toEqual({ kind: 'new', orderId: null })
    expect(ticketRoute(['t1'], q())).toEqual({ kind: 'ticket', id: 't1' })
  })
})

describe('状态与按钮', () => {
  it('状态文案按契约映射，closed 按 closed_reason 分', () => {
    const label = (status: string, closed_reason: 'withdrawn' | 'user_closed' | 'auto_closed' | null = null) => ticketStatus(ticketRowSchema.parse({ ...ROW, status, closed_reason })).label
    expect(['open', 'pending_agent', 'escalated'].map((s) => label(s))).toEqual(['等待回复', '等待回复', '等待回复'])
    expect(label('pending_user')).toBe('客服已回复')
    expect(label('resolved')).toBe('已解决')
    expect(label('closed', 'withdrawn')).toBe('已撤回')
    expect(label('closed', 'user_closed')).toBe('已关闭')
    expect(label('closed', 'auto_closed')).toBe('已自动关闭')
    expect(ticketStatus({ status: 'closed', closed_reason: null }).label).toBe('已关闭')
  })

  it('撤回只在未关闭且客服没回复过时出现；关闭需客服已回复；回复只看是否已关闭（resolved 仍可回复）', () => {
    const agent = { id: 'm2', author_kind: 'agent' as const, author_name: null, body: 'y', created_at: ROW.created_at, attachments: [] }
    expect(canWithdraw(detail())).toBe(true)
    expect(canWithdraw(detail({ messages: [...detail().messages, agent] }))).toBe(false)
    expect(canWithdraw(detail({ status: 'closed' }))).toBe(false)
    expect(canClose(detail())).toBe(false)
    expect(canClose(detail({ messages: [...detail().messages, agent] }))).toBe(true)
    expect(canClose(detail({ status: 'closed', messages: [...detail().messages, agent] }))).toBe(false)
    expect(canReply(detail({ status: 'resolved' }))).toBe(true)
    expect(canReply(detail({ status: 'closed' }))).toBe(false)
  })

  it('作者：客服不显示姓名（D-F-2 已决）', () => {
    expect(authorLabel({ author_kind: 'user' })).toBe('我')
    expect(authorLabel({ author_kind: 'agent' })).toBe('客服')
  })
})

describe('消息时间', () => {
  const now = new Date(2026, 8, 24, 15, 0)
  it('今天只写时分，今年写月-日，更早带年', () => {
    expect(messageTime(new Date(2026, 8, 24, 9, 5).toISOString(), now)).toBe('09:05')
    expect(messageTime(new Date(2026, 8, 12, 20, 0).toISOString(), now)).toBe('09-12 20:00')
    expect(messageTime(new Date(2025, 11, 31, 8, 0).toISOString(), now)).toBe('2025-12-31 08:00')
  })

  it('列表时间：今天时分，今年月-日，更早年-月-日', () => {
    expect(listTime(new Date(2026, 8, 24, 9, 40).toISOString(), now)).toBe('09:40')
    expect(listTime(new Date(2026, 8, 14, 18, 3).toISOString(), now)).toBe('09-14')
    expect(listTime(new Date(2025, 11, 31, 8, 0).toISOString(), now)).toBe('2025-12-31')
  })
})

describe('新建表单校验（与 support.create 同口径）', () => {
  it('标题 4–120 字、正文 10–5000 字，去首尾空白按字数计', () => {
    expect(validateTicket({ subject: '', body: '' })).toEqual({ subject: '请填写标题', body: '至少写 10 个字，客服才好判断' })
    expect(validateTicket({ subject: '丢包', body: '晚上很卡' }).subject).toBe('标题需在 4–120 字之间')
    expect(validateTicket({ subject: '节点丢包', body: '  晚上很卡  ' }).body).toBe('至少写 10 个字，客服才好判断')
    expect(validateTicket({ subject: '节点丢包严重', body: '每天晚上九点到十一点丢包' })).toEqual({})
  })
})

describe('图片（与 support 的 imagesafe 同口径）', () => {
  it('只收 JPG / PNG / WebP、10 MB 以内', () => {
    expect(imageFileProblem({ type: 'image/png', size: 1 })).toBeNull()
    expect(imageFileProblem({ type: 'image/webp', size: IMAGE_MAX_BYTES })).toBeNull()
    expect(imageFileProblem({ type: 'image/gif', size: 1 })).toBe('只支持 JPG、PNG、WebP 图片')
    expect(imageFileProblem({ type: 'image/svg+xml', size: 1 })).toBe('只支持 JPG、PNG、WebP 图片')
    expect(imageFileProblem({ type: 'image/jpeg', size: IMAGE_MAX_BYTES + 1 })).toBe('图片太大，请压缩到 10 MB 以内')
  })

  it('张数：每条消息 10 张，不超过服务端回的 remaining（还在传的再扣掉）', () => {
    expect(imageSlots(0, null, 0)).toBe(10)
    expect(imageSlots(7, null, 0)).toBe(3)
    expect(imageSlots(10, null, 0)).toBe(0)
    expect(imageSlots(2, 4, 0)).toBe(4)
    expect(imageSlots(2, 4, 3)).toBe(1)
    expect(imageSlots(2, 0, 0)).toBe(0)
    expect(imageSlots(2, 1, 5)).toBe(0)
  })
})

describe('clipboardImages', () => {
  const png = new File(['x'], 'image.png', { type: 'image/png' })
  const item = (kind: string, type: string, file: File | null) => ({ kind, type, getAsFile: () => file }) as unknown as DataTransferItem
  const data = (files: File[], items: DataTransferItem[]) =>
    ({ files: files as unknown as FileList, items: items as unknown as DataTransferItemList }) as Pick<DataTransfer, 'files' | 'items'>

  it('files 里有图就用 files', () => {
    expect(clipboardImages(data([png, new File(['t'], 'a.txt', { type: 'text/plain' })], []))).toEqual([png])
  })
  it('files 为空时从 items 取图，跳过文字与非图片', () => {
    const items = [item('string', 'text/plain', null), item('file', 'text/plain', png), item('file', 'image/png', png), item('file', 'image/jpeg', null)]
    expect(clipboardImages(data([], items))).toEqual([png])
  })
  it('纯文字或没有剪贴板时返回空', () => {
    expect(clipboardImages(data([], [item('string', 'text/plain', null)]))).toEqual([])
    expect(clipboardImages(null)).toEqual([])
  })
})
