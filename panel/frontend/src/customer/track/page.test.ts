import { describe, expect, it } from 'vitest'
import { pageOf, sameView, type PageContext } from './page'

const SUB = '0193e1a0-0000-7000-8000-00000000000a'
const PLAN = '0193e1a0-0000-7000-8000-00000000000b'
const ORDER = '0193e1a0-0000-7000-8000-00000000000c'

const ctx = (over: Partial<PageContext> = {}): PageContext => ({ session: 'signed-in', invite: false, urlLogin: false, serverHome: true, ...over })

describe('地址与登录状态 → 看到的页面', () => {
  it('登录后按地址认页面，未知地址与空地址落到我的套餐', () => {
    expect(pageOf('#/plans', ctx())).toEqual({ code: 'plans' })
    expect(pageOf('#/wallet?tab=in', ctx())).toEqual({ code: 'wallet' })
    expect(pageOf('', ctx())).toEqual({ code: 'subs' })
    expect(pageOf('#/overview', ctx())).toEqual({ code: 'subs' })
    // 登录着打开登录页地址：外框画的是我的套餐
    expect(pageOf('#/login', ctx())).toEqual({ code: 'subs' })
  })

  it('确认页按操作分开，带上那份订阅与那个套餐', () => {
    expect(pageOf(`#/checkout?renew=${SUB}&from=plans`, ctx())).toEqual({ code: 'checkout.renew', sub: SUB })
    expect(pageOf(`#/checkout?stack=${SUB}`, ctx())).toEqual({ code: 'checkout.stack', sub: SUB })
    expect(pageOf(`#/checkout?reset=${SUB}`, ctx())).toEqual({ code: 'checkout.reset', sub: SUB })
    expect(pageOf(`#/checkout?boost=${SUB}&tier=1073741824`, ctx())).toEqual({ code: 'checkout.boost', sub: SUB })
    expect(pageOf(`#/checkout?change=${SUB}&plan=${PLAN}`, ctx())).toEqual({ code: 'checkout.change', sub: SUB, plan: PLAN })
    expect(pageOf(`#/checkout?new=${PLAN}&price=abc`, ctx())).toEqual({ code: 'checkout.new', plan: PLAN })
    expect(pageOf(`#/checkout?plan=${PLAN}`, ctx())).toEqual({ code: 'checkout.plan', plan: PLAN })
    expect(pageOf(`#/checkout?change-plan=${PLAN}`, ctx())).toEqual({ code: 'checkout.plan', plan: PLAN })
    expect(pageOf('#/checkout?node=n1&price=p1', ctx())).toEqual({ code: 'checkout.node' })
    expect(pageOf('#/checkout', ctx())).toEqual({ code: 'checkout.none' })
  })

  it('几个参数同时在时先后同确认页自己的认法：重置、加油包、续费、叠加、换套餐', () => {
    expect(pageOf(`#/checkout?renew=${SUB}&reset=${SUB}`, ctx())?.code).toBe('checkout.reset')
    expect(pageOf(`#/checkout?plan=${PLAN}&renew=${SUB}`, ctx())).toEqual({ code: 'checkout.renew', sub: SUB })
  })

  it('付款页、完成页、订单详情带上订单', () => {
    expect(pageOf(`#/checkout/pay/${ORDER}`, ctx())).toEqual({ code: 'checkout.pay', order: ORDER })
    expect(pageOf(`#/checkout/done/${ORDER}`, ctx())).toEqual({ code: 'checkout.done', order: ORDER })
    expect(pageOf(`#/orders/${ORDER}`, ctx())).toEqual({ code: 'orders', order: ORDER })
    expect(pageOf('#/orders?status=paid', ctx())).toEqual({ code: 'orders' })
    // 没带订单的 pay 画的是确认页
    expect(pageOf('#/checkout/pay', ctx())).toEqual({ code: 'checkout.none' })
  })

  it('编号只收 uuid：别的样子不带出去，大写转小写', () => {
    expect(pageOf('#/checkout?renew=sub_1', ctx())).toEqual({ code: 'checkout.renew' })
    expect(pageOf('#/orders/<script>', ctx())).toEqual({ code: 'orders' })
    expect(pageOf(`#/checkout?renew=${SUB.toUpperCase()}`, ctx())).toEqual({ code: 'checkout.renew', sub: SUB })
  })

  it('没登录：空地址且有首页片段是首页，其余是登录页或注册页', () => {
    const out = ctx({ session: 'signed-out' })
    expect(pageOf('', out)).toEqual({ code: 'home' })
    expect(pageOf('#/', out)).toEqual({ code: 'home' })
    expect(pageOf('#/login', out)).toEqual({ code: 'login' })
    expect(pageOf('#/register', out)).toEqual({ code: 'register' })
    // 没登录打开深链（邮件里的续费链接）：看到的是登录页
    expect(pageOf(`#/checkout?renew=${SUB}`, out)).toEqual({ code: 'login' })
    // 没有首页片段（首页开关关着）时空地址就是登录页
    expect(pageOf('', ctx({ session: 'signed-out', serverHome: false }))).toEqual({ code: 'login' })
    // 带着邀请码落地：直接是注册页签，不露首页
    expect(pageOf('', ctx({ session: 'signed-out', invite: true }))).toEqual({ code: 'register' })
  })

  it('说不准的时候不记：登录状态还在恢复、暂时连不上、正在用链接登录', () => {
    expect(pageOf('#/subs', ctx({ session: 'unknown' }))).toBeNull()
    expect(pageOf('#/subs', ctx({ session: 'unavailable' }))).toBeNull()
    expect(pageOf('#/quick-login/aB3dE5fG7hI9jK1lM3nO5pQ', ctx({ session: 'signed-out', urlLogin: true }))).toBeNull()
    expect(pageOf('#/subs', ctx({ session: 'signed-out', urlLogin: true }))).toBeNull()
    // 链接登上以后照常记
    expect(pageOf('#/subs', ctx({ urlLogin: true }))).toEqual({ code: 'subs' })
  })

  it('没续原因页不看登录状态；令牌不带出去', () => {
    for (const session of ['signed-in', 'signed-out', 'unknown'] as const) {
      const got = pageOf('#/reason?t=secret-token&r=price', ctx({ session }))
      expect(got).toEqual({ code: 'reason' })
      expect(JSON.stringify(got)).not.toContain('secret')
    }
  })

  it('同一个页面、同一个对象不算换页', () => {
    const a = pageOf(`#/checkout?renew=${SUB}`, ctx())!
    expect(sameView(null, a)).toBe(false)
    expect(sameView(a, pageOf(`#/checkout?renew=${SUB}&price=x`, ctx())!)).toBe(true)
    expect(sameView(a, pageOf(`#/checkout?renew=${ORDER}`, ctx())!)).toBe(false)
    expect(sameView(a, pageOf('#/subs', ctx())!)).toBe(false)
  })
})
