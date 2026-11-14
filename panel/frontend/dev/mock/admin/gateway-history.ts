import type { MockModule } from '../types.ts'
import { userStore } from './users.ts'

const batch = '10000000-0000-4000-8000-000000000081'
const rows = ['request', 'alert', 'case', 'snapshot', 'case_event', 'verdict', 'rule_hit', 'token_history', 'daily'].map((kind, i) => ({
  source_id: `qiqiyun:${kind}:${i + 1}`, batch_id: batch, kind,
  at: new Date(Date.UTC(2026, 10, 8, 8, i)).toISOString(),
  user_id: userStore[0]!.id, email: userStore[0]!.email,
  ip: i === 0 ? '127.0.0.1' : '198.51.100.23', source_quality: i === 0 ? 'loopback' : 'recorded',
  summary: `${kind} · 网关原始记录`, evidence: { action: 'observe', note: '历史线索，不作为实时判定', source_digest: 'a3d7'.repeat(128) }, sha256: '0'.repeat(64),
}))

export const gatewayHistoryModule: MockModule = {
  routes: {
    'GET /v1/guard/gateway-history': (ctx) => {
      const kind = ctx.query.get('kind') ?? ''
      const ip = ctx.query.get('ip') ?? ''
      const user = ctx.query.get('user_id') ?? ''
      const rawLimit = ctx.query.get('limit') ?? '50'
      const rawOffset = ctx.query.get('offset') ?? '0'
      if (!/^\d+$/.test(rawLimit) || Number(rawLimit) < 1 || !/^\d+$/.test(rawOffset)) return ctx.fail(422, 'validation_failed', '请求参数不合法')
      if (kind && !rows.some((r) => r.kind === kind)) return ctx.fail(422, 'validation_failed', '请求参数不合法')
      if (user && !/^[a-f0-9-]{36}$/i.test(user)) return ctx.fail(422, 'validation_failed', '请求参数不合法', { user_id: '账号编号格式不正确' })
      const limit = Math.min(200, Number(rawLimit)), offset = Number(rawOffset)
      const filtered = rows.filter((r) => (!kind || r.kind === kind) && (!ip || r.ip === ip) && (!user || r.user_id === user))
      ctx.send(200, { rows: filtered.slice(offset, offset + limit), total: filtered.length })
    },
  },
}
