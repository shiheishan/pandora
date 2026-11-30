import { randomUUID } from 'node:crypto'
import { liveShopProducts, type ShopProduct } from '../admin/node-shop.ts'
import { findPlan } from './catalog.ts'
import { isLiveSub, usedBytes, type PortalState, type SubFixture } from './fixtures.ts'

// ---------------------------------------------------------------------------
// 门户的独立节点授权（镜像 Go node/service/grant_bind.go、shop.go 的 ShopList）：
// 一条授权只放进用户的一份订阅套餐；那一份不能用了（到期、流量用完）节点暂停，等用户换一份放，不自动换。
// 授权按 PortalState 存（WeakMap），切场景跟着重建；商品取后台模块的种子（`liveShopProducts`）。
// 这里只放数据与判定，不 import billing.ts（billing 的履约要调这里，免得成环）；路由在 checkout.ts。
// ---------------------------------------------------------------------------
export interface PortalGrant {
  id: string
  node_id: string
  node_name: string
  subscription_id: string | null
  status: 'active' | 'revoked'
  source: 'admin' | 'order'
  expires_at: string | null
  created_at: string
  updated_at: string
}

const store = new WeakMap<PortalState, PortalGrant[]>()

export function grantsOf(state: PortalState): PortalGrant[] {
  let list = store.get(state)
  if (!list) {
    list = []
    store.set(state, list)
  }
  return list
}

const DAY_MS = 86400_000
const byEndDesc = (a: SubFixture, b: SubFixture) => b.current_period_end.localeCompare(a.current_period_end)

export const grantLive = (g: PortalGrant, now = Date.now()) => g.status === 'active' && (g.expires_at === null || Date.parse(g.expires_at) > now)

/** 生效中的订阅套餐（一次性套餐不算），同 Go shopLiveSubs */
const timedLive = (s: SubFixture) => isLiveSub(s) && findPlan(s.plan_id)?.kind === 'subscription'

/** 这一份此刻能不能用节点：生效中且流量没用完（同 Go serving） */
function serving(s: SubFixture | undefined): boolean {
  if (!s || !isLiveSub(s)) return false
  return s.limitBytes === null || usedBytes(s) < s.limitBytes + s.bonusBytes
}

/** 节点能放进哪些套餐的份：节点下没有商品、或有没挂套餐的旧商品时不限（同 Go bindPlans） */
function nodePlans(nodeId: string): { plans: Set<string>; open: boolean } {
  const ps = liveShopProducts().filter((p) => p.node_id === nodeId)
  return { plans: new Set(ps.flatMap((p) => (p.plan_id ? [p.plan_id] : []))), open: ps.length === 0 || ps.some((p) => p.plan_id === null) }
}

/** 用户名下能放这个节点的份（到期晚的在前） */
function bindTargets(state: PortalState, nodeId: string): SubFixture[] {
  const { plans, open } = nodePlans(nodeId)
  return state.subs.filter((s) => timedLive(s) && (open || plans.has(s.plan_id))).sort(byEndDesc)
}

/** GET v1/me/node-shop 的一项（Go shopItemResponse） */
export function portalShop(state: PortalState) {
  const live = state.subs.filter(timedLive).sort(byEndDesc)
  const allowed = new Set(live.map((s) => s.plan_id))
  const held = new Map(grantsOf(state).filter((g) => grantLive(g)).map((g) => [g.node_id, g]))
  return liveShopProducts()
    .filter((p) => (p.plan_id === null ? allowed.size > 0 : allowed.has(p.plan_id)))
    .map((p) => {
      const g = held.get(p.node_id)
      return {
        id: p.id,
        name: p.name,
        description: p.description,
        prices: p.prices,
        held: g !== undefined,
        held_until: g?.expires_at ?? null,
        can_buy: g === undefined && p.allow_new_purchase,
        can_renew: g !== undefined && g.expires_at !== null && p.allow_renewal,
        bound_subscription_id: g?.subscription_id ?? null,
        bind_targets: live.filter((s) => p.plan_id === null || s.plan_id === p.plan_id).map((s) => s.id),
      }
    })
}

export function shopProductOfPrice(priceId: unknown): ShopProduct | undefined {
  return liveShopProducts().find((p) => p.prices.some((x) => x.id === priceId))
}

