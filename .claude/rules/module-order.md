---
paths:
  - "panel/internal/module/order/**"
  - "panel/internal/module/ledger/**"
  - "panel/internal/module/commission/**"
  - "panel/internal/module/promo/**"
---

# 订单、账本、佣金与优惠券模块

> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 购买限制（未支付上限、每人份数上限）→ `module-order-limits.md`（`order/service/limits*`、`landings*`、`repo/limits*`）
> - 节点商品下架后才到账 → `module-order-archived.md`（`order/service/archived*`）
> - 换套餐剩余价值 → `module-order-proration.md`（`order/service/proration*`、`change*`、`valuer*`）
> - 流量重置单、流量加油包单 → `module-order-reset-boost.md`（`reset_order*`、`boost_order*`）
> - 人工开单、取消、迟到款重买、后台读视图与列表 → `module-order-flows.md`（`manual*`、`placement*`、`cancel*`、`late_repurchase*`、`reads*`、`repo/list*`）
> - 旧站历史订单 → `module-order-legacy.md`；独立节点购买 → `module-order-node-shop.md`；分销单 → `module-order-reseller.md`
> - 佣金细则（多级分销、单独设置、提现、注销作废、期初佣金）→ `module-commission.md`（`commission/**`）
> - 余额流水读接口 → `module-ledger-reads.md`（`ledger/**/balance_entries*`、`history*`、`ledger/handler/`）
> - 锁序（防死锁 40P01）：结算主链、建单主链、注销账号、佣金各路径 → `module-order-locking.md`（`order/service/create*`、`reserve*`、`settle*`、`cancel*`、`ledger/service/post*`、`holds*`、`commission/service/accrue*`、`settle*`、`transfer*`、`withdraw*`）
> - 结算与挂账边界 → `module-order-settlement.md`（`order/service/settle*`、`payops*`、`fulfil*`、`archived*`）
> - 订单模型与金额约束、换套餐与购买落点 → `module-order-model.md`（`order/service/amounts*`、`types*`、`quote*`、`checkout*`、`landings*`、`change*`、`stack*`）
> - 数据巡检的只读检查 → `module-order-integrity.md`（`order|ledger|commission/**/integrity*`）


- 订单状态机（2026-11-12 批 5.1）：转换表只有 `service/state.go` 的 `orderTransitions`（pending_payment → paid / cancelled / expired，paid → fulfilled，三个终态无出边），判定 `CanTransition`；状态只经 `moveOrder` 写（先查表，再 `repo.UpdateOrder` 带 `WHERE status = 旧状态`，非法或被并发改走都回 `ErrStateChanged`、不写库），`UpdateOrder` 不许有别的调用方。`fulfil`、`releaseOrderWith` 在做副作用之前先按表判。守卫：`state_test.go` 穷举 5×5、`state_pg_test.go` 的 `TestOrderStatusCheckMatchesGo`（Go 状态集合 = 库里 `orders_status_check`）与 `TestMoveOrderRejectsIllegalAndStale`；并发见 `TestConcurrentCancelVersusWebhook`、`TestExpireDueSkipsLockedOrder`。加状态要同时改迁移的 CHECK、`FilterStatuses`、转换表与前端 `ORDER_STATUSES`。

- 给门户看的原话（409 / 422 原样显示）用门户叫法「套餐 / 一份 / 本期 / 链接」，不写「订阅、周期、续回、剩余价值、抵扣、降级」（禁用词表以 `panel/frontend/tests/mock-portal-wording.test.ts` 为准，后端原话没有自动守卫，改文案时自己对照；只给后台看的原话不受限）。门户假后端抄了其中几句（`dev/mock/portal/`），改一处同步另一处。

- 账本与佣金：
  - 已扣回错误退款的内部重分类仅经 `CorrectRecoveredRefund`：复用 `balance_adjusted`，专用 `source_type=refund_correction` 指向原退款，备注绑定实际扣回交易；咨询锁防重复，科目按 ID 同批加锁，借 suspense/manual_adjust、贷 platform_revenue/main，不改用户余额。保留实际执行时间；`RevenueByDay` 对该来源按原退款时间归日，总额只统计一次，不另加展示调整。
  - 余额流水读接口在 `module-ledger-reads.md`。改记账写路径时守住「先锁科目、再插分录、分录 id 用库默认 uuidv7」，否则余额流水与门户钱包两个读接口的顺序与变动后余额都会错。
  - 账本科目按 id 升序加锁（见上面「科目怎么加锁」）。`Post` 拒收专用 kind（`KindBalanceHold`, `KindBalanceRelease`, `KindOrderPaid`, `KindBalanceAdjusted` 须调专用方法）。
  - 佣金细则在 `module-commission.md`。可用佣金唯一口径：`available = 已解冻 + 期初佣金 − 在途提现 − 已打款 − 已转余额 − 注销作废`（`availableFrom`），提现、转余额、注销作废都读它；提现申请与转余额都先 `LockUser`；提现申请与审批只改状态，打款 `MarkWithdrawalPaid` 才记账。
- 优惠券（promo）：
  - 流量重置单不收券（用户 10-14 定）：rejection `ErrCouponNotForReset`「流量重置不能使用优惠码」由 order 对重置单直接回，promo 的 `apply` 不认订单种类。
  - 门户的券试算接口 `POST /coupons/preview` 已删（门户金额全走 `v1/me/checkout/quote`）；promo 的 `CatalogReader` 只剩 `MissingPlans`。

## 迁入的旧站历史订单（迁移 00098）
- 细则在 `module-order-legacy.md`。旧单在只读表 `legacy_orders`，**不进 `orders`**，不进账本、不进巡检、不计佣。

## 迁入账号的期初可提现佣金（迁移 00099）
- 细则在 `module-commission.md`。期初佣金在只追加表 `commission_openings`，与普通可提现佣金同池、不区分。

## 独立节点购买（`KindNode`；商品属 catalog，授权属 subscription）
- 细则在 `module-order-node-shop.md`。资格认买家生效中的任一套餐（一次性也算，2026-12-02）；落点由 subscription 的 `NodeBindTarget` 定，续费沿用原来那份。

## 分销单（迁移 00149，`service/reseller.go`）
- `orders.channel`：`retail`（缺省）/ `reseller`；CHECK `orders_reseller_shape`：分销单只能是新购或续费、不带券、`discount_amount = 0`、`proration_credit_amount = 0`。`place` 是唯一建单处，`Channel` 一律显式写。
- 其余细则在 `module-order-reseller.md`。分销单不过 `purchaseGate`、不收券、不计佣（不调 `PaidHook`），余额付满整单；批量任一份失败整批回滚。

> 历史理由、实现细节与被精简条目的完整原文在 `docs/rules-history/module-order.md`（不自动加载，需要背景时再读）。
