---
paths:
  - "panel/internal/module/subscription/service/bonus*"
  - "panel/internal/module/subscription/service/reset*"
  - "panel/internal/module/subscription/service/resets_used*"
  - "panel/internal/module/subscription/service/quota_roll*"
  - "panel/internal/module/subscription/service/usage*"
  - "panel/internal/module/subscription/repo/quota*"
  - "panel/internal/module/subscription/repo/usage*"
---

# 订阅模块：送流量、流量重置与配额滚动

## 送流量
- `GrantBonus`（`service/bonus.go`）：礼品卡、后台「加流量」（`AdminGrantTraffic`，同一事务、审计 `traffic_granted`）、盲盒奖品共用，加到流量配额行的 `bonus_value`（饱和加）：订阅套餐加在本周期 cycle 行（按月重置的套餐是本月 month 行；滚动时清零，当期有效），一次性加在 total 行（一直有效）；主行的周期末已过但还没滚时回 `ErrBonusPeriodSwitching`（加上去会被紧接着的滚动清掉）；只许 `StateLive`（否则 `ErrNotActive`），没有限额流量行回 `ErrUnlimited`；不写事件与审计（调用方写），提交后通知名单
- `remaining`（生成列）= `limit_value + bonus_value − consumed`：扣量、名单、拉取总量、流量提醒都按它；换套餐与过期恢复重建配额时清零

## 流量重置
- 付费重置次数 `ResetsUsed`（`service/resets_used.go`）：数 `traffic_reset_logs` 里 reason = order 的不同订单号，订阅套餐从本周期 cycle 行起点（按月重置的套餐从本月 month 行起点，所以次数上限是每月；`resetSince(plan, sub, qs)`）、一次性从 total 行起点起数；order 建重置单时与 `Plan.ResetLimit` 比，摘要里也带 `ResetsUsed`、`ResetLimit`、`ResetPrice`
- 后台手动、礼品卡、用户购买（xb-order #32）共用 `ResetTraffic`（`service/reset.go`）：只清生效中订阅全部流量配额行的已用量，每行一条 `traffic_reset_logs`，提交后通知名单；原因 `manual`（ActorID 必填）、`gift_card`、`order`（`ResetOrder`，UserID 必填校验归属，备注写订单号，由 order 履约流量重置单时调）。`TrafficReset.At` 非零时按它判生效（order 结算传结算时刻），零值用自己的时钟
- 后台订阅模板接口与流量重置记录接口已删，`subscription_templates` 表一起删掉（迁移 00068），订阅一律用内置模板。重置日志 `traffic_reset_logs` 照写，`ResetsUsed` 照读；它只剩 `traffic_reset_logs_sub_idx` 一个索引（`PaidResetCounts` 用），以后加按别的列读的 SQL 要连索引一起加

## 配额滚动
- `RollQuotas`：第一遍后 `QuotaRollsRemain`，有则隔 `rollQuotaRetryDelay` 再滚一遍（`service/quota_roll.go`）
- 滚动清零 `consumed` 与 `bonus_value`；订阅套餐的 cycle 行滚进新周期时把订阅的 `plan_version_id` 切到套餐当前版本（`SwitchPlanVersions`，只改仍是旧版本的行），上限按新版本写；版本里没有这一行的定义就不动上限（一次性套餐遗留的 cycle 行照滚、不切版本）
- 套餐保存勾「同时更新老用户」（2026-11-29）：catalog 经 `SubscriptionSync` 调 `service/plan_sync.go` 的 `SyncPlanVersion(planID, versionID)`，加入调用方事务：`repo.LockPlanSyncSubs` 按 id 顺序锁这个订阅套餐下还不在目标版本的在用订阅（先订阅后配额，与其他写路径同序），切 `plan_version_id`，流量主行上限经 `SetQuotaLimits` 按新版本改（订阅自己的覆盖优先，只动 `limit_value`，已用与 `bonus_value` 不动）；一次性套餐返回 0。原来不限且没有主行的不补建（已知限制）。守卫 `service/plan_sync_pg_test.go`
- 按月重置的订阅套餐（`plans.traffic_reset = month`）的流量 month 行与 cycle 行同样跟版本走：滚进新月时上限按套餐当前版本的 month 定义写、并带动订阅切版本，日志原因记 `cycle_roll`。判断在 `rollTargets` 返回的 `follow` map（按配额行 id：行是 cycle，或是流量 month 行且所属套餐是按月重置的订阅套餐）；别的套餐上的 day / month 行仍是独立窗口，不刷新上限、不带动切版本（`TestMonthRowOnCyclePlanDoesNotFollowVersionPG`）。守卫：`service/month_reset_pg_test.go`
- 周期起止只在 `period.go` 算，repo 只筛到期行
- 门户要看得出「下期会变」（P4，用户 10-21 定）：`summaryOf` 给每份算 `Usage`（锁定版本的流量定义、生效设备上限、限速，`usageOf`）与 `NextUsage`（`nextUsageOf`：只有订阅套餐、没停用、`plan.CurrentVersionID` 非空且不是锁定版本、三项里至少一项不同才有，口径同上面滚动切版本；一次性恒为 nil）；目标版本与锁定版本在 `summarize` 里同一次 `VersionsByIDs` 读，不加 SQL。门户 DTO `usage` / `next_usage`（`service/read.go`、`handler/dto.go`）

> 从 `module-subscription.md` 拆出，按路径单独加载，文字未改。
