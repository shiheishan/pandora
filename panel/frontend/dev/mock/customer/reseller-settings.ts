import type { MockModule } from '../types.ts'
import { customLinesCheck } from '../reseller-lines.ts'
import { readStrict } from './billing.ts'
import { NOT_RESELLER, rs, SUSPENDED } from './reseller.ts'

// 分销中心「设置」里的保存接口（都回 204），校验与文案照 Go reseller 模块：
//   POST /v1/me/reseller/brand          品牌名
//   POST /v1/me/reseller/telegram       TG 群链接与按钮文字（同 Go 的 tglink 校验）
//   POST /v1/me/reseller/renew-url      续费链接（同 Go 的 normalizeRenewURL）
//   POST /v1/me/reseller/custom-lines   自定义线路（同 Go 的 customLines 校验）

/** 同 Go normalizeRenewURL：只收 http(s)、有域名、不带账号的完整网址；空串 = 不显示，不合格回 null */
function normalizeRenewUrl(raw: string): string | null {
  const v = raw.trim()
  if (v === '') return ''
  if (v.length > 500 || !/^https?:\/\//i.test(v) || /[\s"'<>\\`]/.test(v)) return null
  try {
    const u = new URL(v)
    return u.username || u.password || !u.hostname.includes('.') || /^[\d.]+$/.test(u.hostname) ? null : v
  } catch {
    return null
  }
}

// normalizeTelegram 同 Go 的 tglink.Normalize：空串 = 不显示；只收 https://t.me/… 或 https://telegram.me/…，不合法回 null
function normalizeTelegram(raw: string): string | null {
  const v = raw.trim()
  if (v === '') return ''
  if (v.length > 200) return null
  const [, rawHost, path] = /^https:\/\/([^/?#@:]+)\/([A-Za-z0-9_+/-]+)$/.exec(v) ?? []
  if (rawHost === undefined || path === undefined) return null
  const host = rawHost.toLowerCase()
  if (host !== 't.me' && host !== 'telegram.me') return null
  return `https://${host}/${path}`
}

export const resellerSettings: MockModule = {
  routes: {
    'POST /v1/me/reseller/brand': async (ctx) => {
      const body = await readStrict(ctx, ['brand_name'])
      if (!body) return
      const r = rs(ctx.user.userId)
      const brand = typeof body.brand_name === 'string' ? body.brand_name.trim() : ''
      if ([...brand].length > 40) return ctx.fail(422, 'validation_failed', '请求参数校验未通过', { brand_name: '品牌名最多 40 个字' })
      if (r.status === '') return ctx.fail(403, 'forbidden', NOT_RESELLER)
      r.brand = brand
      ctx.send(204)
    },

    'POST /v1/me/reseller/telegram': async (ctx) => {
      const body = await readStrict(ctx, ['telegram_url', 'telegram_label'])
      if (!body) return
      const r = rs(ctx.user.userId)
      const link = normalizeTelegram(typeof body.telegram_url === 'string' ? body.telegram_url : '')
      if (link === null) return ctx.fail(422, 'validation_failed', '请求参数校验未通过', { telegram_url: '要填 https://t.me/ 开头的群链接，最多 200 个字符' })
      // 同 Go：去首尾空白，最多 20 个字、不许控制字符
      const label = (typeof body.telegram_label === 'string' ? body.telegram_label : '').trim()
      // eslint-disable-next-line no-control-regex
      if ([...label].length > 20 || /[\u0000-\u001f\u007f-\u009f]/.test(label)) return ctx.fail(422, 'validation_failed', '请求参数校验未通过', { telegram_label: '按钮文字最多 20 个字' })
      if (r.status === '') return ctx.fail(403, 'forbidden', NOT_RESELLER)
      // 暂停中不能改（同 Go：后台可能刚清掉一条不合适的）
      if (r.status !== 'active') return ctx.fail(403, 'forbidden', SUSPENDED)
      r.telegram = link
      r.telegramLabel = label
      ctx.send(204)
    },

    'POST /v1/me/reseller/renew-url': async (ctx) => {
      const body = await readStrict(ctx, ['renew_url'])
      if (!body) return
      const r = rs(ctx.user.userId)
      const link = normalizeRenewUrl(typeof body.renew_url === 'string' ? body.renew_url : '')
      if (link === null) return ctx.fail(422, 'validation_failed', '请求参数校验未通过', { renew_url: '要填 https:// 或 http:// 开头的完整网址' })
      if (r.status === '') return ctx.fail(403, 'forbidden', NOT_RESELLER)
      if (r.status !== 'active') return ctx.fail(403, 'forbidden', SUSPENDED)
      r.renewUrl = link
      ctx.send(204)
    },

    'POST /v1/me/reseller/custom-lines': async (ctx) => {
      const body = await readStrict(ctx, ['lines'])
      if (!body) return
      const r = rs(ctx.user.userId)
      const checked = customLinesCheck(body.lines ?? [])
      if (checked === null) return ctx.fail(400, 'bad_request', '字段 "lines" 类型不正确')
      if ('problem' in checked) return ctx.fail(422, 'validation_failed', '请求参数校验未通过', { lines: checked.problem })
      if (r.status === '') return ctx.fail(403, 'forbidden', NOT_RESELLER)
      if (r.status !== 'active') return ctx.fail(403, 'forbidden', SUSPENDED)
      r.customLines = checked.lines
      ctx.send(204)
    },
  },
}
