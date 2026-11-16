---
paths:
  - "panel/internal/module/report/**"
---

# report 与 audit

> 部分小节已拆到 `module-audit.md`（按路径单独加载）。
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 数据巡检（integrity_checks）：定时、告警规则、已确认、加一项检查、十三项清单 → `module-report-audit-integrity.md`（`report/service/integrity*`、`report/task/**`）
> - 上线清单 `SetupChecklist` → `module-report-audit-setup.md`（`report/service/setup*`）
> - 系统状态的运维看板组件、系统健康补缺、自动告警与收口、诊断摘要 → `module-report-audit-system.md`（`report/service/system*`、`diagnostics*`）

## report 边界与读数

- `panel/internal/module/report/service/service.go` 包注释：`report` 只拥有 `revenue_report_adjustments`、`activity_daily`、`integrity_checks`；看板其余数字一律经 `Deps` 里各属主 `service` 的聚合读，**不读别人的表**。
- 切日、营收按日、行为趋势一律用 `Service.location` → `settings` 的 `site.timezone`（`time.LoadLocation`）；解析失败回 500，**不悄悄退回 UTC**（`service.go` 的 `location`）。
- 站点时区写入校验在 `panel/internal/module/settings/service/site.go` 的 `validTimezone`：拒空串、`Local`、无法 `LoadLocation` 的名字。
- 看板节点/用户流量排行：`Service.NodeTraffic` / `UserTraffic` 只调 `deps.Nodes.TrafficByNode`、`TrafficBySubscription`（小时汇总表，属主 `node`），不在请求里解析原始上报 payload（`service/traffic.go`）。

## 行为趋势（activity_daily）

- 表语义见 `panel/db/migrations/00032_report.sql`：按 `(tz, day)` 存派生读数；站点时区一改，旧 `tz` 行自动不用，读路径对没有行的日子现算。
- **定稿**：`service/activity.go` 的 `finalized`——`computed_at` 不早于该自然日结束后整一天（与迁移注释同口径）；只用于写路径判断跳过。
- **读路径**：`ActivityTimeseries` 用库里当前时区的全部行（定稿与否都用），请求里不现算；只有没有行的日子（刚装好、任务没跑过、站点时区刚改）才 `liveActivity`（audit `ActivityByDay` + subscription `ActiveUsersByDay`）。今天、昨天的数字最多晚一个任务周期（10 分钟）。
- **写路径**：`RefreshActivity` 补历史未定稿日（大前天及更早从新到旧最多 7 天）+ 重算前天、昨天与今天；已定稿跳过。
- 定时：`panel/internal/module/report/task/task.go`——`report:activity_daily` 每 10 分钟；`retention:activity_daily` 每天删 `ActivityRetentionDays`（400）以前，`PurgeActivity` 分批。
- 动作名：`activityActions` 用 `identitysvc.ActionRegistered`、`ordersvc.ActionOrderCreated`，登录成功用本包常量 `LoginAction`（`"user.login"`，与 auth 写入一致）（`service/activity.go`）。

## 营收报表调整

- `revenue_report_adjustments` 只追加；冲正 = 新插一行、金额取反、生效日同原行；表上 `reversal_of` 唯一。业务规则在 `service/adjustments.go`（`LockAdjustment` 咨询锁、`HasReversal`）；幂等在 HTTP 中间件，表上不存幂等键（迁移 00032）。
- 登记/冲正与审计同事务：`audit.Write` 动作为 `revenue.adjustment.create` / `revenue.adjustment.reverse`。

## 销售洞察与用户时间线
- `GET /v1/dashboard/sales`（`report/service/sales.go` 的 `SalesInsight`，缓存 30 秒；11-05）：`days` 7 / 30 / 90（缺省 30，其余 422）。销售拆分经 order 的 `SalesBreakdown`（`orders` 里 paid / fulfilled、kind 为 new / renewal / upgrade、paid_at 在窗口内，按类型与按套餐——一单多行时按行金额占比分摊实付，名称取订单行快照），到期前瞻经 subscription 的 `ExpiringLive`（生效订阅未来 30 天内到期）加 order 的 `LastPaidAmounts`（每份订阅最近一笔新购或续费的实付）；报表不读别人的表。金额一律整数分。`overview.nodes.online_users` 是此刻在线用户数（node 的 `ReportNodeCounts`，设备识别窗口内有在线来源的订阅去重）。

- 用户时间线（11-05，V-82）：`audit/service/timeline.go` 的 `Timeline` 取「操作者是该用户，或对象是该用户（`resource_type='user'`）」的事件，类别按动作前缀归并（`timelinePrefixes`，admin 类按 `actor_kind='admin'`），排除 `subscription.fetch`；路由 `GET /v1/users/:id/timeline`（只要登录，不要重认证）；来源 IP 口径同审计列表（用户 10-21 定读取不记）。加新的用户侧动作时，动作代号要进 `security/logic.ts` 的中文名表，并想清楚它归哪个类别（不在任何前缀里就只出现在「全部」）。
