import { randomUUID } from 'node:crypto'
import type { Json, MockContext, MockModule } from '../types.ts'
import { recordAdminAudit } from './security.ts'
import { userStore } from './users.ts'

// ---------------------------------------------------------------------------
// 独立节点（V-84）：一期授权 + 二期商品（镜像 node/handler/grants.go、products.go 与 service/grants.go、shop.go）
//   GET/POST /v1/users/:id/node-grants · GET /v1/nodes/:id/grants · PATCH/DELETE /v1/node-grants/:id
//   GET/POST /v1/node-products · PATCH /v1/node-products/:id · POST /v1/node-products/:id/archive
// 写接口：RequireAuth + RecentReauth + Idempotency（PATCH 授权只要重新认证）。金额是分。
// ---------------------------------------------------------------------------
export interface NodeRef {
  id: string
  name: string
  display_name: string | null
  serving_status: string
  allow_standalone_sale: boolean
}

interface Grant {
  id: string
  node_id: string
  node_name: string
  user_id: string
  user_email: string
  source: 'admin' | 'order'
  status: 'active' | 'revoked' | 'expired'
  expires_at: string | null
  note: string
  created_at: string
  revoked_at: string | null
}

interface Price {
  id: string
  interval: string
  interval_count: number
  amount: number
  status: 'active' | 'archived'
}

interface Product {
  plan_id: string | null
  id: string
  node_id: string
  name: string
  description: string
  status: 'active' | 'archived'
  allow_new_purchase: boolean
  allow_renewal: boolean
  sort_order: number
  row_version: number
  created_at: string
  prices: Price[]
}

const NAME_MAX = 120
const DESC_MAX = 1000
const NOTE_MAX = 200

const grants: Grant[] = []
const products: Product[] = []
let seeded = false

const effective = (g: Grant, now = Date.now()) => g.status === 'active' && (g.expires_at === null || Date.parse(g.expires_at) > now)
const view = (g: Grant) => ({ ...g, effective: effective(g) })
const invalid = (ctx: MockContext, fields: Record<string, string>) => ctx.fail(422, 'validation_failed', '请检查填写的内容', fields)

