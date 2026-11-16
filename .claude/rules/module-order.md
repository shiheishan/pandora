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

- 订单状态机（2026-11-12 批 5.1）：转换表只有 `service/state.go` 的 `orderTransitions`（pending_payment → paid / cancelled / expired，paid → fulfilled，三个终态无出边），判定 `CanTransition`；状态只经 `moveOrder` 写（先查表，再 `repo.UpdateOrder` 带 `WHERE status = 旧状态`，非法或被并发改走都回 `ErrStateChanged`、不写库），`UpdateOrder` 不许有别的调用方。`fulfil`、`releaseOrderWith` 在做副作用之前先按表判。守卫：`state_test.go` 穷举 5×5、`state_pg_test.go` 的 `TestOrderStatusCheckMatchesGo`（Go 状态集合 = 库里 `orders_status_check`）与 `TestMoveOrderRejectsIllegalAndStale`；并发见 `TestConcurrentCancelVersusWebhook`、`TestExpireDueSkipsLockedOrder`。加状态要同时改迁移的 CHECK、`FilterStatuses`、转换表与前端 `ORDER_STATUSES`。
- 锁序（防死锁 40P01）：
  - 结算主链：订单行（`OrderByID` 锁行）→ 订阅（`subs.Lock`，续费/换套餐/叠加/流量重置）→ 预留确认（`captureReservation` 锁券）→ 记账（`postSettlement`，经 `lockAccounts` 稳定顺序锁科目）→ 订单状态（`markPaid`）→ `PaidHook` → 履约（`fulfil`）。
  - 购买限制（settings 的 `purchase` 组，细则在 `module-order-limits.md`）：只管门户建单，后台人工开单与礼品卡兑换不受限。开着时 `place` 开头（`now` 之后、锁券之前）拿本人的建单咨询锁 `order:purchases:<用户 id>`（只有 place 拿它；放在锁券之后会与同券的新购 + 续费并发互等）。份数计数只在 `subscriptionCap` 一处。
  - 建单主链：新购锁套餐行（`catalog.Offer`）；续费/叠加/流量重置锁订阅；换套餐建单先锁订阅（`subs.Lock`）；带券时先 `promo.Lock` 把券行锁成 FOR UPDATE，再插订单，再 `promo.Reserve`（同一行，重入）与 `ledger.HoldForOrder`。先锁券是防死锁：插订单时 coupon_id 外键检查给券行加 KEY SHARE，若之后才升级成 FOR UPDATE，同券并发建单会互等（40P01）。取消/超时释放先锁订单行。门户各建单事务与后台开单（`requireUser`）的第一步是 `rejectDeleted`（identity `IsDeleted`，给用户行加共享锁），已注销 409「账号已注销」。后台调账 `AdjustBalance` 对已注销账号只拒加钱，扣减照常（仍要原因、重认证、审计）。
  - 注销账号：identity 在注销事务里锁用户行后先调 commission 的 `LockForDeletion`（拿 `LockUser` 咨询锁），再调 `CancelUserPending`（`service/cancel.go`），按 id 升序锁该用户全部待付单逐张 `releaseOrder`（原因 `ReasonAccountDeleted`，作废在途支付意图），之后到的回调按 `CaseReleasedOrder` 挂账；停完订阅后调 commission 的 `VoidForDeletedUser`（见下面「注销作废」）。咨询锁要在释放冻结之前拿：释放会锁他的余额科目，转余额是拿着咨询锁与可提现佣金再等余额，反过来就互等。
  - 发起支付（`Pay`）：事务里锁订单行、核对可付，调 `payments.BeginIntent` 占住意图后提交；`payments.CompleteIntent` 在事务外调（渠道可能联网，不占库连接和订单锁）。`/orders/:id/pay` 按账号每分钟 10 次（`PayPerMinute`，键 `order_pay`）。
  - 余额全额支付走 `CaptureFromBalance`：用户余额、冻结、收入三科目按 ID 升序一次锁完，冻结直出 captured，不要分步锁。
  - 科目怎么加锁：`ledger` 的 `lockAccounts` 先按 `(Type, UserID, Ref)` 排好去重（`sortedRefs`，只决定建科目 `EnsureAccounts` 的顺序），真正加行锁的是 `repo.LockAccounts` 一条 `ORDER BY id FOR UPDATE`，即按科目 id 升序逐行拿；一笔分录的科目在一条语句里锁完，但语句中途可能拿着 id 小的科目去等 id 大的。
  - 通则（防 40P01）：一个事务里每多记一笔分录，就多一批「拿着前一批科目再去等新科目」的锁。凡是要在同一事务里先锁某人的佣金科目（待结、可提现）、再锁他的余额科目的，一律拆成两个事务：前一个事务提交后，后一个先拿 `LockUser`，再用一笔分录同时锁可提现与余额（手动转余额、自动转余额都这样）；不在解冻、计提这类拿着佣金科目的事务里顺手碰余额。以后加类似路径照这条查：不拿着用户的佣金科目去等余额，也不拿着余额去等平台收入以外的科目。
    四方环（转余额拿着可提现等余额 → 余额付款拿着余额等平台收入 → 别人的订单结算拿着平台收入等待结 → 解冻拿着待结等可提现）不可达（科目 id 是 uuidv7、按创建先后递增，平台收入的 id 总小于某人的待结；推导见历史文档）；不要为它改结算。
  - 佣金各路径的锁序：计提 `OnOrderPaid`（在订单结算事务里，已持平台收入）→「首单」时 `LockReferee` → 各级受益人的待结佣金；解冻 `settleOne`：条目行（SKIP LOCKED）→ 推荐人的待结、可提现佣金（一笔分录）；自动转余额 `autoTransferOne`：`LockUser` → 条目行（SKIP LOCKED）→ 可提现佣金与余额（一笔分录）；手动转余额、提现申请：`LockUser` 打头；打款 `MarkWithdrawalPaid`：提现行 → 可提现佣金与打款渠道（一笔分录）；注销作废 `VoidForDeletedUser`（`service/deleted.go`）：`LockUser`（注销开头已由 `LockForDeletion` 拿过，重入）→ 在途提现行（按 id 升序）→ 冻结中条目行（一条语句按 id 升序）→ 逐笔分录锁 待结或可提现佣金 + 平台收入 main；拿科目前不持有佣金科目，与以上各路径都不互等。
