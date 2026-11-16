---
paths:
  - "panel/internal/module/order/service/legacy*"
  - "panel/internal/module/order/repo/legacy*"
  - "panel/internal/module/order/handler/legacy*"
---

# 订单模块：迁入的旧站历史订单（V-79，迁移 00098）

- 七七云（Xboard）的历史订单进只读表 `legacy_orders`（order 模块属主，`model.LegacyOrder`、`repo/legacy.go`、`service/legacy.go`、`handler/legacy.go`），**不进 `orders`**：旧单没有价格档、预留、支付记录和账本交易，硬塞会违反约束、让数据巡检报警、把迁移前收入灌进收入曲线。不进账本、不进巡检、不计佣；`commission_amount` / `referrer_user_id` 只是留档（这一单当时给邀请人的佣金）。
- 状态 `completed` / `cancelled` / `offset`（Xboard 2/3/4：已取消、已完成、已折抵），种类 `new` / `renewal` / `upgrade` / `reset_traffic`（Xboard type 1–4）；(来源, 订单 id) 与 (来源, 订单号) 各自唯一，重跑跳过。
- 读口：门户 `GET v1/legacy-orders`（本人，响应不带用户信息，不收 q、不认 user_id）、后台 `GET v1/legacy-orders`（`q` 搜订单号或邮箱，带 `user_id` / `user_email`；2026-11-11 起可选查询参数 `user_id` 按用户筛，走 `legacy_orders_user_idx`，给用户详情「历史订单」页签用，不是合法 uuid 时与订单列表同样回 422 `fields.user_id`「格式不正确」）；金额整数分。响应里没有支付凭证类字段：`trade_no` 是旧站自己的订单号（不是渠道流水号，门户也原样显示、后台按它搜），`payment_name` 是支付方式名。守卫 `handler/legacy_test.go` 的 `TestAdminLegacyOrdersByUser`、`service/legacy_pg_test.go`。
- 报表接入：仪表盘销售拆分 `SalesBreakdown` 把 `legacy_orders` 并进去（口径同 `salesOrderCond`：已完成或已折抵、新购/续费/升级、按 `paid_at`；套餐按名字归并）；到期前瞻在订阅没有面板付费订单时用 `LegacyLastPaidByUser`（所有者最近一笔新购或续费）估续费额。
- 写入口 `ImportLegacyOrders` 与迁入命令 `import-xboard-history` 已删；表与上面的读口不变，用例直接写表造数据。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
