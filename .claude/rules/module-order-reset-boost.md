---
paths:
  - "panel/internal/module/order/service/reset_order*"
  - "panel/internal/module/order/service/boost_order*"
  - "panel/internal/module/order/repo/reset*"
  - "panel/internal/module/order/repo/boost*"
  - "panel/internal/module/order/handler/reset*"
  - "panel/internal/module/order/handler/boost*"
---

# 订单模块：流量重置单与流量加油包单

  - 流量重置单（xb-order #32，`service/reset_order.go`）：只在生效中、有限额流量配额、套餐配了重置价（`Plan.ResetPrice`）的订阅上卖；报价 `action=reset` 不卖时回空数组。
    次数上限 `Plan.ResetLimit`（nil 不限）：`subs.ResetsUsed`（订阅套餐数本周期、一次性数有效期内的付费重置）达到上限时报价与建单都回 409 `reset_limit_reached`（`ErrResetLimitReached`「本期的流量重置次数已用完」，一次性 `ErrResetLimitReachedOneTime`「有效期内的流量重置次数已用完」）。
    跨周期判断的依据行 `resetBasis`：限额流量配额里周期最长的一行（没有周期末最长，其余按 `period_end − period_start`），卖（`loadResetOffer`）与收（`resetPayable`）共用；同时有日限额与周期限额时日行滚动不影响（10-14 增量审查定）。履约照旧清全部流量配额行。
    配额滚动任务约 10 分钟一次，新一期起点写边界值而不是滚动时刻，所以设边界为 T：依据行这一期已结束还没滚（`periodEnded`：`period_end <= now`）时不卖，报价与建单都回 409 `ErrResetPeriodSwitching`（报价不回空数组，门户重置入口照原话提示稍后再来）；付款落在这段间隙的进挂账；建单在 T 前、付款在滚动后的，由依据行 `period_start` 晚于建单时刻挡住进挂账。
    订单行是第三种形状：套餐与订阅当时的版本，没有价格档与周期，名字「流量重置 · <套餐名>」。同一订阅同时只许一张未完结的重置单（`orders_one_open_traffic_reset`；建单与报价先查回 `order_pending`，撞索引回 `errOpenReset`）。
    永远按原价收（用户 10-14 定）：不收券。`place` 对重置单带券码直接回 rejection `promosvc.ErrCouponNotForReset`（不调 Evaluate），报价带券码落 `coupon_error`、`discount` 为 0；库约束 `orders_traffic_reset_no_discount`（重置单 `discount_amount = 0` 且 `coupon_id` 为空）兜底。可用余额：余额全额抵扣时应付为 0，照样走 `settleZeroPay` 当场履约（这条路不是只为折扣存在，保留）。
    履约调 `subs.ResetTraffic`（原因 `subsvc.ResetOrder`，备注订单号，`At` 传结算时刻，与 `resetPayable` 判生效用同一个 now；写重置日志、通知节点名单）。佣金照现有口径（非充值、总额 > 0 的收款单计佣），基数即原价。
    插件事件：发 `order.created`、应付为 0（余额全额）的单发 `order.paid`，不发 `subscription.provisioned`（重置不改到期；叠加单顺延到期，按续期发 `subscription.provisioned`）。付款后给管理员群组发收款提醒、不给用户发支付成功通知（见 module-notify）。
- 流量加油包单（2026-11-08，用户定：本期末作废、每套餐自带档位、只订阅套餐、不收券、不限次数、佣金同其他订单；`service/boost_order.go`、`repo/boost.go`、迁移 00119，`KindBoost = "boost"`）：用户在流量不够时按套餐档位（catalog `plan_boosts`）买一份，付款后立即加到这一份本期的 `bonus_value`（`subs.GrantBonus`，来源 `BonusBoost`，备注订单号；与礼品卡、后台加流量同一列，周期滚动时清零）。
  - 报价 `action=boost`（`subscription_id` 必填，`boost_bytes` 可选只报一档）每档一条，`boost_bytes` 在报价行上；一次性套餐、没配档位、不限流量报价回空数组；本期刚结束正在换期回 409 `ErrResetPeriodSwitching`（与重置同依据行 `resetBasis`）。建单 `POST v1/me/subscriptions/:id/boost`（`boost_bytes` 选档，结账部分同重置单）。订单行：套餐与订阅当时的版本，无价格档与周期，`boost_bytes` 快照流量，名字「流量加油包 · <套餐名>」。
  - 永远按原价：带券码 `place` 回 `errCouponNotForBoost`，报价落 `coupon_error`，库约束 `orders_boost_no_discount`；同一份同时只许一张未完结的加油包单（`orders_one_open_boost`，建单与报价先查回 `order_pending`，撞索引回 `errOpenBoost`）；锁序同重置单（订单 → 订阅 → 预留 → 科目）。
  - 结算 `boostPayable`：订阅不在生效中、套餐不同于订单行、没有限额流量配额、依据行这一期已结束 → `CaseIneligibleSubscription` 挂账；套餐版本不同不影响。履约 `fulfilBoost` 读订单行的 `boost_bytes`。
  - 通知：只给管理员写收款提醒（套餐一栏前缀「流量加油包 · 」），不给用户发「套餐已开通」（`notify/service/scan_paid.go` 的 `adminOnlyKind`）。插件事件 `order.created` / 零应付 `order.paid` 照新购、叠加、重置发。
  - 报表：`salesOrderCond` 把 `boost` 并进销售口径（new / renewal / upgrade / boost），仪表盘「收入构成」里加油包单列一类，套餐拆分也按订单行套餐计入；叠加、流量重置原来就不在内。用户端入口见 screens-portal-subs.md / screens-portal-payment.md。用例：`TestBoostPaidAddsBonus` 末尾核对 `SalesBreakdown`。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
