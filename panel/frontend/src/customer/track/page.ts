import { parseHash } from '../../core/router'
import type { SessionState } from '../../shell/session'
import { authTabFromPath, isHomePath } from '../entry-links'
import { resolvePage } from '../pages'
import { REASON_PATH } from '../reason/path'
import type { PageCode } from './events'

// 地址加登录状态 → 用户此刻看到的是哪个页面。判断与 App.tsx 的 Root、Shell 的 resolvePage 同口径；
// 只出页面代号与三种编号，不出地址原文（地址里可能有登录令牌、搜索词）。

/** 一次页面访问：页面代号，加上确认页说的那份订阅、那个套餐，付款页、完成页、订单详情说的那张订单 */
export interface PageView {
  code: PageCode
  plan?: string
  sub?: string
  order?: string
}

export interface PageContext {
  session: SessionState
  /** 这次访问是带着邀请码落地的：登录前直接是注册页签，不露首页 */
  invite: boolean
  /** 这次访问是带着快捷 / 邮件登录令牌打开的：登上之前画的是「正在登录」，不算看了登录页 */
  urlLogin: boolean
  /** 入口页里有服务端输出的首页片段 */
  serverHome: boolean
}

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** 编号只收 uuid 的样子，别的（空、假后端的短编号、被改过的地址）当没有 */
const idOf = (value: string | null | undefined): string | undefined => (value && UUID_RE.test(value) ? value.toLowerCase() : undefined)

/** 去掉没有值的项：上报体里不带 undefined，两次访问是否相同也只比有值的项 */
function view(code: PageCode, ids: { plan?: string | undefined; sub?: string | undefined; order?: string | undefined } = {}): PageView {
  const out: PageView = { code }
  if (ids.plan) out.plan = ids.plan
  if (ids.sub) out.sub = ids.sub
  if (ids.order) out.order = ids.order
  return out
}

/** 确认页带着一份订阅的四种操作；先后同 screens/checkout/logic.ts 的 parseTarget */
const SUB_ACTIONS = ['reset', 'boost', 'renew', 'stack'] as const

/** 确认页地址（约定见 screens/checkout/logic.ts）→ 哪一种操作。只看地址，不核那一份、那个套餐还在不在 */
function checkoutView(rest: readonly string[], query: URLSearchParams): PageView {
  const [step, order] = rest
  if (step === 'done' && order) return view('checkout.done', { order: idOf(order) })
  if (step === 'pay' && order) return view('checkout.pay', { order: idOf(order) })
  if (query.get('node')) return view('checkout.node')
  for (const action of SUB_ACTIONS) {
    const sub = query.get(action)
    if (sub) return view(`checkout.${action}`, { sub: idOf(sub) })
  }
  const change = query.get('change')
  if (change) return view('checkout.change', { sub: idOf(change), plan: idOf(query.get('plan')) })
  const fresh = query.get('new')
  if (fresh) return view('checkout.new', { plan: idOf(fresh) })
  const legacy = query.get('plan') ?? query.get('change-plan')
  if (legacy) return view('checkout.plan', { plan: idOf(legacy) })
  return view('checkout.none')
}

/**
 * 此刻看到的页面；说不准（登录状态还在恢复、暂时连不上、正在用链接登录）时回 null，等状态定了再算。
 * 桌面打开 #/me 时外框会把地址换成 #/subs，这里照地址记一次 me，随后的 subs 另记，不为它去读屏幕宽度。
 */
export function pageOf(hash: string, ctx: PageContext): PageView | null {
  const { path, query } = parseHash(hash)
  if (path === REASON_PATH) return view('reason')
  if (ctx.session === 'signed-in') {
    const { page, rest } = resolvePage(path)
    if (page === 'checkout') return checkoutView(rest, query)
    return page === 'orders' ? view('orders', { order: idOf(rest[0]) }) : view(page)
  }
  if (ctx.session !== 'signed-out' || ctx.urlLogin) return null
  if (ctx.serverHome && !ctx.invite && isHomePath(path)) return view('home')
  return view(ctx.invite || authTabFromPath(path) === 'reg' ? 'register' : 'login')
}

/** 两次访问是不是同一个页面、同一个对象（地址只换了筛选条件之类的不重复记） */
export const sameView = (a: PageView | null, b: PageView): boolean =>
  a !== null && a.code === b.code && a.plan === b.plan && a.sub === b.sub && a.order === b.order
