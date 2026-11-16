---
paths:
  - "panel/internal/module/report/**"
---

# report 与 audit

> 部分小节已拆到 `module-audit.md`（按路径单独加载）。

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

## 数据巡检（integrity_checks，2026-10-20）

- 定时 `report:integrity`（`task/task.go`，cron `19,49 * * * *`，避开 `commission:settle` 的第 7 分；low 队列、不重试、5 分钟超时、Unique 29 分钟）调 `service/integrity.go` 的 `RunIntegrity`。
- 检查本身是各属主 `service` 的只读方法、SQL 在属主 `repo/integrity.go`，返回 `internal/pkg/integrity` 的 `Result`（违例数 + 至多 5 个样例 id，新的在前）；report 只经 `Deps` 调，不读别人的表。十二项与属主：`ledger_drift`、`ledger_hold_mismatch`（ledger）；`order_paid_unfulfilled`、`order_reservation_mismatch`（order）；`payment_unsettled`（payment 给近 7 天没进挂账的收款 → order 的 `UnsettledAmong` 核状态）；`commission_unpaid_order`（commission 给近 7 天没作废的条目 → 同上）；`giftcard_redemption_mismatch`（giftcard）；`subscription_expire_overdue`、`subscription_close_overdue`（subscription，宽限 `IntegrityGrace` 10 分钟）；`subscription_no_serving_node`（subscription 按套餐给有效订阅 → node.ServingNodeCounts）；`plan_name_traffic_mismatch`（catalog）；`node_retired_runtime`（node）。跨模块的两项回看 `IntegrityWindow`（7 天），订单 id 去重后每批 `unsettledChunk`（5000）个交给 order。
- 每项一个短事务：`LockIntegrityCheck`（FOR UPDATE）→ 决定 → 发告警 → `SaveIntegrityCheck`（upsert），告警的去重键与投递随同一事务提交。某项检查失败只记日志、跳过这一项（表里保留上次结果），其余照跑，最后 `errors.Join`；单条检查语句受应用账号 15 秒 statement_timeout 限制。失败不另发告警，靠 `checked_at` 落后：后台「要处理」在某项 2 小时没更新时标红（`screens-admin-dash.md`）。
- 告警规则：违例数 > 0 且大于这一段的 `alerted_count` 才经 notify 的 `NotifyAdminsIntegrity` 发（0→非 0 发、变多再发、不变或变少不发）；回到 0 清 `failing_since` 与 `alerted_count`、不发；notify 回 false（没配管理员群组）时不记 `alerted_count`，配好后下一轮照发。去重键 `integrity:<code>:<failing_since 秒>:<count>`，前后两段违例不会撞键。
- 「已确认」（2026-11-14，迁移 00154，`service/integrity_ack.go`）：`POST|DELETE v1/dashboard/integrity/:code/ack`（只要登录，不挂幂等：重复确认不重写、不重复审计；不认识的代号 404，没有违例 409），审计 `integrity.acked` / `integrity.unacked`（对象 `integrity_check`）。确认记下此刻的 `acked_count` / `acked_sample` / `acked_at`；`recordIntegrity` 在结果没超出确认范围（`ackCovers`：数不比确认时多、样例都在确认时的样例里）时把三列带过去、不告警，超出或回到 0 不带过去（确认自然清掉）。待办条目每项多 `failing_since`、`acked_at`（null 不省略），前端 `failingChecks` 只数 `acked_at === null` 的，明细抽屉 `dash/IntegrityDrawer.tsx` 列全部在报的项。约束：`(acked_at IS NULL) = (acked_count = 0)`、没确认样例为空、只有 `count > 0` 能确认。
- 表的形状由库约束钉住（迁移 00059）：代号格式、`(count = 0) = (failing_since IS NULL)`、0 时 `alerted_count = 0` 且样例为空、样例最多 5 个且不多于违例数、`failing_since <= checked_at`。
- 总览待办（`tasks.go`）的 `integrity` 条目只读这张表，只给 `integrityChecks()` 里还登记着的代号、按登记顺序；没跑过的检查不给。巡检告警的通知事件 `user_id` 为空，`writeAdminNotice` 只许 `admin.integrity_alert` 这样传，别的管理员提醒缺用户 id 报 Internal。后台概览的 `ledger_drift_accounts` 仍现算（`Ledger.CheckDrift`）。后台概览重算一次固定 12 条 SQL（各属主一条聚合读），不随用户、套餐数变；守卫 `internal/app/report_stmt_pg_test.go`（全栈真 PG，先删 30 秒短缓存再量，2026-11-13 批 6.2）。
- 加或改一项检查：属主 repo/service 写只读方法与 PG 用例（造一条违例计数 +1、样例里有它，正常数据不加），`integrityChecks()` 登记代号与中文名，前端 `screens/dash/model.ts` 的 `INTEGRITY_CHECKS` 同步，运维手册 `panel/deploy/RUNBOOK.md` 第 16 章补一节（是什么、只读确认、处理、修好之后）。代号一改等于换一项新检查。

