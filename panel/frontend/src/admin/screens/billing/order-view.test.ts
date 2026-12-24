import { describe, expect, it } from 'vitest'
import { ORDER_STATUS_VIEW, STALE_ORDER_SECONDS, orderStatusView, orderWhat } from './order-view'

describe('订单内容', () => {
  it('订单「买了什么」', () => {
    expect(orderWhat({ kind: 'new', plan_name: '标准版', interval: 'month', interval_count: 1, item_count: 1 })).toBe('标准版 · 月付')
    expect(orderWhat({ kind: 'stack', plan_name: '流量卡', interval: 'one_time', interval_count: 1, item_count: 1 })).toMatch(/^叠加 · 流量卡/)
    expect(orderWhat({ kind: 'renewal', plan_name: '专业版', interval: 'month', interval_count: 3, item_count: 2 })).toBe('续费 · 专业版 · 季付 等 2 项')
    expect(orderWhat({ kind: 'topup', plan_name: '', interval: '', interval_count: 0, item_count: 1 })).toBe('余额充值')
    expect(orderWhat({ kind: 'stack', plan_name: '', interval: '', interval_count: 0, item_count: 1 })).toBe('叠加')
    expect(orderWhat({ kind: 'unknown_kind', plan_name: '', interval: '', interval_count: 0, item_count: 1 })).toBe('')
  })
})

describe('订单状态叫法（报告 2.3-13）', () => {
  it('与用户端一致：超时未付归「已取消」一类，后台写「超时取消」区分', () => {
    expect(ORDER_STATUS_VIEW.cancelled.label).toBe('已取消')
    expect(ORDER_STATUS_VIEW.expired.label).toBe('超时取消')
    expect(Object.values(ORDER_STATUS_VIEW).map((v) => v.label)).not.toContain('已过期')
  })
})

describe('待支付分两种颜色', () => {
  it('过了阈值才标成要人处理，已了结的单不看时间', () => {
    const at = '2026-12-24T10:00:00Z'
    const after = (s: number) => new Date(Date.parse(at) + s * 1000)
    expect(orderStatusView({ status: 'pending_payment', created_at: at }, after(STALE_ORDER_SECONDS))).toEqual({ label: '待支付', tone: 'info' })
    expect(orderStatusView({ status: 'pending_payment', created_at: at }, after(STALE_ORDER_SECONDS + 1))).toEqual({ label: '超时未支付', tone: 'warn' })
    expect(orderStatusView({ status: 'fulfilled', created_at: at }, after(864_000)).tone).toBe('ok')
  })
})
