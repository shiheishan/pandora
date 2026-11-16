---
paths:
  - "panel/internal/module/payment/service/late*"
  - "panel/internal/module/payment/service/archived*"
  - "panel/internal/module/payment/repo/late*"
---

# 支付模块：订单不可付时的挂账

- 入账主链（`recordPayment`、结算保存点）在 `module-payment.md`「回调与查单入账主链」。
  - `released_order`（订单已取消或超时才收到款；用户 2026-11-10 定）：`afterSettleQuarantine` 在同一事务里挂账后紧接着 `applyLateCase`（系统角色，理由 `releasedApplyReason`），钱直接进用户余额，不再等人工。例外：订单因注销账号取消的（`order.ReasonAccountDeleted`），order 返回 `NotPayableManual`（`NotPayableError.Manual`），仍留挂账等后台处理，不进已注销账号的余额。其余三类仍挂账。转入后的通知由 notify 扫描按游标读（`LateAppliedForNotify`，见 `module-notify.md`），不进结算事务。
  - 迟到款自动重买（迁移 00134，用户 2026-11-10 定「新开一张、自动付」）：`released_order` 案转入余额后，同一事务里开保存点 `payment_late_repurchase` 调 `Settler.RepurchaseLate`（`service/late_repurchase.go`）；order 按原单原样新开一张、余额全额付清，成功后 `MarkLateRepurchased` 把新单 id 记到案的 `repurchase_order_id`（外键、唯一，CHECK 只许 applied 的 released_order 案带它）。order 回 Skipped、出错、或标记没写上都回滚到保存点，钱留在余额、照发「已转入余额」通知；只有保存点本身失败才让整笔入账失败。用例 `late_repurchase_pg_test.go`（payment 与 order 各一份）。
  - 挂账案的第二种收口「渠道已原路退款」（迁移 00132，用户 2026-11-10 定；用户向渠道投诉并已原路退回时用，转余额会退两次）：后台 `POST /v1/late-payments/:id/mark-refunded`（`MarkLateRefunded`，原因 5–500 字必填）与验过签的 `payment.refunded` 回调（`closeLateOnRefundEvent`，退款金额不小于实收才自动收口，系统角色，部分退款只记日志留给人工）共用 `refundLateCase`（`service/late_refund.go`）：状态 suspense → refunded，写账本 `late_payment_refunded`（借 挂账案金额、借 手续费加收收入、贷 渠道现金实收全额；渠道手续费支出不冲，多数渠道退款不退手续费——推测，以对账单为准）、审计 `late_payment.refunded`；`refund_txn_id` 记冲销交易，同一收款只能记一次。已 applied 的案不能再标退款，已 refunded 的不能再转余额。
  - `archived_plan`（迁移 00058，用户 2026-10-16 定；套餐已不能归档，现在只有下架的节点商品会走到这里）：订单行商品已下架。线上收款走 `afterSettleArchived`（`service/archived.go`）：调 `Settler.CloseArchivedOrder`，在 order 释放券之后、释放余额冻结之前回调里记挂账，紧接着 `applyLateCase`（与后台 `ApplyLatePayment` 共用：`late_payment_applied` 分录、案转 `applied`、`resolution_reason` 固定为 `archivedApplyReason`、审计 `late_payment.applied`；转入时用 `systemActorCtx` 清掉登录主体与请求元数据，审计与账本 actor 固定为系统）。不记订单收入；surcharge 照记手续费收入、不退，挂账与转入余额都只有 实收 − surcharge（用户 2026-10-16 定「手续费不退」，用例 `TestWebhookArchivedPlanFeeAndSurcharge` 钉住两笔分录）。不新增账本种类，不发站内信（挂账本来就不发）。线下收款（`RecordOffline`）回 `ErrArchivedPlanOffline`（409「套餐已归档，不能开通」），不挂账。同一笔收款重放按 (渠道, 流水号) 去重，不会二次入余额；订单关掉后别的收款再到按 `released_order` 挂账等后台处理。

> 从 `module-payment.md` 拆出，按路径单独加载，文字未改。
