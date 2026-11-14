---
paths:
  - "panel/internal/module/order/**"
  - "panel/internal/module/ledger/**"
  - "panel/internal/module/commission/**"
  - "panel/internal/module/promo/**"
---

# 订单、账本、佣金与优惠券模块

- 订单状态机（2026-11-12 批 5.1）：转换表只有 `service/state.go` 的 `orderTransitions`（pending_payment → paid / cancelled / expired，paid → fulfilled，三个终态无出边），判定 `CanTransition`；状态只经 `moveOrder` 写（先查表，再 `repo.UpdateOrder` 带 `WHERE status = 旧状态`，非法或被并发改走都回 `ErrStateChanged`、不写库），`UpdateOrder` 不许有别的调用方。`fulfil`、`releaseOrderWith` 在做副作用之前先按表判。守卫：`state_test.go` 穷举 5×5、`state_pg_test.go` 的 `TestOrderStatusCheckMatchesGo`（Go 状态集合 = 库里 `orders_status_check`）与 `TestMoveOrderRejectsIllegalAndStale`；并发见 `TestConcurrentCancelVersusWebhook`、`TestExpireDueSkipsLockedOrder`。加状态要同时改迁移的 CHECK、`FilterStatuses`、转换表与前端 `ORDER_STATUSES`。
- 锁序（防死锁 40P01）：
  - 结算主链：订单行（`OrderByID` 锁行）→ 订阅（`subs.Lock`，续费/换套餐/叠加/流量重置）→ 预留确认（`captureReservation` 锁券）→ 记账（`postSettlement`，经 `lockAccounts` 稳定顺序锁科目）→ 订单状态（`markPaid`）→ `PaidHook` → 履约（`fulfil`）。
  - 购买限制（settings 的 `purchase` 组，`PurchaseLimits` 端口，`UsePurchaseLimits` 注入，每次现查；`service/limits.go`、`repo/limits.go`）：只管门户建单（`draft.Manual == nil`），后台人工开单与礼品卡兑换不受限。两项都为 0（缺省）时只多读一次设置、不拿锁不计数；任一开着时 `place` 开头（`now` 之后、锁券之前）拿本人的建单咨询锁 `order:purchases:<用户 id>`（`LockUserPurchases`，只有 place 拿它，与结算、取消不交叉；放在锁券之后会与同券的新购 + 续费并发互等）。
    - 每人同时未支付订单上限：本单算好应付、插单之前（计数不含本单，所以 `>=`），仍要付钱（`bal.Payable` 为正）才查；全额余额、0 元的单不查。数 `pending_payment` 且 `expires_at > now` 的单（`PendingCounts.All`）：过了付款期限的单用户已付不了，不该再占他的下单名额，`>=` 上限回 409「你还有 N 笔订单没付款…」。
    - 每人份数上限（`purchase.max_subscriptions`）：建单只在 `KindNew` 查（与应付金额无关，0 元、全额余额的新购照样查；续费、叠加、换套餐、流量重置不查）。计数只在 `subscriptionCap` 一处（`service/limits.go`）= 手里的份（subscription 的 `HeldCountsByUser`：生效的加过期但还能续费的，即续费窗口没关、`StateAt` 不为 `StateEnded`；用户 10-20 定「能续回的也算一份」，否则先新开、再续回旧的就能绕过）+ 本人全部待付新购单（`PendingCounts.New`，**不看** `expires_at`：过了期限、超时任务还没扫到的单，渠道迟到回调照样会结算出一份，偏严算进去，扫掉后自然放开；与未支付上限口径不同就是为这个）。`>=` 上限回 409 `subscription_limit_reached`（`errTooManySubscriptions`：「每人最多 N 份套餐（过期不到 30 天、还能续费的也算），你已经有 M 份[（含 K 张没付款的新买订单）]。可以给已有的一份续费或换套餐[，或先付掉、取消没付款的订单]」；独立码，不用普通 `conflict`）。先数订单再数订阅：并发结算把待付新购单改成已付并开出订阅，READ COMMITTED 下这样最多多算一份（偏严），反过来会少算一份钻过上限。
    - 读路径提前判（报告 2.2-3）：落点 `Landings` 与报价 `action=new`（`quoteNewLines`，排在同款与待付新购单两项检查之后）经 `subscriptionCapRefusal` 调同一个 `subscriptionCap`，不拿建单咨询锁；落点里新开那项照样列出、带 `DisabledReason`（JSON `disabled_reason`，可选时缺席），报价回同一个 409。没装配购买限制或上限为 0 时只读一次设置、不查表。建单仍在 `purchaseGate` 持锁后再判兜底。
    - 用例：`service/limits_pg_test.go`、`limits_more_pg_test.go`、`limits_held_pg_test.go`、`limits_read_pg_test.go`（落点与报价的读路径）（`TestPurchaseLimit*`；并发 `TestPurchaseLimitUnpaidConcurrent`、`TestPurchaseLimitSubscriptionsConcurrent`）。
  - 建单主链：新购锁套餐行（`catalog.Offer`）；续费/叠加/流量重置锁订阅；换套餐建单先锁订阅（`subs.Lock`）；带券时先 `promo.Lock` 把券行锁成 FOR UPDATE，再插订单，再 `promo.Reserve`（同一行，重入）与 `ledger.HoldForOrder`。先锁券是防死锁：插订单时 coupon_id 外键检查给券行加 KEY SHARE，若之后才升级成 FOR UPDATE，同券并发建单会互等（40P01）；10-16 去掉库存后新购的套餐行只是共享锁，挡不住同套餐并发。取消/超时释放先锁订单行。门户各建单事务与后台开单（`requireUser`）的第一步是 `rejectDeleted`（identity `IsDeleted`，给用户行加共享锁），已注销 409「账号已注销」。后台调账 `AdjustBalance` 对已注销账号只拒加钱，扣减照常（仍要原因、重认证、审计），用于线下退款后冲平留在账号上的余额（注销前的余额、注销时释放的冻结、注销后转入的迟到付款）。
  - 注销账号：identity 在注销事务里锁用户行后先调 commission 的 `LockForDeletion`（拿 `LockUser` 咨询锁），再调 `CancelUserPending`（`service/cancel.go`），按 id 升序锁该用户全部待付单逐张 `releaseOrder`（原因 `ReasonAccountDeleted`，作废在途支付意图），之后到的回调按 `CaseReleasedOrder` 挂账；停完订阅后调 commission 的 `VoidForDeletedUser`（见下面「注销作废」）。咨询锁要在释放冻结之前拿：释放会锁他的余额科目，转余额是拿着咨询锁与可提现佣金再等余额，反过来就互等。
  - 发起支付（`Pay`）：事务里锁订单行、核对可付，调 `payments.BeginIntent` 占住意图后提交；`payments.CompleteIntent` 在事务外调（渠道可能联网，不占库连接和订单锁）。`/orders/:id/pay` 按账号每分钟 10 次（`PayPerMinute`，键 `order_pay`）。
  - 余额全额支付走 `CaptureFromBalance`：用户余额、冻结、收入三科目按 ID 升序一次锁完，冻结直出 captured，不要分步锁。
  - 科目怎么加锁：`ledger` 的 `lockAccounts` 先按 `(Type, UserID, Ref)` 排好去重（`sortedRefs`，只决定建科目 `EnsureAccounts` 的顺序），真正加行锁的是 `repo.LockAccounts` 一条 `ORDER BY id FOR UPDATE`，即按科目 id 升序逐行拿；一笔分录的科目在一条语句里锁完，但语句中途可能拿着 id 小的科目去等 id 大的。
  - 通则（防 40P01）：一个事务里每多记一笔分录，就多一批「拿着前一批科目再去等新科目」的锁。凡是要在同一事务里先锁某人的佣金科目（待结、可提现）、再锁他的余额科目的，一律拆成两个事务：前一个事务提交后，后一个先拿 `LockUser`，再用一笔分录同时锁可提现与余额（手动转余额、自动转余额都这样）；不在解冻、计提这类拿着佣金科目的事务里顺手碰余额。以后加类似路径照这条查：不拿着用户的佣金科目去等余额，也不拿着余额去等平台收入以外的科目。
    四方环（转余额拿着可提现等余额 → 余额付款拿着余额等平台收入 → 别人的订单结算拿着平台收入等待结 → 解冻拿着待结等可提现）要求科目 id 满足「待结 < 可提现 < 余额 < 平台收入」，不可达：`ledger_accounts.id` 是 uuidv7、按创建先后递增，而某人的待结科目只在他第一次拿到计提时建，那时平台收入早已建好（或在同一条 `EnsureAccounts` 里按类型排序先插），所以平台收入的 id 总小于待结。自动转余额的加锁范围与主线早有的手动转余额同形（只多一行条目锁），不是这次引入的；不要为它改结算。
  - 佣金各路径的锁序：计提 `OnOrderPaid`（在订单结算事务里，已持平台收入）→「首单」时 `LockReferee` → 各级受益人的待结佣金；解冻 `settleOne`：条目行（SKIP LOCKED）→ 推荐人的待结、可提现佣金（一笔分录）；自动转余额 `autoTransferOne`：`LockUser` → 条目行（SKIP LOCKED）→ 可提现佣金与余额（一笔分录）；手动转余额、提现申请：`LockUser` 打头；打款 `MarkWithdrawalPaid`：提现行 → 可提现佣金与打款渠道（一笔分录）；注销作废 `VoidForDeletedUser`（`service/deleted.go`）：`LockUser`（注销开头已由 `LockForDeletion` 拿过，重入）→ 在途提现行（按 id 升序）→ 冻结中条目行（一条语句按 id 升序）→ 逐笔分录锁 待结或可提现佣金 + 平台收入 main；拿科目前不持有佣金科目，与以上各路径都不互等。