## 营收报表调整

- `revenue_report_adjustments` 只追加；冲正 = 新插一行、金额取反、生效日同原行；表上 `reversal_of` 唯一。业务规则在 `service/adjustments.go`（`LockAdjustment` 咨询锁、`HasReversal`）；幂等在 HTTP 中间件，表上不存幂等键（迁移 00032）。
- 登记/冲正与审计同事务：`audit.Write` 动作为 `revenue.adjustment.create` / `revenue.adjustment.reverse`。

## 上线清单（2026-11-02）

- `GET /v1/dashboard/setup`（`report/service/setup.go` 的 `SetupChecklist`，handler `setup`）：把「还没配好」的配置列出来。十项分三档：必做（支付渠道、在售套餐、节点）、建议（邮件、订阅域名、数据库备份）、可选（站点名、主域名、Telegram、注册人机验证；主域名没填会回落配置的 public_base_url，不影响使用；站点名留着默认 Pandora 也能运营，用户 11-02 定不改）；`done` 与 `total` 只数必做与建议。数据全部经属主 service 的只读读取：settings 的 `Site` / `MailConfigured` / `Telegram` / `SignupCaptchaProvider`、payment 的 `ListProviders`、catalog 的 `ListPlans`（`Deps.Plans`）、subscription 的 `AdminDomainConfig`、node 的 `ReportNodeCounts`，备份读 `probeBackup`；report 不读别人的表。
- 单项读失败只把这一项标 `unknown`，不让整份清单失败（`TestSetupChecklistOneFailureDoesNotSinkTheList`）。备份目录配了但面板读不到也是 `unknown`，不是 `todo`：沙箱读不到不代表备份没跑（`TestSetupChecklistUnreadableBackupDirIsNotReportedAsMissing`）。
- 站点名「没改」的判据是等于缺省 `Pandora`；这个常量在 settings 里未导出，report 的 `setup.go` 里留了同值的 `defaultSiteName`，settings 改缺省时要同改。
- `module` / `tab` 与前端 `admin/modules.ts` 的登记同口径（11-10 起：支付渠道 `payment/providers`、节点 `servers`、订阅域名 `subscription`、注册人机验证 `users/signup`、上线清单自己在 `system/setup`），前端 `itemPath` 对不认识的模块不画链接。
- 加一项检查：在 `SetupChecklist` 里按现有写法加一段（要新端口就加进对应的 Deps 接口与 `fakePorts`），`module`/`tab` 写后台页面地址（前端 `modulePath`），同步前端 `dev/mock/admin/dash.ts` 的假数据与 `screens/setup` 的说明。前端页面在 `screens/setup/`，仪表盘顶部的提示在 `screens/dash/SetupHint.tsx`。

