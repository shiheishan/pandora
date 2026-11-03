import { createHash, randomUUID } from 'node:crypto'
import type { MockContext, MockModule } from '../types.ts'
import { recordAdminAudit } from './security.ts'

// ---------------------------------------------------------------------------
// 防御中心（镜像 guard/handler/handler.go + service/service.go）
// GET overview / settings / rules / events；PUT settings、POST rules、DELETE rules/:id 要近期重认证
// ---------------------------------------------------------------------------

const HOUR = 3_600_000
const sha = (s: string) => createHash('sha256').update(s).digest('hex')

interface Rule {
  id: string
  kind: 'ip' | 'ua' | 'token'
  action: 'deny' | 'allow'
  scope: 'subscription' | 'site' | 'all'
  value: string
  note: string
  created_at: string
}

const settings = { mode: 'monitor' as 'monitor' | 'enforce', sub_ip_per_minute: 0, block_datacenter: true, block_scanner: false, updated_at: new Date(Date.now() - 2 * 86_400_000).toISOString() }

const rules: Rule[] = [
  { id: randomUUID(), kind: 'ip', action: 'deny', scope: 'all', value: '203.0.113.0/24', note: '机房段，反复扫订阅', created_at: new Date(Date.now() - 5 * 86_400_000).toISOString() },
  { id: randomUUID(), kind: 'ua', action: 'deny', scope: 'subscription', value: 'python-requests', note: '脚本拉取', created_at: new Date(Date.now() - 4 * 86_400_000).toISOString() },
  { id: randomUUID(), kind: 'ua', action: 'deny', scope: 'subscription', value: 'go-http-client', note: '', created_at: new Date(Date.now() - 4 * 86_400_000).toISOString() },
  { id: randomUUID(), kind: 'ip', action: 'allow', scope: 'all', value: '198.51.100.20', note: '公司出口', created_at: new Date(Date.now() - 3 * 86_400_000).toISOString() },
  { id: randomUUID(), kind: 'token', action: 'deny', scope: 'subscription', value: sha('leaked-token-example'), note: '已泄露的链接', created_at: new Date(Date.now() - 86_400_000).toISOString() },
]

const REASONS = ['ip_deny', 'ua_deny', 'token_deny', 'rate_ip', 'datacenter_ip'] as const
const AS_NAMES = ['EXAMPLE-CLOUD-1', 'EXAMPLE-HOSTING-AS', 'DEMO-IDC-NET']
const UAS = ['python-requests/2.31.0', 'Go-http-client/1.1', 'curl/8.4.0', 'okhttp/4.12.0']
const IPS = ['203.0.113.45', '203.0.113.77', '192.0.2.88', '198.51.100.141']

interface Event {
  id: string
  at: string
  scope: 'subscription' | 'site'
  verdict: 'would_block' | 'blocked'
  reason: string
  ip: string
  user_agent: string
  token_hash: string
  detail: string
}

const events: Event[] = Array.from({ length: 36 }, (_, i) => ({
  id: randomUUID(),
  at: new Date(Date.now() - (i * 37 + 3) * 60_000).toISOString(),
  scope: 'subscription' as const,
  verdict: 'would_block' as const,
  reason: REASONS[i % REASONS.length]!,
  ip: IPS[i % IPS.length]!,
  user_agent: UAS[i % UAS.length]!,
  token_hash: sha(`tok-${i % 7}`).slice(0, 12),
  detail: REASONS[i % REASONS.length] === 'datacenter_ip' ? AS_NAMES[i % AS_NAMES.length]! : '',
}))

function overview(hours: number) {
  const now = Date.now()
  const start = Math.floor(now / HOUR) * HOUR - (hours - 1) * HOUR
  const sub = { totals: { pass: 0, would_block: 0, blocked: 0 }, trend: [] as unknown[], reasons: {} as Record<string, number> }
  for (let i = 0; i < hours; i++) {
    const h = start + i * HOUR
    const day = new Date(h).getUTCHours()
    const pass = 40 + ((i * 17) % 55) + (day >= 12 && day <= 22 ? 60 : 0)
    const would = i % 5 === 0 ? 0 : 1 + (i % 4)
    sub.totals.pass += pass
    sub.totals.would_block += would
    if (would > 0) {
      const r = REASONS[i % REASONS.length]!
      sub.reasons[r] = (sub.reasons[r] ?? 0) + would
    }
    sub.trend.push({ hour: new Date(h).toISOString(), pass, would_block: would, blocked: 0 })
  }
  const site = { totals: { pass: 0, would_block: 0, blocked: 0 }, trend: [] as unknown[], reasons: {} as Record<string, number> }
  for (let i = 0; i < hours; i++) site.trend.push({ hour: new Date(start + i * HOUR).toISOString(), pass: 0, would_block: 0, blocked: 0 })
  return { mode: settings.mode, hours, scope: { subscription: sub, site } }
}

function normalize(kind: string, raw: string): string | null {
  const v = raw.trim()
  if (v === '') return null
  if (kind === 'ip') return /^(\d{1,3}\.){3}\d{1,3}(\/\d{1,2})?$/.test(v) || /^[0-9a-fA-F:]+(\/\d{1,3})?$/.test(v) ? v : null
  if (kind === 'ua') return [...v].length >= 2 && v.length <= 200 ? v.toLowerCase() : null
  if (kind === 'token') {
    if (/^[0-9a-fA-F]{64}$/.test(v)) return v.toLowerCase()
    return v.length >= 8 && v.length <= 200 ? sha(v) : null
  }
  return null
}