- 结算与挂账边界：
  - 结算由 order 实现 `paymentsvc.Settler`（`SettlePayment`）：金额不符回普通错误整笔回滚；订单不可付时（已取消/超时回 `CaseReleasedOrder`，已付回 `CaseExcessCapture`，订阅已停用、换套餐周期已变、续费或叠加单的订单行套餐与订阅现在的套餐不同、或流量重置单的订阅已不在生效中、套餐版本与订单行不同、没有限额流量配额、或作依据的流量配额行（`resetBasis`）这一期已结束还没滚（`periodEnded`）或 `period_start` 晚于建单时刻（`resetPayable`，见下面「流量重置单」）回 `CaseIneligibleSubscription`；订单行套餐已归档回 `CaseArchivedPlan`，见下一条）返回 `paymentsvc.NotPayable` 转入挂账。
  - 节点商品下架后才到账（用户 2026-10-16 定「推到余额里面」；套餐没有归档了，2026-11-05，这条路径现在只剩节点商品）：下架不取消待付单，所以 `SettlePayment` 在锁单、核对金额之后、锁订阅之前，对订单行读节点商品此刻的状态（`productArchivedFor`，不是节点商品的订单行恒为否），已下架回 `NotPayable(CaseArchivedPlan)`。payment 回滚保存点（订单行锁随之释放）后调 `CloseArchivedOrder(orderID, settle)`（`service/archived.go`）：重新锁单 → 释放预留与券 → 回调 payment 的 settle（挂账分录、挂账案、意图标成功、同事务转入余额）→ 释放余额冻结 → 作废其余在途意图 → 订单 `cancelled`，`cancel_reason = plan_archived`（`ReasonPlanArchived`，`releaseOrderWith` 的 `beforeHold` 钩子插在券与冻结之间）。不记订单收入（不记 `order_paid`）；加收的 surcharge 照记手续费收入、不退，转入余额的只有 实收 − surcharge（用户 2026-10-16 改口「手续费不退」）。
    - 实际锁序：订单行 → 预留 → 券 → settle：平台科目（挂账分录）→ 付款意图（标成功）→ 平台挂账与用户余额（转入）→ 余额冻结行 → 用户冻结与余额（释放冻结）→ 其余在途意图 → 订单状态。账本每笔交易内按科目 id 升序锁；科目 id 是 uuidv7，晚建的渠道现金科目可能排在用户科目之后，与别的路径交叉时有小概率 40P01，PG 回滚整笔、渠道重推即可，不另做补偿。
    - 订单已不是待付（与取消、超时并发）时只调 settle，`orderStatus` 传当前状态记进挂账案，不再动预留、券与冻结。转入余额的审计与账本 actor 固定为系统（payment `systemActorCtx`）。
    - 不开通、不计佣（不走 `postSettlement` / `OnOrderPaid`）、不发 `order.paid`；发 `order.cancelled`（reason `plan_archived`）。线下标记已支付遇到归档套餐由 payment 回 409「套餐已归档，不能开通」。
    - 下架后不让再发起付款：`Pay` 锁单后查订单行的节点商品，已下架回 `ErrPlanRetired`（409 `order_lapsed`，「套餐已停售，不能再付款，可以取消这张订单」，`fields.reason = plan_archived`；用 `order_lapsed` 而不是普通 `conflict`，门户对普通 409 会刷新订单、仍待付就报「被新的发起取代」盖掉原文）。已建好的在途意图照旧能付，付了走上面的结算路径。门户订单详情带 `surcharge_kept`（归档转余额时扣下不退的手续费，经 payment `OrderHistory` 成功意图合计），据此写「付的钱已转入钱包余额」或「应付金额已转入钱包余额（支付手续费不退）」。用例在 `archived_pay_pg_test.go`、`archived_more_pg_test.go`。
  - 充值单结算记 `KindBalanceTopup`；其他订单走 `PostOrderPaid` 扣减余额冻结。
  - 用户手续费（surcharge，00042）：payment 交来的 `SettleInput.Amount` 已扣掉 surcharge、等于订单应付，订单核对与佣金基数都不含它；`SettleInput.Surcharge` 由 `postSettlement` 原样传给账本（`OrderPaid.Surcharge`、充值同理），在同一笔交易里单独贷记 `platform_revenue / payment_surcharge`（`ledgersvc.RefSurcharge`），不新增交易类型。订单总额与应付不变。用例在 `settle_surcharge_pg_test.go`（充值单余额只加应付、新购单佣金钩子拿到的金额不含手续费、只付应付被拒）。
