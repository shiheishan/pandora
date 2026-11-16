---
paths:
  - "panel/internal/module/order/service/manual*"
  - "panel/internal/module/order/service/placement*"
  - "panel/internal/module/order/service/cancel*"
  - "panel/internal/module/order/service/late_repurchase*"
  - "panel/internal/module/order/service/reads*"
  - "panel/internal/module/order/repo/list*"
  - "panel/internal/module/order/handler/admin*"
  - "panel/internal/module/order/handler/manual*"
---

# 订单模块：人工开单、取消、迟到款重买、后台读视图

  - 后台开单落点由人选（`planPlacements` / `candidatesFrom` 最多 50 份，生效中优先、新的优先）：同款订阅套餐是续费、同款一次性是叠加（`PlacementStack`），换掉生效中的永不自动默认。
  - 人工开单（`CreateManualOrder`）：原因必填 5–500 字，审计 `order.manual_created`；结算方式收 `grant`（赠送履约）、`pending`、`offline`（同一事务调 `RecordOffline`），不接受 `balance`。
    `pending` 开单后在同一事务里调 `PendingNotifier.ManualPendingCreated`（`service/manual_notify.go`，app 适配到 notify 的 `NotifyOrderPending`，模板 `order.pending_created`：订单号、应付、付款期限、订单页链接），返回错误时开单一起回滚；`grant`、`offline` 不通知（用户 10-21 定）。`PendingNotifier` 在 `MissingPorts` 里。
- 门户用户取消前先向渠道查一次单（`checkPaidBeforeCancel`，`service/cancel.go`，用户 2026-11-10 定，起因：付款页还开着时付款与点取消撞车）：待付单取消的事务之前、事务外调 `payments.Query`（6 秒时限）；渠道已收款就按回调同一条路径补记入账，随后的取消事务看到已支付回 409「订单已支付，不能取消」；没发起过支付、渠道不支持查单、查询失败或超时都不拦取消。后台取消不查。
- 迟到款自动重买（`service/late_repurchase.go` 的 `RepurchaseLate`，用户 2026-11-10 定，payment 在保存点里调，见 module-payment.md）：原单是门户新购或续费（不是人工单）、用户取消（`user_cancelled`）或超时关单、关单不超过 `LateRepurchaseWindow`（1 分钟，按订单模块时钟）、到账金额 = 原单应付、没有免零头与抵扣；原单建单之后本人没再下同套餐新购 / 同一份的续费、变更、叠加（`repo.OrderedSince`，待付、已付、已开通都算，按库里的 `created_at` 比）。新单走门户同一条建单路径（新购：`catalog.Offer` → 价格不变 → 副本名照抄 → 待付新购冲突；续费：`subs.Lock` → `placeRenewal`），券照原单的券码重新套，`Expect` 要求总额、余额付款都等于原单总额、应付 0，任一不符 `ErrQuoteChanged`；不拦「同款应续费」。业务拒绝（非 internal 的 `*errs.Error`）回 Skipped，内部错误原样返回；建好后再核一遍（已开通、小计、券、折扣、总额、余额付清），审计 `order.late_repurchased`（新单为资源，带原单号）。操作者是系统；余额全额付不走 `PaidHook`，所以不计佣（与用户自己用余额买同口径）。
- 后台取消（`Cancel` 带 `Admin: true`，`service/cancel.go`）：`expected_state_version` 必填；原因 2026-11-10 起选填（`checkReason` 只拦 >500 字与 NUL，422 `fields.reason`「原因最多 500 个字」），没填记原因码 `ReasonAdminCancelled`（`admin_cancelled`，后台显示「管理员取消」、用户端「已由管理员取消」），填了原样存并显示给用户。人工开单的原因仍必填 5–500 字（`manualReasonMinRunes`，对账依据）。守卫 `release_pg_test.go` 的 `TestCancelByAdmin`。
- 后台订单读视图（`service/reads.go` 的 `enrich` / `adminView`）：一页订单的订单行、支付摘要、邮箱各一条批量查询，不逐单查。列表行与详情的 `method` 是成功那笔收款的支付方式（取自 payment 的 `OrderSummaries`，原样给 alipay / wxpay / offline…，没有收款为 null，中文名由前端翻）；`GET /orders/:id/payments` 的意图也带 `method`（空串给 null）。
- 后台订单列表筛选与排序（2026-11-03）：`GET v1/orders` 在 `q / status / user_id / from / to` 之外多收 `kind`（逗号分隔，只认库里 6 种，`FilterKinds`，不认的回 400 `ErrUnknownKind`）、`sort`（`created` 缺省 / `amount`，其余回 400 `ErrUnknownSort`）与 `dir`（`asc`，缺省降序）；排序表达式只由白名单拼（`repo/list.go` 的 `listOrderBy`，金额排序以创建时间、id 兜底让翻页稳定）。门户列表不收这三项。按金额排序没有索引，订单表是百万行以内的量级，不为它加迁移。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
