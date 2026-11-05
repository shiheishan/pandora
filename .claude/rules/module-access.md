---
paths:
  - "panel/internal/module/access/**"
  - "panel/internal/module/node/service/access.go"
---

# access 模块：节点访问留证入账

设计与分片见 `docs/pdnd-access-log.md`；节点端是 `pdnd/access`（记录器）与 `pdnd/node/access_report.go`（上报）。

- 原则：节点只如实上报事实，面板入账**不丢东西、不判断**；判断与报告以后在面板里基于入库数据做。
- 通道：`node.proto` 的 `AccessReport` / `AccessAck`，特性 `access_v1`。面板只有装配了入账端口（`nodeSvc.UseAccess`）才在会话里协商它；没协商的流发来的上报被忽略。
- 幂等键是（服务器，窗口起止），不是 report_id：节点重启后同一批窗口可能装进不同的 report_id。已登记过的窗口整个跳过。回 ack 的规则：入账成功或上报本身不合规（`ErrReportInvalid`）都回；临时失败不回，节点 2 分钟后按同一游标重发。
- 校验（`IngestAccess`）：整份不合规直接拒（窗口时间不对、长于 2 小时、比 35 天更旧、比面板快 10 分钟以上、超过 64 个窗口或 20000 个桶）；单个桶不合规（用户号、来源、连接数、目标、网络取值不对）跳过并计数，能修的（失败数超过连接数、首末颠倒、文本超长）修正不丢。
- 日汇总按窗口结束前一纳秒所在的 UTC 日归档，与节点端文件同口径；来源 IP 存完整地址（不并 /64），目标不合并。`node_uid` 是名单里的订阅整数号，换成账号走 subscription。
- 表：`access_windows`（去重，保留 35 天，须不短于节点本地 30 天）、`access_daily`（保留 90 天）、`access_gaps`（保留 90 天；迁移 00101 去掉了到窗口的外键，不再随窗口级联删除）、`access_status`。保留期清理是 `access/task` 的 `retention:access`（每天 03:52，`service/retention.go` 的 `PurgeRetention` 按表分批删，守卫 `retention_pg_test.go`）。
- 告警：`access/task` 的 `access:health` 每 10 分钟跑 `service/health.go` 的 `EvaluateHealth`，读 `access_status`：超过 6 小时没上报（超过 7 天视为已下线不再提）、或记不全（`lost_disk`/`write_errors` 大于 0）→ 经 `AlertSender` 端口（app 层适配到 notify 的管理员群组）发出，去重键含事件标识（同一次事件只发一次）。服务器名经 `ServerNamer`（node service 的 `ServerNames`）取，查不到退回 id 前 8 位。守卫 `service/health_test.go`。
- 面板内告警（11-05，用户定：暂不配 Telegram 管理员群组，只通知到面板）：仪表盘「系统状态」多一行 `node_access`「节点访问留证」（report 的 `accessComponent`，端口 `AccessHealth` 由 app 的 `reportAccess` 适配到 `access/service` 的 `CurrentIssues`，与外发告警同一套判断）；只会是 ok / warn，消息带服务器名。群组配了以后外发告警照常，两路并存。
- 守卫：`service/service_pg_test.go`（幂等、合并、归档日、无效桶、拒收、仅 stats），`node/service/session_access_test.go`（协商与 ack 规则）。
- 读（切片 3）：access 只提供 `ListDaily`（按节点用户号、UTC 日期范围 ≤ 31 天、精确来源、目标包含匹配；缺口只带这个账号用过的服务器）。账号到节点用户号的对应、打码与审计在 identity：`GET /v1/users/:id/node-access`（`identity/service/node_access.go`），用户的全部订阅（含到期、停用）经 subscription 的 `NodeUIDsByUser`。来源 IP 只给打码串和「显示」令牌，明文走溯源总览同一套 `/v1/trace/reveal`（那里写 `security.source_ip_viewed`）；每次查询先写 `security.node_access_viewed`（只记账号、日期范围、返回条数、是否带筛选，不记 IP 与目标），审计写不进去就不给数据。注意：这是用户 11-04 确认的隐私默认值，与访问日志、画像读取不记审计（10-21）不同，不要照那个口径去掉。
- 前端：用户详情的「节点访问」页签（`frontend/src/admin/screens/users/NodeAccessTab.tsx`，纯函数 `nodeAccess.ts`，假后端 `dev/mock/admin/users-node-access.ts`）：时间范围分段（今天 / 近 3 / 7 / 31 天，按 UTC 日）+ 目标搜索，表列 日期 / 目标 / 来源（打码，「显示」走 `useTraceReveal`）/ 连接 / 失败 / 最近；缺口合并成一条 Callout 说明「这段时间记录不完整」。查询不自动重取（每次查询后端都写审计）。
- 活跃分钟（11-05，迁移 00103）：`access_daily.minutes bit(1440)` 记当天（UTC）哪几分钟有过这条连接，同键重复的桶合并进同一行、只留分钟不留逐桶明细（固定 180 字节）。入账在 `service/minutes.go` 把桶首末时间标进位图（跨度超过 10 分钟只标首末两格），`UpsertDaily` 用 `|` 合并；读出整理成区间（`SpansFromBits`），`GET /v1/users/:id/node-access` 每行多 `active: [[起,止],…]`（UTC 分钟序号），前端「活跃时段」列按本地时区显示（`activeText`）；迁移前的旧行位图全 0，前端退回显示首末时间。