- 给门户看的原话（409 / 422 原样显示）用门户叫法「套餐 / 一份 / 本期 / 链接」，不写「订阅、周期、续回、剩余价值、抵扣、降级」（禁用词表以 `panel/frontend/tests/mock-portal-wording.test.ts` 为准，后端原话没有自动守卫，改文案时自己对照；只给后台看的原话不受限）。门户假后端抄了其中几句（`dev/mock/portal/`），改一处同步另一处。
- 订单模型与金额约束（钱 R1–R6）：
  - 种类七种（`KindNew`、`KindRenewal`、`KindUpgrade`、`KindStack`、`KindTopup`、`KindTrafficReset`、`KindBoost`；节点购买 `KindNode` 见下面「独立节点购买」）；`KindStack` 是一次性套餐再买同一个叠加到原订阅（履约调 `subs.Stack`：总流量加上、天数顺延、版本切到下单时的当前版本）；状态五种（`StatusPending`、`StatusPaid`、`StatusFulfilled`、`StatusCancelled`、`StatusExpired`）。`KindUpgrade` 覆盖升级与降级。
  - 库里恒等式 `total = greatest(subtotal − discount − proration_credit, 0) − waived`；`OrderTotal` 只算前半段，`waived` 由调用方另减。`proration_credit` 仅 upgrade 单非零。
  - 券只按套餐限定（`promosvc.Target{UserID, PlanID, Subtotal}`）；新购、续费、叠加、换套餐给套餐 id；充值与流量重置不用券。
  - 续费只许订阅套餐（catalog `UseRenewal` 拒一次性与关了续费的）；续费单的订单行记套餐当前版本，提前续费由配额滚动在新周期开始时切过去，过期恢复当场切。
  - 换套餐剩余价值（`proration.go`，可以跨类型）：原订阅是订阅套餐 `= 本周期付费合计 × 剩余比例`（付费天数先用、赠天最后用；11-14 起也看流量，用户定「按照流量计算天数也是一起都是剩余价值体系」：剩余付费时间里落在流量主行〔cycle 行，没有时取按月重置的本月 month 行〕那一段按天数与流量取小，后面没开始的月份照时间算，主行窗口取 min(主行起止, 付费总时长)；上限不含送的与加油包、已用量全记在上限上；不限流量只看时间；分销销毁退款、礼品卡换掉、后台开单预览都走这一处）；是一次性套餐 `= 本周期付费合计（含叠加单）× min(剩余付费天数比, 剩余付费流量比)`：天数与流量都只算付费单买下的（天数 = 各付费单价格有效天数之和，流量 = 各付费单订单行快照的 total 流量之和），礼品卡叠加送的天数最后用、送的流量不进上限、已用量全记在付费上；付费买下永久的天数比按 1，送成永久的仍按付费天数；不限流量的流量比按 1。向零截断到分，比值交叉相乘。
  - 迁入订阅（本周期最近一条开通事件的 payload 带 `import`，没有订单、价格快照 0 元；迁入工具 2026-11-13 已删、存量还在，用例照这个样子造：0 元 `Provision` 后补一条带 `import` 的开通事件，事件表只追加；2026-11-11 用户选「按月价估」）：只限订阅套餐，`loadBases` 在本周期没有付费订单时调 `subs.ImportedPeriodsBySubscriptions` 判断，再用 `catalog.MonthlyPrices` 取套餐在售月价，`basisOf` 把整个本周期按付费算：`PaidSpan = min(周期长, 365 天)`，`Value = 月价 × PaidSpan / 30 天`（向下取到分），所以剩余价值 = 月价 × 剩余付费时间 / 30 天，抵不完的照常退进余额；超出 365 天的部分当赠送最后用、不折钱（有到期日在百年后的迁入订阅，不设上限会退出几万元）。月价是现价、不是旧站实付，只是估价；套餐没有按月价、一次性套餐、迁入后续过费或换过档（周期已重起、有订单）的不走这条，仍按订单算。用例 `service/change_imported_pg_test.go`。
  - 余额抵扣 `PlanBalance`；换套餐零头免除 `WaiveSmallDue`（仅 upgrade 单，上限 99 分，单独记 `waived_amount`，不并入券折扣）。
