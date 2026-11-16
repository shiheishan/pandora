# module-order：搬出的历史理由与实现细节

> 2026-11-16 规则瘦身时从 `.claude/rules/module-order.md` 原样搬出，含被精简条目的完整原文；一字未改。
> 当前约束以规则文件为准，这里只作背景，不自动加载。

# 订单、账本、佣金与优惠券模块
  - 建单主链：新购锁套餐行（`catalog.Offer`）；续费/叠加/流量重置锁订阅；换套餐建单先锁订阅（`subs.Lock`）；带券时先 `promo.Lock` 把券行锁成 FOR UPDATE，再插订单，再 `promo.Reserve`（同一行，重入）与 `ledger.HoldForOrder`。先锁券是防死锁：插订单时 coupon_id 外键检查给券行加 KEY SHARE，若之后才升级成 FOR UPDATE，同券并发建单会互等（40P01）；10-16 去掉库存后新购的套餐行只是共享锁，挡不住同套餐并发。取消/超时释放先锁订单行。门户各建单事务与后台开单（`requireUser`）的第一步是 `rejectDeleted`（identity `IsDeleted`，给用户行加共享锁），已注销 409「账号已注销」。后台调账 `AdjustBalance` 对已注销账号只拒加钱，扣减照常（仍要原因、重认证、审计），用于线下退款后冲平留在账号上的余额（注销前的余额、注销时释放的冻结、注销后转入的迟到付款）。
    四方环（转余额拿着可提现等余额 → 余额付款拿着余额等平台收入 → 别人的订单结算拿着平台收入等待结 → 解冻拿着待结等可提现）要求科目 id 满足「待结 < 可提现 < 余额 < 平台收入」，不可达：`ledger_accounts.id` 是 uuidv7、按创建先后递增，而某人的待结科目只在他第一次拿到计提时建，那时平台收入早已建好（或在同一条 `EnsureAccounts` 里按类型排序先插），所以平台收入的 id 总小于待结。自动转余额的加锁范围与主线早有的手动转余额同形（只多一行条目锁），不是这次引入的；不要为它改结算。
  - 节点商品下架后才到账（用户 2026-10-16 定「推到余额里面」；套餐没有归档了，2026-11-05，这条路径现在只剩节点商品）：下架不取消待付单，所以 `SettlePayment` 在锁单、核对金额之后、锁订阅之前，对订单行读节点商品此刻的状态（`productArchivedFor`，不是节点商品的订单行恒为否），已下架回 `NotPayable(CaseArchivedPlan)`。payment 回滚保存点（订单行锁随之释放）后调 `CloseArchivedOrder(orderID, settle)`（`service/archived.go`）：重新锁单 → 释放预留与券 → 回调 payment 的 settle（挂账分录、挂账案、意图标成功、同事务转入余额）→ 释放余额冻结 → 作废其余在途意图 → 订单 `cancelled`，`cancel_reason = plan_archived`（`ReasonPlanArchived`，`releaseOrderWith` 的 `beforeHold` 钩子插在券与冻结之间）。不记订单收入（不记 `order_paid`）；加收的 surcharge 照记手续费收入、不退，转入余额的只有 实收 − surcharge（用户 2026-10-16 改口「手续费不退」）。
  - 迁入订阅（本周期最近一条开通事件的 payload 带 `import`，没有订单、价格快照 0 元；迁入工具 2026-11-13 已删、存量还在，用例照这个样子造：0 元 `Provision` 后补一条带 `import` 的开通事件，事件表只追加；2026-11-11 用户选「按月价估」）：只限订阅套餐，`loadBases` 在本周期没有付费订单时调 `subs.ImportedPeriodsBySubscriptions` 判断，再用 `catalog.MonthlyPrices` 取套餐在售月价，`basisOf` 把整个本周期按付费算：`PaidSpan = min(周期长, 365 天)`，`Value = 月价 × PaidSpan / 30 天`（向下取到分），所以剩余价值 = 月价 × 剩余付费时间 / 30 天，抵不完的照常退进余额；超出 365 天的部分当赠送最后用、不折钱（有到期日在百年后的迁入订阅，不设上限会退出几万元）。月价是现价、不是旧站实付，只是估价；套餐没有按月价、一次性套餐、迁入后续过费或换过档（周期已重起、有订单）的不走这条，仍按订单算。用例 `service/change_imported_pg_test.go`。
  - 门户的券试算接口 `POST /coupons/preview` 10-21 删掉（门户金额全走 `v1/me/checkout/quote`）；promo 的 `CatalogReader` 只剩 `MissingPlans`。

## 迁入的旧站历史订单（V-79，2026-11-05，迁移 00098）
- 写入历史订单的 `ImportLegacyOrders` 与迁入命令 `import-xboard-history` 在 2026-11-13 删除（批 4.9）；表与上面的读口不变，用例直接写表造数据。

## 迁入账号的期初可提现佣金（V-79，2026-11-05，迁移 00099；用户定「余额和邀请佣金分开，佣金可提现」）
- 写入口 `ImportOpening` 与迁入命令 `import-xboard-commission` 在 2026-11-13 删除（批 4.9，七七云迁入不再重跑）；表、账本交易类型 `commission_opening`、上面的可用口径与审计标签 `commission.opening_imported` 照旧留着读存量。

## 分销单（批 9，2026-11-13，迁移 00149，`service/reseller.go`）
- 守卫 `service/reseller_pg_test.go`；11-13 变异 9 条里 7 条红，存活两条是第二道防线（批量余额预检之后 place 还会拒；只退一次另有订阅已停用与库唯一索引兜底）。