## 系统状态的运维看板类组件（G9，2026-11-04）
- 系统状态现在共 15 个组件（11-10 加 `task_queues`，见下「系统健康补缺」；11-11 加 `geo_db`「IP 归属地库」，见 module-node-ipintel.md「IP 归属地库分层兜底」），`node_access` 是节点访问留证健康（11-05，见 module-access 规则）。
- `GET` 系统状态在原来的 8 个组件之后多 4 个（`service/system_extra.go`），告警就在仪表盘「系统状态」卡里（非 ok 的排前面），不另发外部通知（用户 11-04 定「通知在面板里就行」；11-10 起 down 的组件另进后台告警中心，仍不发 Telegram，见下）：`disk`（根分区与备份目录所在分区取最紧的，≥80% 告警、≥90% 不可用）、`jobs`（用数据巡检最近一次的时间当后台定时作业的探针：>90 分钟告警、>6 小时不可用）、`subscription_pull`（订阅拉取日志最近一条 >12 小时告警，只告警不判不可用）、`tls_certs`（对官网、订阅域名分组、通信域名逐个 443 握手看叶子证书剩几天，<14 天告警、<3 天或连不上不可用；挡在前面的 CDN 证书也算，用户看到的就是它；进程内缓存 1 小时；域名清单由 app 的 `reportDomains` 适配 settings 与 subscription，最多 12 个）。读不到或没数据一律 `unknown`，不影响整体 `degraded`。
- 磁盘读数用 `statfs` 变量（测试替换，`system_extra_test.go` 的 `init` 让它默认读不到，别的用例不依赖跑测试那台机器的盘）。新增组件要同步前端 `dash/api.ts` 的 schema、`dash/system.ts` 的名字与指标、假后端 `dev/mock/admin/dash.ts`，以及 `service/system_alerts.go` 的 `componentNames`（告警标题用，`TestComponentNamesCoverAll` 守着）。

## 系统健康补缺（2026-11-10 第 4 批，迁移 00133）
- 共 14 个组件，第 11 个是 `task_queues`（`service/system_queues.go`，排在 `jobs` 之后）：可选端口 `Deps.Queues`（`TaskQueues`，app 的 `report_queues.go` 用 `asynq.Inspector` 读 critical / default / low 三个队列与 worker 心跳；Inspector 在 `buildServices` 建一份，worker 的队列指标共用，随 `services.close` 关）。没有 worker 或最老一条待处理等了 ≥30 分钟为 down；≥5 分钟、有队列暂停、有在等重试、当天（UTC）有失败为 warn；死信（archived，asynq 留 90 天）只展示不判定。
- `mail` / `telegram` 多 `failed_24h`、`sent_24h`、`oldest_wait_minutes`、`sent_p50_seconds`、`sent_p95_seconds`（notify 的 `DeliveryCountsByChannel(ctx, now)`，一条 SQL；等待与耗时排除营销模板 `marketingCodes()`，群发排最后是设计）：非营销最老一条排队 ≥2 小时 down、≥30 分钟 warn，有在重试 warn；失败数只展示（地址写错的永久失败也在里面）。
- `tls_certs` 先解析再握手（`probeHost`，测试替换），`metrics.hosts` 逐域名给 `host / addresses / days_left / error`；有域名解析不到为 down（原因「域名解析不到：…」），连不上照旧 warn。
- 自动进告警中心：serve 里 `RunSystemAlerts` 启动 1 分钟后、之后每 5 分钟现算一次系统状态（不走缓存），down 的组件经 notify 的 `RaiseSystemAlert` 落一条（来源 `system`、级别严重、去重键 `system:<组件>:<UTC 日>`，持续不可用只加次数），只进告警中心、不发 Telegram；warn 不报。放 serve 不放 worker：worker 停了正是要报的事。
- 自动收口（11-10）：同一轮里回到 ok / warn 的组件经 notify 的 `ResolveSystemAlerts` 把它还开着的 system 告警收口（`acked_at` 置上、正文加「（已自动恢复）」、去重键改成 `…:resolved:<秒>`，同一天再坏会新开一条），只推一次告警实时事件、不写审计；unknown 不算恢复。没有迁移。真实路径守卫 `internal/app/system_alert_path_pg_test.go`（真库里停掉 miniredis 再恢复）。