- 换套餐与购买落点：
  - 同一订阅同时只许一张未完结的续费、叠加或变更单（库约束 `orders_one_open_subscription_change` 覆盖 renewal、upgrade、stack，建单先拦截回 409 `ErrOpenChange`）。
  - 新购同一个套餐、已有一份没停用的（没选「新开一份」）：一次性回 `ErrSamePlanUseStack`，订阅回 `ErrSamePlanUseRenewal`。门户落点 `GET /me/checkout/landings?plan_id=`（`Landings`）列出：新开（到了每人份数上限时带 `disabled_reason`，见上面「每人份数上限」）；同款一次性 → 叠加、同款订阅 → 续费；别的套餐（允许换）→ 换掉；挂着未完结续费、叠加或变更单的那份不列。
  - 流量重置单（xb-order #32，`service/reset_order.go`）：只在生效中、有限额流量配额、套餐配了重置价（`Plan.ResetPrice`）的订阅上卖；报价 `action=reset` 不卖时回空数组。
    次数上限 `Plan.ResetLimit`（nil 不限）：`subs.ResetsUsed`（订阅套餐数本周期、一次性数有效期内的付费重置）达到上限时报价与建单都回 409 `reset_limit_reached`（`ErrResetLimitReached`「本期的流量重置次数已用完」，一次性 `ErrResetLimitReachedOneTime`「有效期内的流量重置次数已用完」）。
    跨周期判断的依据行 `resetBasis`：限额流量配额里周期最长的一行（没有周期末最长，其余按 `period_end − period_start`），卖（`loadResetOffer`）与收（`resetPayable`）共用；同时有日限额与周期限额时日行滚动不影响（10-14 增量审查定）。履约照旧清全部流量配额行。
    配额滚动任务约 10 分钟一次，新一期起点写边界值而不是滚动时刻，所以设边界为 T：依据行这一期已结束还没滚（`periodEnded`：`period_end <= now`）时不卖，报价与建单都回 409 `ErrResetPeriodSwitching`（报价不回空数组，门户重置入口照原话提示稍后再来）；付款落在这段间隙的进挂账；建单在 T 前、付款在滚动后的，由依据行 `period_start` 晚于建单时刻挡住进挂账。
    订单行是第三种形状：套餐与订阅当时的版本，没有价格档与周期，名字「流量重置 · <套餐名>」。同一订阅同时只许一张未完结的重置单（`orders_one_open_traffic_reset`；建单与报价先查回 `order_pending`，撞索引回 `errOpenReset`）。
    永远按原价收（用户 10-14 定）：不收券。`place` 对重置单带券码直接回 rejection `promosvc.ErrCouponNotForReset`（不调 Evaluate），报价带券码落 `coupon_error`、`discount` 为 0；库约束 `orders_traffic_reset_no_discount`（重置单 `discount_amount = 0` 且 `coupon_id` 为空）兜底。可用余额：余额全额抵扣时应付为 0，照样走 `settleZeroPay` 当场履约（这条路不是只为折扣存在，保留）。
    履约调 `subs.ResetTraffic`（原因 `subsvc.ResetOrder`，备注订单号，`At` 传结算时刻，与 `resetPayable` 判生效用同一个 now；写重置日志、通知节点名单）。佣金照现有口径（非充值、总额 > 0 的收款单计佣），基数即原价。
    插件事件：发 `order.created`、应付为 0（余额全额）的单发 `order.paid`，不发 `subscription.provisioned`（重置不改到期；叠加单顺延到期，按续期发 `subscription.provisioned`）。付款后给管理员群组发收款提醒、不给用户发支付成功通知（见 module-notify）。
  - 后台开单落点由人选（`planPlacements` / `candidatesFrom` 最多 50 份，生效中优先、新的优先）：同款订阅套餐是续费、同款一次性是叠加（`PlacementStack`），换掉生效中的永不自动默认。
  - 人工开单（`CreateManualOrder`）：原因必填 5–500 字，审计 `order.manual_created`；结算方式收 `grant`（赠送履约）、`pending`、`offline`（同一事务调 `RecordOffline`），不接受 `balance`。
    `pending` 开单后在同一事务里调 `PendingNotifier.ManualPendingCreated`（`service/manual_notify.go`，app 适配到 notify 的 `NotifyOrderPending`，模板 `order.pending_created`：订单号、应付、付款期限、订单页链接），返回错误时开单一起回滚；`grant`、`offline` 不通知（用户 10-21 定）。`PendingNotifier` 在 `MissingPorts` 里。
