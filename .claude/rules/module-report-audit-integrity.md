---
paths:
  - "panel/internal/module/report/service/integrity*"
  - "panel/internal/module/report/task/**"
---

# report：数据巡检

## 数据巡检（integrity_checks，2026-10-20）

- 定时 `report:integrity`（`task/task.go`，cron `19,49 * * * *`，避开 `commission:settle` 的第 7 分；low 队列、不重试、5 分钟超时、Unique 29 分钟）调 `service/integrity.go` 的 `RunIntegrity`。
- 每日日报 `report:daily_report`（cron `5 * * * *`，low 队列、不重试、2 分钟超时、Unique 50 分钟）调 `service/daily.go` 的 `RunDailyReport`，口径见 module-notify-telegram.md「话题、日报与会话规范」。
- 检查本身是各属主 `service` 的只读方法、SQL 在属主 `repo/integrity.go`，返回 `internal/pkg/integrity` 的 `Result`（违例数 + 至多 5 个样例 id，新的在前）；report 只经 `Deps` 调，不读别人的表。十二项与属主：`ledger_drift`、`ledger_hold_mismatch`（ledger）；`order_paid_unfulfilled`、`order_reservation_mismatch`（order）；`payment_unsettled`（payment 给近 7 天没进挂账的收款 → order 的 `UnsettledAmong` 核状态）；`commission_unpaid_order`（commission 给近 7 天没作废的条目 → 同上）；`giftcard_redemption_mismatch`（giftcard）；`subscription_expire_overdue`、`subscription_close_overdue`（subscription，宽限 `IntegrityGrace` 10 分钟）；`subscription_no_serving_node`（subscription 按套餐给有效订阅 → node.ServingNodeCounts）；`plan_name_traffic_mismatch`（catalog）；`node_retired_runtime`（node）。跨模块的两项回看 `IntegrityWindow`（7 天），订单 id 去重后每批 `unsettledChunk`（5000）个交给 order。
- 每项一个短事务：`LockIntegrityCheck`（FOR UPDATE）→ 决定 → 发告警 → `SaveIntegrityCheck`（upsert），告警的去重键与投递随同一事务提交。某项检查失败只记日志、跳过这一项（表里保留上次结果），其余照跑，最后 `errors.Join`；单条检查语句受应用账号 15 秒 statement_timeout 限制。失败不另发告警，靠 `checked_at` 落后：后台「要处理」在某项 2 小时没更新时标红（`screens-admin-dash.md`）。
- 告警规则：违例数 > 0 且大于这一段的 `alerted_count` 才经 notify 的 `NotifyAdminsIntegrity` 发（0→非 0 发、变多再发、不变或变少不发）；回到 0 清 `failing_since` 与 `alerted_count`、不发；notify 回 false（没配管理员群组）时不记 `alerted_count`，配好后下一轮照发。去重键 `integrity:<code>:<failing_since 秒>:<count>`，前后两段违例不会撞键。
- 「已确认」（2026-11-14，迁移 00154，`service/integrity_ack.go`）：`POST|DELETE v1/dashboard/integrity/:code/ack`（只要登录，不挂幂等：重复确认不重写、不重复审计；不认识的代号 404，没有违例 409），审计 `integrity.acked` / `integrity.unacked`（对象 `integrity_check`）。确认记下此刻的 `acked_count` / `acked_sample` / `acked_at`；`recordIntegrity` 在结果没超出确认范围（`ackCovers`：数不比确认时多、样例都在确认时的样例里）时把三列带过去、不告警，超出或回到 0 不带过去（确认自然清掉）。待办条目每项多 `failing_since`、`acked_at`（null 不省略），前端 `failingChecks` 只数 `acked_at === null` 的，明细抽屉 `dash/IntegrityDrawer.tsx` 列全部在报的项。约束：`(acked_at IS NULL) = (acked_count = 0)`、没确认样例为空、只有 `count > 0` 能确认。
- 表的形状由库约束钉住（迁移 00059）：代号格式、`(count = 0) = (failing_since IS NULL)`、0 时 `alerted_count = 0` 且样例为空、样例最多 5 个且不多于违例数、`failing_since <= checked_at`。
- 总览待办（`tasks.go`）的 `integrity` 条目只读这张表，只给 `integrityChecks()` 里还登记着的代号、按登记顺序；没跑过的检查不给。巡检告警的通知事件 `user_id` 为空，`writeAdminNotice` 只许 `admin.integrity_alert` 这样传，别的管理员提醒缺用户 id 报 Internal。后台概览的 `ledger_drift_accounts` 仍现算（`Ledger.CheckDrift`）。后台概览重算一次固定 12 条 SQL（各属主一条聚合读），不随用户、套餐数变；守卫 `internal/app/report_stmt_pg_test.go`（全栈真 PG，先删 30 秒短缓存再量，2026-11-13 批 6.2）。
- 加或改一项检查：属主 repo/service 写只读方法与 PG 用例（造一条违例计数 +1、样例里有它，正常数据不加），`integrityChecks()` 登记代号与中文名，前端 `screens/dash/model.ts` 的 `INTEGRITY_CHECKS` 同步，运维手册 `panel/deploy/RUNBOOK.md` 第 16 章补一节（是什么、只读确认、处理、修好之后）。代号一改等于换一项新检查。

- 巡检共十二项：新增三项为 subscription_no_serving_node、plan_name_traffic_mismatch 和 `node_retired_runtime`（node 属主，只读查退役节点的运行状态、原因、原因节点和时间；00144 CHECK 不替代巡检需求）。三条新巡检都只报警、不改数据。
- 第十三项 `server_offline_long`「服务器长时间离线」（2026-11-14，node 属主 `CheckLongOfflineServers` / `repo.LongOfflineServerRows`）：状态 ready、名下有在役节点、心跳早于 now − `ServerOfflineAlertAfter`（30 分钟）或从没心跳过的服务器；维护中、排空中、只有草稿节点的不算；样例是服务器 id（离线最久的在前）。只报警、不改状态，走巡检原有告警规则（台数变多才发）。前端 `INTEGRITY_CHECKS` 去处 `servers`，运维手册第 16 章有一节。守卫 `node/service/integrity_pg_test.go` 的 `TestCheckLongOfflineServersPG`（去掉在役节点条件会变红）。
- 第十四项 `node_zero_traffic`「在役节点长时间零流量」（2026-11-30，node 属主 `CheckZeroTrafficNodes` / `repo.ZeroTrafficCandidates`，流量经 usage 端口 `TrafficByNode`）：能下发（`DeliverableNodeCond`）、在启用权限组里、服务器心跳晚于 now − `ServerOfflineAlertAfter`、建于 now − `ZeroTrafficAlertAfter`（48 小时）之前，门槛内上下行合计为 0 的节点；失联服务器的节点归第十三项。样例是节点 id。只报警、不改状态。前端去处 `nodes`，运维手册第 16 章有一节。守卫 `TestCheckZeroTrafficNodesPG`。

> 从 `module-report-audit.md` 拆出，按路径单独加载，文字未改。