/** 新买落到哪一份（同 Go PurchaseBindTarget）：给了就校验，没给取到期最晚的合格那份；不合格回原话 */
export function purchaseTarget(state: PortalState, product: ShopProduct, requested: string | undefined): { ok: true; id: string } | { ok: false; status: number; code: string; message: string; fields?: Record<string, string> } {
  const targets = bindTargets(state, product.node_id).filter((s) => product.plan_id === null || s.plan_id === product.plan_id)
  if (requested) {
    if (targets.some((s) => s.id === requested)) return { ok: true, id: requested }
    const msg = '这一份不能放这个节点：要选正在用的、按时长计费的那份套餐'
    return { ok: false, status: 422, code: 'validation_failed', message: msg, fields: { subscription_id: msg } }
  }
  if (targets[0]) return { ok: true, id: targets[0].id }
  return { ok: false, status: 409, code: 'conflict', message: '独立节点要在按时长计费的套餐生效期间购买，一次性流量套餐不能买' }
}

/** 持有的有效授权（续费在它的到期日上顺延、沿用它放的那份） */
export function heldGrant(state: PortalState, nodeId: string): PortalGrant | undefined {
  return grantsOf(state).find((g) => g.node_id === nodeId && grantLive(g))
}

/** 履约：续费顺延（原来没放进任何一份的放进这次的那份），新买建一条放进那份 */
export function fulfillNodeGrant(state: PortalState, e: { productId: string; nodeId: string; nodeName: string; subId: string | null; interval: string; intervalCount: number }, now = Date.now()) {
  const g = heldGrant(state, e.nodeId)
  const start = g?.expires_at ? Date.parse(g.expires_at) : now
  const end = new Date(start)
  end.setMonth(end.getMonth() + (e.interval === 'year' ? 12 : 1) * e.intervalCount)
  const at = new Date(now).toISOString()
  if (g) {
    if (g.expires_at !== null) g.expires_at = end.toISOString()
    if (g.subscription_id === null) g.subscription_id = e.subId
    g.updated_at = at
    return
  }
  grantsOf(state).unshift({ id: randomUUID(), node_id: e.nodeId, node_name: e.nodeName, subscription_id: e.subId, status: 'active', source: 'order', expires_at: end.toISOString(), created_at: at, updated_at: at })
}

/** GET v1/me/node-grants 的列表（Go MyGrants）：有效的与 30 天内结束的，同节点只列最新一条，结束的排后面 */
export function myGrantsView(state: PortalState, now = Date.now()) {
  const seen = new Set<string>()
  const out = []
  for (const g of [...grantsOf(state)].sort((a, b) => b.created_at.localeCompare(a.created_at))) {
    const live = grantLive(g, now)
    if (!live) {
      const end = g.expires_at ? Date.parse(g.expires_at) : Date.parse(g.updated_at)
      if (seen.has(g.node_id) || now - end > 30 * DAY_MS) continue
    }
    seen.add(g.node_id)
    const sub = g.subscription_id ? state.subs.find((s) => s.id === g.subscription_id) : undefined
    const targets = live ? bindTargets(state, g.node_id).filter((s) => s.id !== g.subscription_id).map((s) => s.id) : []
    out.push({
      id: g.id,
      node_name: g.node_name,
      subscription_id: g.subscription_id,
      state: !live ? ('ended' as const) : serving(sub) ? ('active' as const) : ('paused' as const),
      source: g.source,
      expires_at: g.expires_at,
      can_rebind: targets.length > 0,
      bind_targets: targets,
    })
  }
  return [...out.filter((x) => x.state !== 'ended'), ...out.filter((x) => x.state === 'ended')]
}

/** POST v1/me/node-grants/:id/bind（Go BindMyGrant）：成功回 null，否则回错误 */
export function bindGrant(state: PortalState, grantId: string, subId: string): null | { status: number; code: string; message: string; fields?: Record<string, string> } {
  const g = grantsOf(state).find((x) => x.id === grantId)
  if (!g) return { status: 404, code: 'not_found', message: '资源不存在' }
  if (!grantLive(g)) return { status: 409, code: 'conflict', message: '这个节点已经到期了，续费后再换' }
  if (g.subscription_id === subId) return null
  if (!bindTargets(state, g.node_id).some((s) => s.id === subId)) {
    const msg = '这一份不能放这个节点：要选正在用的、按时长计费、同一个套餐的那份'
    return { status: 422, code: 'validation_failed', message: msg, fields: { subscription_id: msg } }
  }
  g.subscription_id = subId
  g.updated_at = new Date().toISOString()
  return null
}