export function nodeShopRoutes(lookup: (id: string) => NodeRef | undefined, liveIds: () => string[]): MockModule['routes'] {
  const nodeName = (id: string) => {
    const n = lookup(id)
    return n ? n.display_name || n.name : '节点'
  }
  const seed = () => {
    if (seeded) return
    seeded = true
    const first = liveIds()[0]
    if (!first) return
    products.push({
      id: randomUUID(),
      node_id: first,
      plan_id: null,
      name: '日本专线',
      description: '独享带宽，适合看视频与下载',
      status: 'active',
      allow_new_purchase: true,
      allow_renewal: true,
      sort_order: 0,
      row_version: 1,
      created_at: new Date(Date.now() - 5 * 86400_000).toISOString(),
      prices: [
        { id: randomUUID(), interval: 'month', interval_count: 1, amount: 1500, status: 'active' },
        { id: randomUUID(), interval: 'month', interval_count: 3, amount: 4000, status: 'active' },
        { id: randomUUID(), interval: 'year', interval_count: 1, amount: 14800, status: 'active' },
      ],
    })
  }
  const productView = (p: Product) => {
    const n = lookup(p.node_id)
    return { ...p, node_name: nodeName(p.node_id), node_live: n !== undefined && n.serving_status !== 'retired' && (p.plan_id === null || n.allow_standalone_sale) }
  }
  const parseExpiry = (ctx: MockContext, raw: unknown): { ok: true; at: string | null } | { ok: false } => {
    if (raw === undefined || raw === null || raw === '') return { ok: true, at: null }
    const t = typeof raw === 'string' ? Date.parse(raw) : NaN
    if (Number.isNaN(t)) {
      invalid(ctx, { expires_at: '到期时间写成 2026-12-31T23:59:59+08:00 这样的格式' })
      return { ok: false }
    }
    if (t <= Date.now()) {
      invalid(ctx, { expires_at: '到期时间要晚于现在' })
      return { ok: false }
    }
    return { ok: true, at: new Date(t).toISOString() }
  }
  seed()
  const audit = (ctx: MockContext, action: string, type: string, id: string) => recordAdminAudit(ctx, { action, resource_type: type, resource_id: id })

  return {
    'GET /v1/users/:id/node-grants': (ctx) => {
      const list = grants.filter((g) => g.user_id === ctx.params.id!).sort((a, b) => b.created_at.localeCompare(a.created_at))
      ctx.send(200, { grants: list.map(view) })
    },
    'GET /v1/nodes/:id/grants': (ctx) => {
      if (!lookup(ctx.params.id!)) return ctx.fail(404, 'not_found', '资源不存在')
      const list = grants.filter((g) => g.node_id === ctx.params.id!).sort((a, b) => b.created_at.localeCompare(a.created_at))
      ctx.send(200, { grants: list.map(view) })
    },
    'POST /v1/users/:id/node-grants': async (ctx) => {
      if (!ctx.requireReauth()) return
      await ctx.idempotent('node_grant_create', async () => {
        const body = (await ctx.body()) as Json
        const user = userStore.find((u) => u.id === ctx.params.id!)
        const nodeId = String(body.node_id ?? '')
        const node = lookup(nodeId)
        const note = String(body.note ?? '').trim()
        const errors: Record<string, string> = {}
        if (!user) errors.user_id = '用户不存在'
        if (!node) errors.node_id = '请选一个节点'
        if ([...note].length > NOTE_MAX) errors.note = `备注最多 ${NOTE_MAX} 个字`
        const exp = typeof body.expires_at === 'string' && body.expires_at ? Date.parse(body.expires_at) : null
        if (exp !== null && (Number.isNaN(exp) || exp <= Date.now())) errors.expires_at = '到期时间要晚于现在'
        if (Object.keys(errors).length || !user) return { status: 422, body: { error: { code: 'validation_failed', message: '请检查填写的内容', fields: errors } } }
        if (grants.some((g) => g.user_id === user.id && g.node_id === nodeId && effective(g))) {
          return { status: 409, body: { error: { code: 'conflict', message: '这个用户已经有这个节点的有效授权' } } }
        }
        const g: Grant = {
          id: randomUUID(),
          node_id: nodeId,
          node_name: nodeName(nodeId),
          user_id: user.id,
          user_email: user.email,
          source: 'admin',
          status: 'active',
          expires_at: exp === null ? null : new Date(exp).toISOString(),
          note,
          created_at: new Date().toISOString(),
          revoked_at: null,
        }
        grants.push(g)
        audit(ctx, 'node.grant_create', 'user', user.id)
        return { status: 201, body: view(g) }
      })
    },
    'PATCH /v1/node-grants/:id': async (ctx) => {
      if (!ctx.requireReauth()) return
      const g = grants.find((x) => x.id === ctx.params.id!)
      if (!g) return ctx.fail(404, 'not_found', '资源不存在')
      const body = (await ctx.body()) as Json
      if (!effective(g)) return ctx.fail(409, 'conflict', '这条授权已收回或已到期，要重新授权')
      if (body.clear_expiry === true) g.expires_at = null
      else if (body.expires_at !== undefined) {
        const exp = parseExpiry(ctx, body.expires_at)
        if (!exp.ok) return
        g.expires_at = exp.at
      }
      if (typeof body.note === 'string') g.note = body.note.trim()
      audit(ctx, 'node.grant_update', 'user', g.user_id)
      ctx.send(200, view(g))
    },
    'DELETE /v1/node-grants/:id': async (ctx) => {
      if (!ctx.requireReauth()) return
      await ctx.idempotent('node_grant_revoke', () => {
        const g = grants.find((x) => x.id === ctx.params.id!)
        if (!g) return { status: 404, body: { error: { code: 'not_found', message: '资源不存在' } } }
        if (g.status !== 'active') return { status: 409, body: { error: { code: 'conflict', message: '这条授权已经收回或已到期' } } }
        g.status = 'revoked'
        g.revoked_at = new Date().toISOString()
        audit(ctx, 'node.grant_revoke', 'user', g.user_id)
        return { status: 200, body: { deleted: true } }
      })
    },
    'GET /v1/node-products': (ctx) => {
      ctx.send(200, { products: products.map(productView) })
    },
    'POST /v1/node-products': async (ctx) => {
      if (!ctx.requireReauth()) return
      await ctx.idempotent('node_product_create', async () => {
        const body = (await ctx.body()) as Json
        const errors: Record<string, string> = {}
        const nodeId = String(body.node_id ?? '')
        const node = lookup(nodeId)
        const name = String(body.name ?? '').trim()
        const desc = String(body.description ?? '').trim()
        if (!node || node.serving_status === 'retired') errors.node_id = '节点不存在或已退役'
        if (!body.plan_id) errors.plan_id = '请选择所属套餐'
        if (node && !node.allow_standalone_sale) errors.node_id = '请先在节点列表打开独立售卖'
        if ([...name].length < 1 || [...name].length > NAME_MAX) errors.name = '名称是 1 到 120 个字'
        if ([...desc].length > DESC_MAX) errors.description = '说明最多 1000 个字'
        const prices = Array.isArray(body.prices) && body.prices.length > 0 ? body.prices : null
        if (!prices) errors.prices = '至少要开一档价格'
        if (Object.keys(errors).length) return { status: 422, body: { error: { code: 'validation_failed', message: '请检查填写的内容', fields: errors } } }
        if (products.some((p) => p.node_id === nodeId && p.plan_id === body.plan_id && p.status === 'active')) {
          return { status: 409, body: { error: { code: 'conflict', message: '这个节点已经有在售的商品，先下架它再新建' } } }
        }
        const p: Product = {
          id: randomUUID(),
          node_id: nodeId,
          plan_id: String(body.plan_id ?? '') || null,
          name,
          description: desc,
          status: 'active',
          allow_new_purchase: body.allow_new_purchase !== false,
          allow_renewal: body.allow_renewal !== false,
          sort_order: Number(body.sort_order ?? 0) || 0,
          row_version: 1,
          created_at: new Date().toISOString(),
          prices: (prices as Array<Record<string, unknown>>).map((x) => ({
            id: randomUUID(),
            interval: String(x.interval),
            interval_count: Number(x.interval_count),
            amount: Number(x.amount),
            status: 'active' as const,
          })),
        }
        products.push(p)
        audit(ctx, 'node.product_create', 'node_product', p.id)
        return { status: 201, body: productView(p) }
      })
    },
    'PATCH /v1/node-products/:id': async (ctx) => {
      if (!ctx.requireReauth()) return
      await ctx.idempotent('node_product_update', async () => {
        const body = (await ctx.body()) as Json
        const p = products.find((x) => x.id === ctx.params.id!)
        if (!p) return { status: 404, body: { error: { code: 'not_found', message: '资源不存在' } } }
        if (p.status !== 'active') return { status: 409, body: { error: { code: 'conflict', message: '这个商品已下架，不能再改' } } }
        if (Number(body.row_version) !== p.row_version) return { status: 409, body: { error: { code: 'conflict', message: '商品刚被别人改过，请刷新后再改' } } }
        if (typeof body.name === 'string') {
          const name = body.name.trim()
          if ([...name].length < 1 || [...name].length > NAME_MAX) return { status: 422, body: { error: { code: 'validation_failed', message: '请检查填写的内容', fields: { name: '名称是 1 到 120 个字' } } } }
          p.name = name
        }
        if (typeof body.description === 'string') p.description = body.description.trim()
        if (typeof body.allow_new_purchase === 'boolean') p.allow_new_purchase = body.allow_new_purchase
        if (typeof body.allow_renewal === 'boolean') p.allow_renewal = body.allow_renewal
        if (typeof body.sort_order === 'number') p.sort_order = body.sort_order
        if (Array.isArray(body.prices)) {
          const want = body.prices as Array<{ interval: string; interval_count: number; amount: number }>
          const key = (x: { interval: string; interval_count: number }) => `${x.interval}:${x.interval_count}`
          for (const old of p.prices.filter((x) => x.status === 'active')) {
            const w = want.find((x) => key(x) === key(old))
            if (!w || w.amount !== old.amount) old.status = 'archived'
          }
          for (const w of want) {
            if (!p.prices.some((x) => x.status === 'active' && key(x) === key(w))) p.prices.push({ id: randomUUID(), interval: w.interval, interval_count: w.interval_count, amount: w.amount, status: 'active' })
          }
        }
        p.row_version += 1
        audit(ctx, 'node.product_update', 'node_product', p.id)
        return { status: 200, body: productView(p) }
      })
    },
    'POST /v1/node-products/:id/archive': async (ctx) => {
      if (!ctx.requireReauth()) return
      await ctx.idempotent('node_product_archive', async () => {
        const body = (await ctx.body()) as Json
        const p = products.find((x) => x.id === ctx.params.id!)
        if (!p) return { status: 404, body: { error: { code: 'not_found', message: '资源不存在' } } }
        if (p.status !== 'active') return { status: 409, body: { error: { code: 'conflict', message: '这个商品已经下架' } } }
        if (Number(body.row_version) !== p.row_version) return { status: 409, body: { error: { code: 'conflict', message: '商品刚被别人改过，请刷新后再改' } } }
        p.status = 'archived'
        p.row_version += 1
        audit(ctx, 'node.product_archive', 'node_product', p.id)
        return { status: 200, body: productView(p) }
      })
    },
  }
}

/** 门户假后端读：在售商品（不回节点名）与某用户的持有 */
export function shopForUser(userId: string): Array<{ id: string; name: string; description: string; prices: Array<{ id: string; interval: string; interval_count: number; amount: number }>; held: boolean; held_until: string | null; can_buy: boolean; can_renew: boolean }> {
  return products
    .filter((p) => p.status === 'active')
    .map((p) => {
      const g = grants.find((x) => x.user_id === userId && x.node_id === p.node_id && effective(x))
      return {
        id: p.id,
        name: p.name,
        description: p.description,
        prices: p.prices.filter((x) => x.status === 'active').map(({ id, interval, interval_count, amount }) => ({ id, interval, interval_count, amount })),
        held: g !== undefined,
        held_until: g?.expires_at ?? null,
        can_buy: g === undefined && p.allow_new_purchase,
        can_renew: g !== undefined && g.expires_at !== null && p.allow_renewal,
      }
    })
}