- 账本与佣金：
  - 后台余额流水（只读，用户 10-21 定）：`GET v1/users/:id/balance-entries`（ledger handler，只要 RequireAuth；`pagination.Parse` 缺省 20、上限 100），响应 `{ entries: [{ id, kind, delta, balance_after, memo, order_id|null, at }], total }`，金额整数分。与门户钱包 `GET v1/me/balance`（`repo.History`）是同一个科目（`user_balance`）的同一批分录、同一顺序：都按分录 id 倒序。为什么按 id 不按 created_at：分录 id 是插入时库里生成的 uuidv7，而插入一定在拿到科目行锁之后（`post`：`lockAccounts` → `SetBalances` → `InsertTransaction`），同一科目的 id 顺序就是真实记账顺序；created_at 是事务开始时刻，早开事务、晚拿锁的那笔会排到前面，算出没出现过、甚至为负的变动后余额（PG 用例 `TestUserBalanceEntriesEarlyTxLateLock` 造了这种情形）。按 id 排，每行变动后余额都是科目真实出现过的值、不会为负（用户科目有非负约束），最新一行等于科目余额；前提是系统时钟不往回跳。时间列 `at` 仍是交易的 `occurred_at`（事务开始时刻），极少数并发的行会出现上面那行的时间比下面早，跨秒（门户按分钟显示时跨分钟）才看得出来，属预期，不改。变动后余额：`repo.BalanceEntries` 只在 `ledger_entries` 上用窗口函数算开户以来到这条为止的贷方、借方合计与总数（SQL 只聚合），分页后只给当前页连交易表；service `runningBalance` 相减。代价是每次把这个用户该科目的全部分录排一遍（过滤走 `ledger_entries_account_idx`，排序不走索引），History 同样，后台只读、单人量级可以接受。`order_id` 只在交易来源是订单（`SourceOrder`）时给。只读 ledger 自己的表，不补用户邮箱、订单号（前端从用户详情取）。改记账写路径时守住「先锁科目、再插分录、分录 id 用库默认 uuidv7」，否则这两个读接口的顺序与变动后余额都会错。
  - 账本科目按 id 升序加锁（见上面「科目怎么加锁」）。`Post` 拒收专用 kind（`KindBalanceHold`, `KindBalanceRelease`, `KindOrderPaid`, `KindBalanceAdjusted` 须调专用方法）。
  - 后台提现列表 `GET v1/withdrawals?status=`：逗号分隔多个状态取并集（与订单、工单列表的多状态筛选同写法，handler 拆、service 的 `withdrawalStatusFilter` 校验去重），任一不是 requested / approved / rejected / paid 整体 422 `status`；不带为全部，最多 200 笔。后台「处理中」= requested,approved，「已完成」= paid,rejected。
  - 后台 `GET v1/users/:id/commission`（`handler/user_view.go`，登录即可、不要重认证、不挂幂等；用户详情「邀请与佣金」页签用）：调同一个 `MyCommission`、同一份响应，只是用户取路径里的 id；所以第 1 级来源邮箱仍打码、第 2、3 级为空，汇总的可提现是唯一口径。不另开后台专用读法，免得两处口径漂移。
  - 门户 `GET v1/me/commission`（`MyCommission`）：条目带 `under_review`（`status = pending AND review_required`，门户写「审核中」）；提现带 `tx_hash`，只有 USDT 方式（`IsUSDTMethod`）且 `paid` 时取 `payout_reference`，其余空串——非 USDT 的流水号是内部对账用，不给用户看。
  - 可用佣金唯一口径：`available = Available - InFlight - Paid - TransferTotal - ForfeitTotal`（`ForfeitTotal` 是注销时作废的可提现佣金，`commission_forfeitures`）。提现申请 `RequestWithdrawal` 与转余额都先 `LockUser`。提现申请与审批只改状态，打款 `MarkWithdrawalPaid` 才记账。
  - 多级分销（后台开关 `commission.distribution_enabled`，缺省关）：先按直接邀请人的比例（含单独设置）算这一单的佣金总额，再按 l1/l2/l3 份额逐级截断到分（`LevelAmount`，库约束 `commission_entries_formula` 同式）；关着时只有第一级、份额 100。上溯 `beneficiaries` 防环、最多 3 级，份额 0 的级、不拿佣金的人（`notEarning`：账号已注销，或被单独设置排除即单独比例 0）都跳过但继续往上，跳过的人仍占他那一级。已注销读 identity 的无锁读 `AccountDeleted`（`Referrals` 端口），不用加共享锁的 `IsDeleted`：计提在结算事务里，那时已持有券与平台收入的行锁，再等邀请人的用户行会与注销（锁用户行后释放他的待付单、碰同一批券）互等；竞态只会让注销提交那一刻的一单仍记给他。读设置时三级合计超过 100 按内部错误（`decodeCommissionDistribution`）。每级一条条目（`UNIQUE (order_id, level)`），各自冻结、同源复核（受益人对购买人）、作废。
  - 单独佣金设置 `commission_user_overrides`（属 commission）：NULL 跟全局；比例 0 = 这个人不拿佣金，不论他在第几级（用户 10-14 定，`excludedByOverride`）。整单佣金总额按直接邀请人的单独设置算（`orderTerms` → `termsFor`）；直接邀请人不拿佣金（已注销或被排除）时他的单独设置整条不作数、按全局算，再跳过他只给上级分。只影响以后的订单。后台按邮箱找人走 identity 的精确查找 `FindByEmail`（`Referrals` 端口），不用包含匹配。写操作审计 `commission.override_set` / `commission.override_removed`。
  - 提现开关 `commission.withdraw_enabled`（缺省开）与方式白名单 `commission.withdraw_methods`（缺省 alipay，目录见 `settingssvc.WithdrawMethodCatalog`）。关着时（用户 10-14 定，10-16 只剩人民币后即全关）：
    - `RequestWithdrawal` 直接回 `ErrWithdrawDisabled`；白名单照旧管着，开关两种状态都至少要留一种方式（settings 校验回 422 `withdraw_methods`）。读设置时三级合计只在开着多级时查。汇总带 `withdraw_enabled`，门户据此决定显不显示提现。
    - `settleOne` 解冻时只挂 `commission_entries.auto_transfer_due`（不拿用户锁、不碰余额）；`SettleDue` 解冻完再由 `autoTransferDue` 逐条在单独的事务里转（`autoTransferOne`，锁序见上），转失败标记留着、下一轮重试；提现已重新打开时只清标记不转（用户自己提现或转余额）。转的金额取这条佣金与当前可用佣金里小的那个，可用为 0（用户自己转走了）只清标记；`commission_transfers.entry_id` 唯一兜底，审计 `commission.auto_transferred_to_balance`。
    - 关闭前已经解冻的佣金不挂标记、不自动转，由用户自己点「全部转入余额」（门户提示写明）。
  - 注销作废（用户 10-14 定：账号注销时名下未打款的佣金作废、申请中的提现驳回；有已批准未打款的提现时不许注销），identity 的 `DeleteUser` 经 `CommissionVoider` 端口在同一事务里调 `VoidForDeletedUser`（app 的 `commissionVoidAdapter` 适配）：
    - 有已批准待打款（`approved`）的提现就整笔拒绝注销（`ErrApprovedWithdrawalPending`，用户 10-14 定：管理员可能已线下打款）；申请中（`requested`）的驳回，`reject_reason = account_deleted`，复核人记执行注销的管理员；提现只改状态不记账，驳回后钱回到可提现。
    - 他作为受益人的 `pending` 条目（待复核与否）逐条作废：`commission_voided` 冲回计提（借 待结 / 贷 平台收入 main，来源是条目、按来源唯一），`status = voided`、`void_reason = account_deleted`，复核人记执行注销的管理员。
    - 清掉他条目上的 `auto_transfer_due`。
    - 按唯一口径算剩下的可用佣金（已含驳回退回的），为正就记 `commission_voided`（借 可提现 / 贷 平台收入 main，来源 `commission_forfeiture`），写 `commission_forfeitures`（只追加，每人最多一行，`commission_forfeitures_user_key`）。可提现是池、不按条目扣，说不清哪条被提走了多少，所以这部分不改条目状态（已解冻的条目仍是 `available`），口径减去作废合计。
    - 已知窗口（10-14 审查，概率很低，暂不处理）：冻结期为 0 天时，解冻任务若恰在注销提交前几毫秒把并发计提的新条目解冻，这笔会进已注销账号的可提现。之后出钱入口都 409、钱出不去，而 `UNIQUE (user_id)` 挡住补作废；真遇到要人工处理，改法是放宽这条唯一约束、允许补一行。
    - 已打款的提现、已转余额的钱不动；做完后他的待结、可提现佣金科目都为 0；再调一次全 0。科目余额不够冲回时回 409 让管理员先核对账本，不跳过。
    - 之后不再出钱：转余额、提现申请、自动转余额（`autoTransferOne`）、后台批准提现、标记已打款、通过待复核条目都回 409 `ErrAccountDeleted`「账号已注销」（无锁的 `AccountDeleted`，各自已锁住用户咨询锁、提现行或条目行再读，注销的作废一定排在它们提交之后）；后台驳回提现、作废条目照常。
    - 注销提交那一刻才由并发结算计提、没赶上作废的条目：`settleOne` 解冻时读到受益人已注销，不解冻、转人工复核（原因「受益人账号已注销，请作废这条佣金」），由后台作废（作废要记复核人，解冻任务里没有）。
  - 收款账号按方式校验（`ValidatePayoutAccount`：TRC20 base58check、ERC20/BEP20 EIP-55），仍用 Sealer 密封；USDT 打款的流水号是交易哈希（`ValidatePaidUSDT`），实付 USDT 数量只记录，面板不发起任何链上转账。旧申请的方式是 `other`，只显示、不可选。
