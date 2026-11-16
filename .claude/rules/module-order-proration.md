---
paths:
  - "panel/internal/module/order/service/proration*"
  - "panel/internal/module/order/service/change*"
  - "panel/internal/module/order/service/valuer*"
---

# 订单模块：换套餐剩余价值

  - 换套餐剩余价值（`proration.go`，可以跨类型）：原订阅是订阅套餐 `= 本周期付费合计 × 剩余比例`（付费天数先用、赠天最后用；11-14 起也看流量，用户定「按照流量计算天数也是一起都是剩余价值体系」：剩余付费时间里落在流量主行〔cycle 行，没有时取按月重置的本月 month 行〕那一段按天数与流量取小，后面没开始的月份照时间算，主行窗口取 min(主行起止, 付费总时长)；上限不含送的与加油包、已用量全记在上限上；不限流量只看时间；分销销毁退款、礼品卡换掉、后台开单预览都走这一处）；是一次性套餐 `= 本周期付费合计（含叠加单）× min(剩余付费天数比, 剩余付费流量比)`：天数与流量都只算付费单买下的（天数 = 各付费单价格有效天数之和，流量 = 各付费单订单行快照的 total 流量之和），礼品卡叠加送的天数最后用、送的流量不进上限、已用量全记在付费上；付费买下永久的天数比按 1，送成永久的仍按付费天数；不限流量的流量比按 1。向零截断到分，比值交叉相乘。
  - 迁入订阅（本周期最近一条开通事件的 payload 带 `import`，没有订单、价格快照 0 元；迁入工具已删、存量还在）：只限订阅套餐，`loadBases` 在本周期没有付费订单时调 `subs.ImportedPeriodsBySubscriptions` 判断，再用 `catalog.MonthlyPrices` 取套餐在售月价，`basisOf` 把整个本周期按付费算：`PaidSpan = min(周期长, 365 天)`，`Value = 月价 × PaidSpan / 30 天`（向下取到分），所以剩余价值 = 月价 × 剩余付费时间 / 30 天，抵不完的照常退进余额；超出 365 天的部分当赠送最后用、不折钱。月价是现价、不是旧站实付，只是估价；套餐没有按月价、一次性套餐、迁入后续过费或换过档（周期已重起、有订单）的不走这条，仍按订单算。用例 `service/change_imported_pg_test.go`（造法：0 元 `Provision` 后补一条带 `import` 的开通事件，事件表只追加）。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
