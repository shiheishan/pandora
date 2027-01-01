import type { MockModule } from '../types.ts'

// 续费保持原价（GET/POST v1/settings/renewal-price，Go settings 的 renewal 组）：缺省关、保留 3 天
const renewalPrice = { keep_price: false, keep_days: 3 }

export const renewalPriceSettings: MockModule = {
  routes: {
    'GET /v1/settings/renewal-price': (ctx) => {
      ctx.send(200, { ...renewalPrice })
    },

    // 整份写，两项必填；天数 1–30（Go settings/service/renewal_price.go）
    'POST /v1/settings/renewal-price': async (ctx) => {
      const body = await ctx.body()
      if (!body) return ctx.fail(400, 'bad_request', '请求体不是合法的 JSON')
      const extra = Object.keys(body).find((k) => k !== 'keep_price' && k !== 'keep_days')
      if (extra) return ctx.fail(400, 'bad_request', `请求体包含未知字段 "${extra}"`)
      const fields: Record<string, string> = {}
      const on = body.keep_price
      if (typeof on !== 'boolean') fields.keep_price = '必填'
      const d = body.keep_days
      if (d === undefined || d === null || typeof d !== 'number' || !Number.isInteger(d)) fields.keep_days = '必填'
      else if (d < 1 || d > 30) fields.keep_days = '保留天数要在 1 到 30 之间'
      if (Object.keys(fields).length) return ctx.fail(422, 'validation_failed', '请求参数校验未通过', fields)
      renewalPrice.keep_price = on as boolean
      renewalPrice.keep_days = d as number
      ctx.send(200, { ...renewalPrice })
    },
  },
}