- 流量加油包单（2026-11-08，用户定：本期末作废、每套餐自带档位、只订阅套餐、不收券、不限次数、佣金同其他订单；`service/boost_order.go`、`repo/boost.go`、迁移 00119，`KindBoost = "boost"`）：用户在流量不够时按套餐档位（catalog `plan_boosts`）买一份，付款后立即加到这一份本期的 `bonus_value`（`subs.GrantBonus`，来源 `BonusBoost`，备注订单号；与礼品卡、后台加流量同一列，周期滚动时清零）。
  - 报价 `action=boost`（`subscription_id` 必填，`boost_bytes` 可选只报一档）每档一条，`boost_bytes` 在报价行上；一次性套餐、没配档位、不限流量报价回空数组；本期刚结束正在换期回 409 `ErrResetPeriodSwitching`（与重置同依据行 `resetBasis`）。建单 `POST v1/me/subscriptions/:id/boost`（`boost_bytes` 选档，结账部分同重置单）。订单行：套餐与订阅当时的版本，无价格档与周期，`boost_bytes` 快照流量，名字「流量加油包 · <套餐名>」。
  - 永远按原价：带券码 `place` 回 `errCouponNotForBoost`，报价落 `coupon_error`，库约束 `orders_boost_no_discount`；同一份同时只许一张未完结的加油包单（`orders_one_open_boost`，建单与报价先查回 `order_pending`，撞索引回 `errOpenBoost`）；锁序同重置单（订单 → 订阅 → 预留 → 科目）。
  - 结算 `boostPayable`：订阅不在生效中、套餐不同于订单行、没有限额流量配额、依据行这一期已结束 → `CaseIneligibleSubscription` 挂账；套餐版本不同不影响。履约 `fulfilBoost` 读订单行的 `boost_bytes`。
  - 通知：只给管理员写收款提醒（套餐一栏前缀「流量加油包 · 」），不给用户发「套餐已开通」（`notify/service/scan_paid.go` 的 `adminOnlyKind`）。插件事件 `order.created` / 零应付 `order.paid` 照新购、叠加、重置发。
  - 报表：`salesOrderCond` 把 `boost` 并进销售口径（new / renewal / upgrade / boost），仪表盘「收入构成」里加油包单列一类，套餐拆分也按订单行套餐计入；叠加、流量重置原来就不在内。用户端入口见 screens-portal-subs.md / screens-portal-payment.md。用例：`TestBoostPaidAddsBonus` 末尾核对 `SalesBreakdown`。
