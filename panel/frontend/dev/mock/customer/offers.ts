import type { MockModule } from '../types.ts'
import { mockNow } from '../clock.ts'
import { readStrict } from './billing.ts'
import { customerState, gate, type CustomerState } from './fixtures.ts'

// ---------------------------------------------------------------------------
// 展示券（照 Go promo/handler/offers.go 的 GET v1/me/coupon-offers）
//   缺省回空列表（= 发布开关 release.marketing.coupon_offers 对这个账号关着）：页面和以前一样，
//   已有的浏览器用例与逐页截图不会被弹窗挡住。
//   只在假后端里：POST /v1/__mock/coupon-offers {shown} 给本人打开或收起演示券 NY25
//   （满 ¥25 打 8 折，3 天 5 小时后到期；catalog.ts 的 COUPONS 里有同名的券，带着它进确认页能真的算出折扣）。切场景复原。
// ---------------------------------------------------------------------------

const shownByState = new WeakMap<CustomerState, boolean>()

const DEMO_LEFT_MS = (3 * 24 + 5) * 3_600_000

export const offers: MockModule = {
  routes: {
    'GET /v1/me/coupon-offers': async (ctx) => {
      if (!(await gate(ctx))) return
      const shown = shownByState.get(customerState(ctx.user.userId)) === true
      ctx.send(200, {
        offers: shown
          ? [
              {
                code: 'NY25',
                name: '元旦券',
                discount_type: 'percent',
                discount_value: 2000,
                max_discount: null,
                min_order_amount: 2500,
                applicable_plan_ids: [],
                valid_until: new Date(mockNow() + DEMO_LEFT_MS).toISOString(),
              },
            ]
          : [],
      })
    },

    'POST /v1/__mock/coupon-offers': async (ctx) => {
      const body = await readStrict(ctx, ['shown'])
      if (!body) return
      if (typeof body.shown !== 'boolean') return ctx.fail(422, 'validation_failed', '请求参数校验未通过', { shown: '必须是布尔值' })
      shownByState.set(customerState(ctx.user.userId), body.shown)
      ctx.send(200, { shown: body.shown })
    },
  },
}
