---
paths:
  - "panel/internal/module/order/service/archived*"
---

# 订单模块：节点商品下架后才到账

  - 节点商品下架后才到账（转入余额；套餐没有归档了，这条路径现在只剩节点商品）：下架不取消待付单，所以 `SettlePayment` 在锁单、核对金额之后、锁订阅之前，对订单行读节点商品此刻的状态（`productArchivedFor`，不是节点商品的订单行恒为否），已下架回 `NotPayable(CaseArchivedPlan)`。payment 回滚保存点（订单行锁随之释放）后调 `CloseArchivedOrder(orderID, settle)`（`service/archived.go`）：重新锁单 → 释放预留与券 → 回调 payment 的 settle（挂账分录、挂账案、意图标成功、同事务转入余额）→ 释放余额冻结 → 作废其余在途意图 → 订单 `cancelled`，`cancel_reason = plan_archived`（`ReasonPlanArchived`，`releaseOrderWith` 的 `beforeHold` 钩子插在券与冻结之间）。不记订单收入（不记 `order_paid`）；加收的 surcharge 照记手续费收入、不退，转入余额的只有 实收 − surcharge。
    - 实际锁序：订单行 → 预留 → 券 → settle：平台科目（挂账分录）→ 付款意图（标成功）→ 平台挂账与用户余额（转入）→ 余额冻结行 → 用户冻结与余额（释放冻结）→ 其余在途意图 → 订单状态。账本每笔交易内按科目 id 升序锁；科目 id 是 uuidv7，晚建的渠道现金科目可能排在用户科目之后，与别的路径交叉时有小概率 40P01，PG 回滚整笔、渠道重推即可，不另做补偿。
    - 订单已不是待付（与取消、超时并发）时只调 settle，`orderStatus` 传当前状态记进挂账案，不再动预留、券与冻结。转入余额的审计与账本 actor 固定为系统（payment `systemActorCtx`）。
    - 不开通、不计佣（不走 `postSettlement` / `OnOrderPaid`）、不发 `order.paid`；发 `order.cancelled`（reason `plan_archived`）。线下标记已支付遇到归档套餐由 payment 回 409「套餐已归档，不能开通」。
    - 下架后不让再发起付款：`Pay` 锁单后查订单行的节点商品，已下架回 `ErrPlanRetired`（409 `order_lapsed`，「套餐已停售，不能再付款，可以取消这张订单」，`fields.reason = plan_archived`；用 `order_lapsed` 而不是普通 `conflict`，门户对普通 409 会刷新订单、仍待付就报「被新的发起取代」盖掉原文）。已建好的在途意图照旧能付，付了走上面的结算路径。门户订单详情带 `surcharge_kept`（归档转余额时扣下不退的手续费，经 payment `OrderHistory` 成功意图合计），据此写「付的钱已转入钱包余额」或「应付金额已转入钱包余额（支付手续费不退）」。用例在 `archived_pay_pg_test.go`、`archived_more_pg_test.go`。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