- 门户用户取消前先向渠道查一次单（`checkPaidBeforeCancel`，`service/cancel.go`，用户 2026-11-10 定，起因：付款页还开着时付款与点取消撞车）：待付单取消的事务之前、事务外调 `payments.Query`（6 秒时限）；渠道已收款就按回调同一条路径补记入账，随后的取消事务看到已支付回 409「订单已支付，不能取消」；没发起过支付、渠道不支持查单、查询失败或超时都不拦取消。后台取消不查。
- 迟到款自动重买（`service/late_repurchase.go` 的 `RepurchaseLate`，用户 2026-11-10 定，payment 在保存点里调，见 module-payment.md）：原单是门户新购或续费（不是人工单）、用户取消（`user_cancelled`）或超时关单、关单不超过 `LateRepurchaseWindow`（1 分钟，按订单模块时钟）、到账金额 = 原单应付、没有免零头与抵扣；原单建单之后本人没再下同套餐新购 / 同一份的续费、变更、叠加（`repo.OrderedSince`，待付、已付、已开通都算，按库里的 `created_at` 比）。新单走门户同一条建单路径（新购：`catalog.Offer` → 价格不变 → 副本名照抄 → 待付新购冲突；续费：`subs.Lock` → `placeRenewal`），券照原单的券码重新套，`Expect` 要求总额、余额付款都等于原单总额、应付 0，任一不符 `ErrQuoteChanged`；不拦「同款应续费」。业务拒绝（非 internal 的 `*errs.Error`）回 Skipped，内部错误原样返回；建好后再核一遍（已开通、小计、券、折扣、总额、余额付清），审计 `order.late_repurchased`（新单为资源，带原单号）。操作者是系统；余额全额付不走 `PaidHook`，所以不计佣（与用户自己用余额买同口径）。
- 后台取消（`Cancel` 带 `Admin: true`，`service/cancel.go`）：`expected_state_version` 必填；原因 2026-11-10 起选填（`checkReason` 只拦 >500 字与 NUL，422 `fields.reason`「原因最多 500 个字」），没填记原因码 `ReasonAdminCancelled`（`admin_cancelled`，后台显示「管理员取消」、用户端「已由管理员取消」），填了原样存并显示给用户。人工开单的原因仍必填 5–500 字（`manualReasonMinRunes`，对账依据）。守卫 `release_pg_test.go` 的 `TestCancelByAdmin`。
- 后台订单读视图（`service/reads.go` 的 `enrich` / `adminView`）：一页订单的订单行、支付摘要、邮箱各一条批量查询，不逐单查。列表行与详情的 `method` 是成功那笔收款的支付方式（取自 payment 的 `OrderSummaries`，原样给 alipay / wxpay / offline…，没有收款为 null，中文名由前端翻）；`GET /orders/:id/payments` 的意图也带 `method`（空串给 null）。
- 优惠券（promo）：
  - 流量重置单不收券（用户 10-14 定）：rejection `ErrCouponNotForReset`「流量重置不能使用优惠码」由 order 对重置单直接回，promo 的 `apply` 不认订单种类。
  - 门户的券试算接口 `POST /coupons/preview` 10-21 删掉（门户金额全走 `v1/me/checkout/quote`）；promo 的 `CatalogReader` 只剩 `MissingPlans`。
- 数据巡检的只读检查（report:integrity 每 30 分钟调，规则见 `module-report-audit.md`「数据巡检」）：SQL 在各自的 `repo/integrity.go`，service 包一层 `integrity.FromRows`，返回违例数 + 至多 5 个样例 id（新的在前）。
  - ledger（`service/integrity.go`）：`CheckDrift`（科目余额缓存 ≠ 全部分录合计，全表按科目聚合一遍；后台概览的 `ledger_drift_accounts` 也取它）、`CheckHolds`（`user_balance_hold` 科目余额 ≠ 该用户 `held` 冻结行合计，样例是用户 id）。
  - order：`CheckPaidUnfulfilled`（提交后还停在 `paid`）、`CheckReservations`（held 预留挂在非待付单上，或待付单的预留不是 held）、`UnsettledAmong`（给 payment / commission 那两项核订单状态，数组以文本字面量传）。
  - commission：`EntriesSince`（近窗口没作废的条目 → 订单；作废是运维手册里这项的修法，作废后不再算）。
  - 改结算、预留、冻结、计提的写路径时，对照这几项看会不会造出合法的中间态被误报；`repo/integrity.go` 的条件改了，同步运维手册 `panel/deploy/RUNBOOK.md` 第 16 章对应小节的确认 SQL。
- 后台订单列表筛选与排序（2026-11-03）：`GET v1/orders` 在 `q / status / user_id / from / to` 之外多收 `kind`（逗号分隔，只认库里 6 种，`FilterKinds`，不认的回 400 `ErrUnknownKind`）、`sort`（`created` 缺省 / `amount`，其余回 400 `ErrUnknownSort`）与 `dir`（`asc`，缺省降序）；排序表达式只由白名单拼（`repo/list.go` 的 `listOrderBy`，金额排序以创建时间、id 兜底让翻页稳定）。门户列表不收这三项。按金额排序没有索引，订单表是百万行以内的量级，不为它加迁移。

## 迁入的旧站历史订单（V-79，2026-11-05，迁移 00098）
- 七七云（Xboard）的历史订单进只读表 `legacy_orders`（order 模块属主，`model.LegacyOrder`、`repo/legacy.go`、`service/legacy.go`、`handler/legacy.go`），**不进 `orders`**：旧单没有价格档、预留、支付记录和账本交易，硬塞会违反约束、让数据巡检报警、把迁移前收入灌进收入曲线。不进账本、不进巡检、不计佣；`commission_amount` / `referrer_user_id` 只是留档（这一单当时给邀请人的佣金）。
- 状态 `completed` / `cancelled` / `offset`（Xboard 2/3/4：已取消、已完成、已折抵），种类 `new` / `renewal` / `upgrade` / `reset_traffic`（Xboard type 1–4）；(来源, 订单 id) 与 (来源, 订单号) 各自唯一，重跑跳过。
- 读口：门户 `GET v1/legacy-orders`（本人，响应不带用户信息，不收 q、不认 user_id）、后台 `GET v1/legacy-orders`（`q` 搜订单号或邮箱，带 `user_id` / `user_email`；2026-11-11 起可选查询参数 `user_id` 按用户筛，走 `legacy_orders_user_idx`，给用户详情「历史订单」页签用，不是合法 uuid 时与订单列表同样回 422 `fields.user_id`「格式不正确」）；金额整数分。响应里没有支付凭证类字段：`trade_no` 是旧站自己的订单号（不是渠道流水号，门户也原样显示、后台按它搜），`payment_name` 是支付方式名。守卫 `handler/legacy_test.go` 的 `TestAdminLegacyOrdersByUser`、`service/legacy_pg_test.go`。
- 报表接入：仪表盘销售拆分 `SalesBreakdown` 把 `legacy_orders` 并进去（口径同 `salesOrderCond`：已完成或已折抵、新购/续费/升级、按 `paid_at`；套餐按名字归并）；到期前瞻在订阅没有面板付费订单时用 `LegacyLastPaidByUser`（所有者最近一笔新购或续费）估续费额。
- 写入历史订单的 `ImportLegacyOrders` 与迁入命令 `import-xboard-history` 在 2026-11-13 删除（批 4.9）；表与上面的读口不变，用例直接写表造数据。

