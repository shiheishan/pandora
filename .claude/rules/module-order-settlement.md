---
paths:
  - "panel/internal/module/order/service/settle*"
  - "panel/internal/module/order/service/payops*"
  - "panel/internal/module/order/service/fulfil*"
  - "panel/internal/module/order/service/archived*"
---

# 订单模块：结算与挂账边界

- 结算与挂账边界：
  - 结算由 order 实现 `paymentsvc.Settler`（`SettlePayment`）：金额不符回普通错误整笔回滚；订单不可付时（已取消/超时回 `CaseReleasedOrder`，已付回 `CaseExcessCapture`，订阅已停用、换套餐周期已变、续费或叠加单的订单行套餐与订阅现在的套餐不同、或流量重置单的订阅已不在生效中、套餐版本与订单行不同、没有限额流量配额、或作依据的流量配额行（`resetBasis`）这一期已结束还没滚（`periodEnded`）或 `period_start` 晚于建单时刻（`resetPayable`，见下面「流量重置单」）回 `CaseIneligibleSubscription`；订单行套餐已归档回 `CaseArchivedPlan`，见下一条）返回 `paymentsvc.NotPayable` 转入挂账。
  - 节点商品下架后才到账（细则与锁序在 `module-order-archived.md`）：下架不取消待付单；`SettlePayment` 对已下架的回 `NotPayable(CaseArchivedPlan)`，payment 回滚保存点后调 `CloseArchivedOrder`，钱转入余额、订单 `cancelled`（`plan_archived`）。不记订单收入、不开通、不计佣；surcharge 照记手续费收入、不退。
  - 充值单结算记 `KindBalanceTopup`；其他订单走 `PostOrderPaid` 扣减余额冻结。
  - 用户手续费（surcharge，00042）：payment 交来的 `SettleInput.Amount` 已扣掉 surcharge、等于订单应付，订单核对与佣金基数都不含它；`SettleInput.Surcharge` 由 `postSettlement` 原样传给账本（`OrderPaid.Surcharge`、充值同理），在同一笔交易里单独贷记 `platform_revenue / payment_surcharge`（`ledgersvc.RefSurcharge`），不新增交易类型。订单总额与应付不变。用例在 `settle_surcharge_pg_test.go`（充值单余额只加应付、新购单佣金钩子拿到的金额不含手续费、只付应付被拒）。

> 从 `module-order.md` 拆出，按路径单独加载，文字未改。
