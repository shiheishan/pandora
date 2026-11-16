---
paths:
  - "panel/internal/module/order/service/reseller*"
  - "panel/internal/module/order/repo/reseller*"
---

# 订单模块：分销单（迁移 00149）

- `orders.channel` 的形状约束在 `module-order.md`「分销单」。
- 单价 = 零售价 × (1 − 折扣万分比)，`resellerPrice` 向零截断到分、只截一次；记在订单行单价与订阅价格快照上（剩余价值按实付算，不另写口径）。折扣与每日上限由 reseller 模块读 settings 后传入。
- `draft.Reseller`：不过 `purchaseGate`（门户购买限制）、不收券、`balanceFor` 自动用余额付满整单，应付仍为正就整单 `ErrResellerBalance`（409）；应付为 0 走 `settleZeroPay`，不调 `PaidHook`（不计佣）；`PaidForNotify` 只取 `channel = 'retail'`（不给分销商发几百封「已开通」，也不给管理员发收款提醒）。
- `OpenResellerBatch`：一批一事务；先拿 `order:reseller_opens:<用户>` 咨询锁、数今天（站点时区零点起，调用方传）建过的分销新购单（`orders_reseller_user_created_idx`），超上限 409；余额先整批核一遍；逐份建单、扣款、开通（待激活分销订阅）；一批一条审计 `order.reseller_opened`。`RenewResellerBatch`：按订阅 id 升序 `subs.LockReseller` 再 `placeRenewal`（`renewalDraft.Reseller` 打折），审计 `order.reseller_renewed`。任一份失败整批回滚。
- `DestroyReseller`：锁序 订阅 → 平台收入与用户余额。挂着未完结的续费单回 `ErrOpenChange`；待激活退本周期付费合计（`basis.Value`，原数），已激活按 `prorationCredit`；先 `subs.ResellerDestroy` 再记 `reseller_refund`（借 平台收入 main / 贷 用户余额，来源 `subscription`，`OnePerSource`，进 `ledger_transactions_source_once_key`）；审计 `order.reseller_refunded`。
- 守卫 `service/reseller_pg_test.go`。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