## 迁入账号的期初可提现佣金（V-79，2026-11-05，迁移 00099；用户定「余额和邀请佣金分开，佣金可提现」）
- 旧站佣金没有面板订单，造不出合法的 `commission_entries`（条目必须挂订单与计提流水）。所以另有只追加表 `commission_openings`（commission 模块属主，每人每个来源最多一行，`id` 即账本交易来源 id），账本新增交易类型 `commission_opening`（借 用户余额 / 贷 可提现佣金，同来源只记一笔，进 `ledger_transactions_source_once_key`）。
- 唯一的可用佣金口径多一项：`available = 已解冻 + 期初佣金 − 在途提现 − 已打款 − 已转余额 − 注销作废`（`availableFrom`）；门户汇总的 `TotalEarned` 也加上它。提现、转余额、注销作废都读这个口径，期初佣金与普通可提现佣金同池、不区分。
- 写入口 `ImportOpening` 与迁入命令 `import-xboard-commission` 在 2026-11-13 删除（批 4.9，七七云迁入不再重跑）；表、账本交易类型 `commission_opening`、上面的可用口径与审计标签 `commission.opening_imported` 照旧留着读存量。
- 门户佣金记录列表（entries）看不到期初佣金，只在「可提现」金额里体现。

## 独立节点购买（`KindNode`；商品属 catalog，授权属 subscription，2026-11-12 4.2b 起在这里拼）
- `service/node_shop.go`：门户商品列表 `NodeShop`（`GET v1/me/node-shop`，只挂登录、不挂下单开关；每项带 `bind_targets`〔新买可选的那几份，到期晚的在前〕与 `bound_subscription_id`，不回节点名）、取价 `nodePurchaseOffer`（先经 catalog `NodeProductOffer` 核商品与价格档能卖，再判资格与持有）、报价 `nodeProductOffers`。资格只认买家生效中的订阅套餐（一次性不算，用户 11-11 定）：挂了套餐的商品要正好是那个套餐，没挂套餐的旧商品要有任意一个（`shopEligible`）；持有长期有效的授权回 409，持有到期的是续费（看续费开关），否则看新购开关。
- `node_order.go`：下单（落点由 subscription 的 `NodeBindTarget` 定，续费沿用原来那份）、履约 `fulfilNode`（catalog `NodeProduct` 取节点 → subscription `ApplyNodePurchase`）；`archived.go` 付款时经 catalog `NodeProductArchived` 判下架。
- 守卫：`node_order_pg_test.go`（`TestNodeOrderLifecyclePG`、`TestNodeShopNeedsTimedPlanPG`）、`handler/node_shop_test.go`。

## 分销单（批 9，2026-11-13，迁移 00149，`service/reseller.go`）
- `orders.channel`：`retail`（缺省）/ `reseller`；CHECK `orders_reseller_shape`：分销单只能是新购或续费、不带券、`discount_amount = 0`、`proration_credit_amount = 0`。`place` 是唯一建单处，`Channel` 一律显式写。
- 单价 = 零售价 × (1 − 折扣万分比)，`resellerPrice` 向零截断到分、只截一次；记在订单行单价与订阅价格快照上（剩余价值按实付算，不另写口径）。折扣与每日上限由 reseller 模块读 settings 后传入。
- `draft.Reseller`：不过 `purchaseGate`（门户购买限制）、不收券、`balanceFor` 自动用余额付满整单，应付仍为正就整单 `ErrResellerBalance`（409）；应付为 0 走 `settleZeroPay`，不调 `PaidHook`（不计佣）；`PaidForNotify` 只取 `channel = 'retail'`（不给分销商发几百封「已开通」，也不给管理员发收款提醒）。
- `OpenResellerBatch`：一批一事务；先拿 `order:reseller_opens:<用户>` 咨询锁、数今天（站点时区零点起，调用方传）建过的分销新购单（`orders_reseller_user_created_idx`），超上限 409；余额先整批核一遍；逐份建单、扣款、开通（待激活分销订阅）；一批一条审计 `order.reseller_opened`。`RenewResellerBatch`：按订阅 id 升序 `subs.LockReseller` 再 `placeRenewal`（`renewalDraft.Reseller` 打折），审计 `order.reseller_renewed`。任一份失败整批回滚。
- `DestroyReseller`：锁序 订阅 → 平台收入与用户余额。挂着未完结的续费单回 `ErrOpenChange`；待激活退本周期付费合计（`basis.Value`，原数），已激活按 `prorationCredit`；先 `subs.ResellerDestroy` 再记 `reseller_refund`（借 平台收入 main / 贷 用户余额，来源 `subscription`，`OnePerSource`，进 `ledger_transactions_source_once_key`）；审计 `order.reseller_refunded`。
- 守卫 `service/reseller_pg_test.go`；11-13 变异 9 条里 7 条红，存活两条是第二道防线（批量余额预检之后 place 还会拒；只退一次另有订阅已停用与库唯一索引兜底）。
