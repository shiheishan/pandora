---
paths:
  - "panel/internal/module/order/service/proration*"
  - "panel/internal/module/order/service/change*"
  - "panel/internal/module/order/service/valuer*"
---

# 订单模块：换套餐剩余价值

  - 换套餐剩余价值（`proration.go`，可以跨类型）：原订阅是订阅套餐 `= 本周期付费合计 × 剩余比例`（付费天数先用、赠天最后用；11-14 起也看流量，用户定「按照流量计算天数也是一起都是剩余价值体系」：剩余付费时间里落在流量主行〔cycle 行，没有时取按月重置的本月 month 行〕那一段按天数与流量取小，后面没开始的月份照时间算，主行窗口取 min(主行起止, 付费总时长)；上限不含送的与加油包、已用量全记在上限上；不限流量只看时间；分销销毁退款、礼品卡换掉、后台开单预览都走这一处）；是一次性套餐 `= 本周期付费合计（含叠加单）× min(剩余付费天数比, 剩余付费流量比)`：天数与流量都只算付费单买下的（天数 = 各付费单价格有效天数之和，流量 = 各付费单订单行快照的 total 流量之和），礼品卡叠加送的天数最后用、送的流量不进上限、已用量全记在付费上；付费买下永久的天数比按 1，送成永久的仍按付费天数；不限流量的流量比按 1。向零截断到分，比值交叉相乘。
  - 迁入订阅（没有订单、价格快照 0 元，开通事件 payload 带 `import`；迁入工具已删、存量还在）：`basisOf` 只认付费订单，迁入订阅基数天然为 0；**换套餐时**（报价、建单、后台开单预览，`loadChangeBases` / `loadChangeBasis`）改按估算折算（用户 2026-11-23 定，取代 11-16「完全不抵」：迁入的 240G 换高级 100G 一分不抵，用户不接受）：`change_estimate.go` 取原套餐在售各档里每天最便宜的一档，本期价钱 = 本期总时长 × 日价（向下取整到分、只截一次），再走与付费订阅同一套时间与流量取少的比例；**抵扣最多抵到新价（优惠后），只抵不退**（`capEstimatedCredit`、`draft.CapCredit`，建单与报价同口径），不会退进余额；封顶多出的部分按新价档整天数折成天数（`estimatedExtendDays`，最多一整档，新价无订阅档则 0），写 `orders.extend_days`（迁移 00170，仅 upgrade 单非零），履约时 `ChangePlan` 的 `ExtraDays` 加到新周期末（永久不加）。判定迁入看 `ImportedSubscriptions`：最近一次让周期重起的事件是带 import 的开通；迁入后换过套餐、过期续回的不算（本周期已有本站订单）。分销销毁退款（`valuer.go`、`reseller.go`）与礼品卡换掉仍走 `loadBasis`、迁入订阅基数 0——那两处是退钱，不估算。历史：11-11 曾按月价 × 剩余天数估并把差价退成现金余额，平台白付了钱（11-16 一笔 398.84，当日已把余额扣回）；那套估价与 `catalog.MonthlyPrices`、`ImportedPeriodsBySubscriptions` 已删，现在的估算不同：取最低日价、封顶在新价、不退。守卫：`service/change_imported_pg_test.go` 的 `TestPlanChangeImportedSubscriptionEstimatedCreditNeverRefunds`、`change_estimate_test.go`。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
