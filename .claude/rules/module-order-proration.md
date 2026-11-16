---
paths:
  - "panel/internal/module/order/service/proration*"
  - "panel/internal/module/order/service/change*"
  - "panel/internal/module/order/service/valuer*"
---

# 订单模块：换套餐剩余价值

  - 换套餐剩余价值（`proration.go`，可以跨类型）：原订阅是订阅套餐 `= 本周期付费合计 × 剩余比例`（付费天数先用、赠天最后用；11-14 起也看流量，用户定「按照流量计算天数也是一起都是剩余价值体系」：剩余付费时间里落在流量主行〔cycle 行，没有时取按月重置的本月 month 行〕那一段按天数与流量取小，后面没开始的月份照时间算，主行窗口取 min(主行起止, 付费总时长)；上限不含送的与加油包、已用量全记在上限上；不限流量只看时间；分销销毁退款、礼品卡换掉、后台开单预览都走这一处）；是一次性套餐 `= 本周期付费合计（含叠加单）× min(剩余付费天数比, 剩余付费流量比)`：天数与流量都只算付费单买下的（天数 = 各付费单价格有效天数之和，流量 = 各付费单订单行快照的 total 流量之和），礼品卡叠加送的天数最后用、送的流量不进上限、已用量全记在付费上；付费买下永久的天数比按 1，送成永久的仍按付费天数；不限流量的流量比按 1。向零截断到分，比值交叉相乘。
  - 迁入订阅（没有订单、价格快照 0 元，开通事件 payload 带 `import`；迁入工具已删、存量还在）：**没有剩余价值**，`basisOf` 只认付费订单，迁入订阅基数为 0，换套餐按新套餐现价全额付，不抵扣、不退余额（用户 2026-11-16 定）。原因：旧站的付款不在本账本里，11-11 曾按旧套餐现价估剩余价值（月价 × 剩余天数 / 30，最多 365 天），降级时把估出来的差价退成现金余额，平台白付了钱（11-16 一笔 398.84，当日已把余额扣回）。该估价与 `catalog.MonthlyPrices`、`ImportedPeriodsBySubscriptions` 已删。守卫：`service/change_imported_pg_test.go` 的 `TestPlanChangeImportedSubscriptionHasNoCredit`。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