- 结算与挂账边界：
  - 结算由 order 实现 `paymentsvc.Settler`（`SettlePayment`）：金额不符回普通错误整笔回滚；订单不可付时（已取消/超时回 `CaseReleasedOrder`，已付回 `CaseExcessCapture`，订阅已停用、换套餐周期已变、续费或叠加单的订单行套餐与订阅现在的套餐不同、或流量重置单的订阅已不在生效中、套餐版本与订单行不同、没有限额流量配额、或作依据的流量配额行（`resetBasis`）这一期已结束还没滚（`periodEnded`）或 `period_start` 晚于建单时刻（`resetPayable`，见下面「流量重置单」）回 `CaseIneligibleSubscription`；订单行套餐已归档回 `CaseArchivedPlan`，见下一条）返回 `paymentsvc.NotPayable` 转入挂账。
  - 节点商品下架后才到账（细则与锁序在 `module-order-archived.md`）：下架不取消待付单；`SettlePayment` 对已下架的回 `NotPayable(CaseArchivedPlan)`，payment 回滚保存点后调 `CloseArchivedOrder`，钱转入余额、订单 `cancelled`（`plan_archived`）。不记订单收入、不开通、不计佣；surcharge 照记手续费收入、不退。
  - 充值单结算记 `KindBalanceTopup`；其他订单走 `PostOrderPaid` 扣减余额冻结。
  - 用户手续费（surcharge，00042）：payment 交来的 `SettleInput.Amount` 已扣掉 surcharge、等于订单应付，订单核对与佣金基数都不含它；`SettleInput.Surcharge` 由 `postSettlement` 原样传给账本（`OrderPaid.Surcharge`、充值同理），在同一笔交易里单独贷记 `platform_revenue / payment_surcharge`（`ledgersvc.RefSurcharge`），不新增交易类型。订单总额与应付不变。用例在 `settle_surcharge_pg_test.go`（充值单余额只加应付、新购单佣金钩子拿到的金额不含手续费、只付应付被拒）。