- `GET /v1/dashboard/sales`（`report/service/sales.go` 的 `SalesInsight`，缓存 30 秒；11-05）：`days` 7 / 30 / 90（缺省 30，其余 422）。销售拆分经 order 的 `SalesBreakdown`（`orders` 里 paid / fulfilled、kind 为 new / renewal / upgrade、paid_at 在窗口内，按类型与按套餐——一单多行时按行金额占比分摊实付，名称取订单行快照），到期前瞻经 subscription 的 `ExpiringLive`（生效订阅未来 30 天内到期）加 order 的 `LastPaidAmounts`（每份订阅最近一笔新购或续费的实付）；报表不读别人的表。金额一律整数分。`overview.nodes.online_users` 是此刻在线用户数（node 的 `ReportNodeCounts`，设备识别窗口内有在线来源的订阅去重）。

- 用户时间线（11-05，V-82）：`audit/service/timeline.go` 的 `Timeline` 取「操作者是该用户，或对象是该用户（`resource_type='user'`）」的事件，类别按动作前缀归并（`timelinePrefixes`，admin 类按 `actor_kind='admin'`），排除 `subscription.fetch`；路由 `GET /v1/users/:id/timeline`（只要登录，不要重认证）；来源 IP 口径同审计列表（用户 10-21 定读取不记）。加新的用户侧动作时，动作代号要进 `security/logic.ts` 的中文名表，并想清楚它归哪个类别（不在任何前缀里就只出现在「全部」）。

## 批 3 诊断摘要（2026-11-12，未部署）
- 新增管理员只读 `GET /v1/system/diagnostics`：report 的 `Diagnostics` 合并 serve 注入的 `RuntimeDiagnostics` 与现有系统状态聚合。每项带 section/key/label/value/unit/source/state；失败、未采集用 unknown，不用 0。
- app 的 `reportRuntime` 从既有 Prometheus registry 白名单聚合，绝不返回路由标签、地址、身份或任务正文。HTTP P50/P95/P99 是进程启动后累计 histogram 桶内插值；最高桶以外只给下界，不是最近一分钟的精确统计。活跃请求含 SSE；SSE 结束后才计入耗时。
- 前端沿用系统状态卡，增加诊断抽屉入口、重新采样和复制；不改布局。worker 增加短 TTL 的任务耗时快照和 asynq 调度条目逾期，节点增当前会话能力/计算代次/名单出队到匹配成功回执耗时与服务器生命周期聚合。没有协议采样时间戳的端到端流量上报延迟仍明确未采集，不拿接收时刻冒充。
- 巡检共十二项：新增三项为 subscription_no_serving_node、plan_name_traffic_mismatch 和 `node_retired_runtime`（node 属主，只读查退役节点的运行状态、原因、原因节点和时间；00144 CHECK 不替代巡检需求）。三条新巡检都只报警、不改数据。
- 第十三项 `server_offline_long`「服务器长时间离线」（2026-11-14，node 属主 `CheckLongOfflineServers` / `repo.LongOfflineServerRows`）：状态 ready、名下有在役节点、心跳早于 now − `ServerOfflineAlertAfter`（30 分钟）或从没心跳过的服务器；维护中、排空中、只有草稿节点的不算；样例是服务器 id（离线最久的在前）。只报警、不改状态，走巡检原有告警规则（台数变多才发）。前端 `INTEGRITY_CHECKS` 去处 `servers`，运维手册第 16 章有一节。守卫 `node/service/integrity_pg_test.go` 的 `TestCheckLongOfflineServersPG`（去掉在役节点条件会变红）。
- worker 快照还要求 At 不早于 Inspector 当前进程 Started，避免相同 host/pid 快速复用后读到上一进程样本；过期、未来时间或 JSON 坏掉都算覆盖缺失。
