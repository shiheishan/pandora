---
paths:
  - "panel/internal/module/order/service/amounts*"
  - "panel/internal/module/order/service/types*"
  - "panel/internal/module/order/service/quote*"
  - "panel/internal/module/order/service/checkout*"
  - "panel/internal/module/order/service/landings*"
  - "panel/internal/module/order/service/change*"
  - "panel/internal/module/order/service/stack*"
---

# 订单模块：订单模型、金额约束、换套餐与购买落点

- 订单模型与金额约束（钱 R1–R6）：
  - 种类七种（`KindNew`、`KindRenewal`、`KindUpgrade`、`KindStack`、`KindTopup`、`KindTrafficReset`、`KindBoost`；节点购买 `KindNode` 见下面「独立节点购买」）；`KindStack` 是一次性套餐再买同一个叠加到原订阅（履约调 `subs.Stack`：总流量加上、天数顺延、版本切到下单时的当前版本）；状态五种（`StatusPending`、`StatusPaid`、`StatusFulfilled`、`StatusCancelled`、`StatusExpired`）。`KindUpgrade` 覆盖升级与降级。
  - 库里恒等式 `total = greatest(subtotal − discount − proration_credit, 0) − waived`；`OrderTotal` 只算前半段，`waived` 由调用方另减。`proration_credit` 仅 upgrade 单非零。
  - 券只按套餐限定（`promosvc.Target{UserID, PlanID, Subtotal}`）；新购、续费、叠加、换套餐给套餐 id；充值与流量重置不用券。
  - 续费只许订阅套餐（catalog `UseRenewal` 拒一次性与关了续费的）；续费单的订单行记套餐当前版本，提前续费由配额滚动在新周期开始时切过去，过期恢复当场切。
  - 换套餐剩余价值的公式、迁入订阅按月价估在 `module-order-proration.md`；分销销毁退款、礼品卡换掉、后台开单预览都走 `proration.go` 那一处，不另写口径。向零截断到分，比值交叉相乘。
  - 余额抵扣 `PlanBalance`；换套餐零头免除 `WaiveSmallDue`（仅 upgrade 单，上限 99 分，单独记 `waived_amount`，不并入券折扣）。
- 换套餐与购买落点：
  - 同一订阅同时只许一张未完结的续费、叠加或变更单（库约束 `orders_one_open_subscription_change` 覆盖 renewal、upgrade、stack，建单先拦截回 409 `ErrOpenChange`）。
  - 新购同一个套餐、已有一份没停用的（没选「新开一份」）：一次性回 `ErrSamePlanUseStack`，订阅回 `ErrSamePlanUseRenewal`。门户落点 `GET /me/checkout/landings?plan_id=`（`Landings`）列出：新开（到了每人份数上限时带 `disabled_reason`，见上面「每人份数上限」）；同款一次性 → 叠加、同款订阅 → 续费；别的套餐（允许换）→ 换掉；挂着未完结续费、叠加或变更单的那份不列。
  - 流量重置单、流量加油包单的细则在 `module-order-reset-boost.md`：永远按原价、不收券（库约束 `orders_traffic_reset_no_discount`、`orders_boost_no_discount` 兜底）；同一订阅同时只许一张未完结的重置单 / 加油包单（`orders_one_open_traffic_reset`、`orders_one_open_boost`）；锁序 订单 → 订阅 → 预留 → 科目。
  - 人工开单、后台开单落点、取消、迟到款自动重买、后台读视图与列表筛选在 `module-order-flows.md`。后台取消 `expected_state_version` 必填；人工开单原因必填 5–500 字、不接受 `balance` 结算。

> 从 `module-order.md` 拆出，按路径单独加载，文字未改。