export const guard: MockModule = {
  routes: {
    'GET /v1/guard/overview': (ctx) => {
      const n = Number(ctx.query.get('hours') ?? '24')
      if (!Number.isInteger(n) || n < 1 || n > 720) return ctx.fail(422, 'validation_failed', '请求参数不合法', { hours: '填 1 到 720' })
      ctx.send(200, overview(n))
    },
    'GET /v1/guard/settings': (ctx) => ctx.send(200, { ...settings }),
    'PUT /v1/guard/settings': async (ctx: MockContext) => {
      if (!ctx.requireReauth()) return
      const body = (await ctx.body()) ?? {}
      const mode = body.mode
      const per = body.sub_ip_per_minute
      const dc = body.block_datacenter
      const scan = body.block_scanner
      const fields: Record<string, string> = {}
      if (mode !== 'monitor' && mode !== 'enforce') fields.mode = '只能是监控或拦截'
      if (typeof per !== 'number' || !Number.isInteger(per) || per < 0 || per > 100000) fields.sub_ip_per_minute = '填 0 到 100000，0 表示不额外限制'
      if (typeof dc !== 'boolean' || typeof scan !== 'boolean') fields.block_datacenter = '格式不正确'
      if (Object.keys(fields).length > 0) return ctx.fail(422, 'validation_failed', '请求参数不合法', fields)
      settings.mode = mode as 'monitor' | 'enforce'
      settings.sub_ip_per_minute = per as number
      settings.block_datacenter = dc as boolean
      settings.block_scanner = scan as boolean
      settings.updated_at = new Date().toISOString()
      recordAdminAudit(ctx, { action: 'guard.settings.save', resource_type: 'guard_settings', resource_id: null })
      ctx.send(200, { ...settings })
    },
    'GET /v1/guard/rules': (ctx) => {
      const kind = ctx.query.get('kind') ?? ''
      const action = ctx.query.get('action') ?? ''
      const scope = ctx.query.get('scope') ?? ''
      const q = (ctx.query.get('q') ?? '').trim().toLowerCase()
      const limit = Math.min(200, Math.max(1, Number(ctx.query.get('limit') ?? '50') || 50))
      const offset = Math.max(0, Number(ctx.query.get('offset') ?? '0') || 0)
      const rows = rules
        .filter((r) => (!kind || r.kind === kind) && (!action || r.action === action) && (!scope || r.scope === scope) && (!q || r.value.toLowerCase().includes(q) || r.note.toLowerCase().includes(q)))
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
      ctx.send(200, { rules: rows.slice(offset, offset + limit), total: rows.length })
    },
    'POST /v1/guard/rules': async (ctx: MockContext) => {
      if (!ctx.requireReauth()) return
      const body = (await ctx.body()) ?? {}
      const kind = String(body.kind ?? '')
      const action = String(body.action ?? '')
      const scope = String(body.scope ?? '')
      const values = Array.isArray(body.values) ? body.values.map(String) : []
      const fields: Record<string, string> = {}
      if (!['ip', 'ua', 'token'].includes(kind)) fields.kind = '类型不对'
      if (!['deny', 'allow'].includes(action)) fields.action = '动作不对'
      if (!['subscription', 'site', 'all'].includes(scope)) fields.scope = '范围不对'
      if (values.length === 0 || values.length > 1000) fields.values = '一次填 1 到 1000 条'
      if (Object.keys(fields).length > 0) return ctx.fail(422, 'validation_failed', '请求参数不合法', fields)
      const invalid: string[] = []
      let added = 0
      let existing = 0
      const seen = new Set<string>()
      let valid = 0
      for (const raw of values) {
        if (raw.trim() === '') continue
        const v = normalize(kind, raw)
        if (v === null) {
          invalid.push(raw.trim())
          continue
        }
        valid++
        if (seen.has(v)) continue
        seen.add(v)
        if (rules.some((r) => r.kind === kind && r.action === action && r.scope === scope && r.value === v)) {
          existing++
          continue
        }
        rules.push({ id: randomUUID(), kind: kind as Rule['kind'], action: action as Rule['action'], scope: scope as Rule['scope'], value: v, note: String(body.note ?? '').trim(), created_at: new Date().toISOString() })
        added++
      }
      if (valid === 0) return ctx.fail(422, 'validation_failed', '请求参数不合法', { values: '没有一条能识别：IP 写单个地址或网段，UA 至少 2 个字符，令牌写原文或 64 位哈希' })
      recordAdminAudit(ctx, { action: 'guard.rule.add', resource_type: 'guard_rule', resource_id: null })
      ctx.send(201, { added, existing, invalid })
    },
    'DELETE /v1/guard/rules/:id': (ctx: MockContext) => {
      if (!ctx.requireReauth()) return
      const i = rules.findIndex((r) => r.id === ctx.params.id)
      if (i < 0) return ctx.fail(404, 'not_found', '资源不存在或无权访问')
      const [gone] = rules.splice(i, 1)
      recordAdminAudit(ctx, { action: 'guard.rule.delete', resource_type: 'guard_rule', resource_id: gone!.id })
      ctx.send(204)
    },
    'GET /v1/guard/events': (ctx) => {
      const scope = ctx.query.get('scope') ?? ''
      const verdict = ctx.query.get('verdict') ?? ''
      const limit = Math.min(200, Math.max(1, Number(ctx.query.get('limit') ?? '50') || 50))
      const offset = Math.max(0, Number(ctx.query.get('offset') ?? '0') || 0)
      const rows = events.filter((e) => (!scope || e.scope === scope) && (!verdict || e.verdict === verdict))
      ctx.send(200, { events: rows.slice(offset, offset + limit), total: rows.length })
    },
  },
}
