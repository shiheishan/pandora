---
paths:
  - "panel/internal/module/order/service/limits*"
  - "panel/internal/module/order/service/landings*"
  - "panel/internal/module/order/repo/limits*"
---

# 订单模块：购买限制

- 锁序里的位置见 `module-order.md`「锁序」。
  - 购买限制（settings 的 `purchase` 组，`PurchaseLimits` 端口，`UsePurchaseLimits` 注入，每次现查；`service/limits.go`、`repo/limits.go`）：只管门户建单（`draft.Manual == nil`），后台人工开单与礼品卡兑换不受限。两项都为 0（缺省）时只多读一次设置、不拿锁不计数；任一开着时 `place` 开头（`now` 之后、锁券之前）拿本人的建单咨询锁 `order:purchases:<用户 id>`（`LockUserPurchases`，只有 place 拿它，与结算、取消不交叉；放在锁券之后会与同券的新购 + 续费并发互等）。
    - 每人同时未支付订单上限：本单算好应付、插单之前（计数不含本单，所以 `>=`），仍要付钱（`bal.Payable` 为正）才查；全额余额、0 元的单不查。数 `pending_payment` 且 `expires_at > now` 的单（`PendingCounts.All`）：过了付款期限的单用户已付不了，不该再占他的下单名额，`>=` 上限回 409「你还有 N 笔订单没付款…」。
    - 每人份数上限（`purchase.max_subscriptions`）：建单只在 `KindNew` 查（与应付金额无关，0 元、全额余额的新购照样查；续费、叠加、换套餐、流量重置不查）。计数只在 `subscriptionCap` 一处（`service/limits.go`）= 手里的份（subscription 的 `HeldCountsByUser`：生效的加过期但还能续费的，即续费窗口没关、`StateAt` 不为 `StateEnded`；用户 10-20 定「能续回的也算一份」，否则先新开、再续回旧的就能绕过）+ 本人全部待付新购单（`PendingCounts.New`，**不看** `expires_at`：过了期限、超时任务还没扫到的单，渠道迟到回调照样会结算出一份，偏严算进去，扫掉后自然放开；与未支付上限口径不同就是为这个）。`>=` 上限回 409 `subscription_limit_reached`（`errTooManySubscriptions`：「每人最多 N 份套餐（过期不到 30 天、还能续费的也算），你已经有 M 份[（含 K 张没付款的新买订单）]。可以给已有的一份续费或换套餐[，或先付掉、取消没付款的订单]」；独立码，不用普通 `conflict`）。先数订单再数订阅：并发结算把待付新购单改成已付并开出订阅，READ COMMITTED 下这样最多多算一份（偏严），反过来会少算一份钻过上限。
    - 读路径提前判（报告 2.2-3）：落点 `Landings` 与报价 `action=new`（`quoteNewLines`，排在同款与待付新购单两项检查之后）经 `subscriptionCapRefusal` 调同一个 `subscriptionCap`，不拿建单咨询锁；落点里新开那项照样列出、带 `DisabledReason`（JSON `disabled_reason`，可选时缺席），报价回同一个 409。没装配购买限制或上限为 0 时只读一次设置、不查表。建单仍在 `purchaseGate` 持锁后再判兜底。
    - 用例：`service/limits_pg_test.go`、`limits_more_pg_test.go`、`limits_held_pg_test.go`、`limits_read_pg_test.go`（落点与报价的读路径）（`TestPurchaseLimit*`；并发 `TestPurchaseLimitUnpaidConcurrent`、`TestPurchaseLimitSubscriptionsConcurrent`）。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