- 给门户看的原话（409 / 422 原样显示）用门户叫法「套餐 / 一份 / 本期 / 链接」，不写「订阅、周期、续回、剩余价值、抵扣、降级」（禁用词表以 `panel/frontend/tests/mock-portal-wording.test.ts` 为准，后端原话没有自动守卫，改文案时自己对照；只给后台看的原话不受限）。门户假后端抄了其中几句（`dev/mock/portal/`），改一处同步另一处。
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
- 账本与佣金：
  - 余额流水读接口在 `module-ledger-reads.md`。改记账写路径时守住「先锁科目、再插分录、分录 id 用库默认 uuidv7」，否则余额流水与门户钱包两个读接口的顺序与变动后余额都会错。
  - 账本科目按 id 升序加锁（见上面「科目怎么加锁」）。`Post` 拒收专用 kind（`KindBalanceHold`, `KindBalanceRelease`, `KindOrderPaid`, `KindBalanceAdjusted` 须调专用方法）。
  - 佣金细则在 `module-commission.md`。可用佣金唯一口径：`available = 已解冻 + 期初佣金 − 在途提现 − 已打款 − 已转余额 − 注销作废`（`availableFrom`），提现、转余额、注销作废都读它；提现申请与转余额都先 `LockUser`；提现申请与审批只改状态，打款 `MarkWithdrawalPaid` 才记账。
- 优惠券（promo）：
  - 流量重置单不收券（用户 10-14 定）：rejection `ErrCouponNotForReset`「流量重置不能使用优惠码」由 order 对重置单直接回，promo 的 `apply` 不认订单种类。
  - 门户的券试算接口 `POST /coupons/preview` 已删（门户金额全走 `v1/me/checkout/quote`）；promo 的 `CatalogReader` 只剩 `MissingPlans`。
- 数据巡检的只读检查（report:integrity 每 30 分钟调，规则见 `module-report-audit.md`「数据巡检」）：SQL 在各自的 `repo/integrity.go`，service 包一层 `integrity.FromRows`，返回违例数 + 至多 5 个样例 id（新的在前）。
  - ledger（`service/integrity.go`）：`CheckDrift`（科目余额缓存 ≠ 全部分录合计，全表按科目聚合一遍；后台概览的 `ledger_drift_accounts` 也取它）、`CheckHolds`（`user_balance_hold` 科目余额 ≠ 该用户 `held` 冻结行合计，样例是用户 id）。
  - order：`CheckPaidUnfulfilled`（提交后还停在 `paid`）、`CheckReservations`（held 预留挂在非待付单上，或待付单的预留不是 held）、`UnsettledAmong`（给 payment / commission 那两项核订单状态，数组以文本字面量传）。
  - commission：`EntriesSince`（近窗口没作废的条目 → 订单；作废是运维手册里这项的修法，作废后不再算）。
  - 改结算、预留、冻结、计提的写路径时，对照这几项看会不会造出合法的中间态被误报；`repo/integrity.go` 的条件改了，同步运维手册 `panel/deploy/RUNBOOK.md` 第 16 章对应小节的确认 SQL。

## 迁入的旧站历史订单（迁移 00098）
- 细则在 `module-order-legacy.md`。旧单在只读表 `legacy_orders`，**不进 `orders`**，不进账本、不进巡检、不计佣。

## 迁入账号的期初可提现佣金（迁移 00099）
- 细则在 `module-commission.md`。期初佣金在只追加表 `commission_openings`，与普通可提现佣金同池、不区分。

## 独立节点购买（`KindNode`；商品属 catalog，授权属 subscription）
- 细则在 `module-order-node-shop.md`。资格只认买家生效中的订阅套餐（一次性不算）；落点由 subscription 的 `NodeBindTarget` 定，续费沿用原来那份。

## 分销单（迁移 00149，`service/reseller.go`）
- `orders.channel`：`retail`（缺省）/ `reseller`；CHECK `orders_reseller_shape`：分销单只能是新购或续费、不带券、`discount_amount = 0`、`proration_credit_amount = 0`。`place` 是唯一建单处，`Channel` 一律显式写。
- 其余细则在 `module-order-reseller.md`。分销单不过 `purchaseGate`、不收券、不计佣（不调 `PaidHook`），余额付满整单；批量任一份失败整批回滚。

> 历史理由、实现细节与被精简条目的完整原文在 `docs/rules-history/module-order.md`（不自动加载，需要背景时再读）。
