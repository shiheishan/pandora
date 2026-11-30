---
paths:
  - "panel/internal/module/access/**"
  - "panel/internal/module/node/service/access.go"
---

# access 模块：节点访问留证入账

设计与分片见 `docs/pdnd-access-log.md`；节点端是 `pdnd/access`（记录器）与 `pdnd/node/access_report.go`（上报）。

- 原则：节点只如实上报事实，面板入账**不丢连接数、失败数、分钟，也不判断人**；判断与报告以后在面板里基于入库数据做。唯一的并入例外是自家中转（下一条）。
- 自家中转合并（2026-11-22，`service/relay.go`，用户定占位 0.0.0.0）：入账时来源属于自家机器的桶，`src` 换成占位地址 `RelaySrc`（0.0.0.0）再合并进同键行，行数不随我们中转机数量（AWS 日抛、入口机）膨胀；连接数、失败数、分钟、首末时间照加。判定「自家」：同一份上报里某来源服务了 ≥20 个不同 `node_uid`（`relayMinUsers`），或经 `OwnAddr` 端口（`UseOwnAddr`，app 接 security 的 `IsOwnAddr`：服务器表地址 + 自己的机器前缀）认定；登记查询进程内缓存 5 分钟、出错按「不是」处理且不缓存。真用户来源、历史行不动；读出时 identity 把 0.0.0.0 显示成「自家中转」且不发明文令牌。真实中转地址不丢，记在 `access_relay_daily`（迁移 00168，每（日、服务器、中转 IP）一行：连接数、失败数、首末时间、活跃分钟，不带账号目标端口，保留 90 天，`PurgeRelay`），入账同事务由 `UpsertRelay` 写；历史行用库函数 `access_relay_backfill(日, 阈值, 自家网段[])` 逐日回填并合并（幂等，Down 会丢这张表）。守卫 `relay_pg_test.go`、`relay_record_pg_test.go`（含回填函数）、identity `TestPGUserNodeAccessRelayPlaceholderHasNoToken`。
- 旧日打包（2026-11-22，迁移 00169，用户定：不丢任何明细，只换存法）：最近 `PackHotDays`（3，含今天）天的行留在热表 `access_daily`（入账只写它，迟到的旧窗口也先落这里）；更早的日子由 `access/task` 的 `access:pack`（每天 04:12，`service/pack_run.go` 的 `PackOld`）按（账号, 日）一个事务打包：`DELETE … RETURNING` 取走原行 → 与已有块合并 → `encodePack` 编码 → `verifyPack` 解开逐字段比对（不过整个单元回滚）→ 写 `access_packed_daily`。块格式在 `service/pack.go`（首字节版本号；列式、变长整数、来源去重、flate 压缩），无损：目标、端口、来源、连接数、失败数、首末时间（微秒）、活跃分钟原样还原；真实数据一天 30 万行约 70 MB（含索引）压成约 5 MB。读（`ListDaily`）把热表前 offset+limit 行与范围内解开的块合并排序再分页，来源/目标筛选在内存里做；缺口查询用块上的 `origin_ids`，不必解块。块没有 SQL 可读性：要查明细只能走面板或 `decodePack`；Down 删表会丢已打包日子的明细。打完后 `access_daily` 文件不会自动缩小，要靠一次 `VACUUM FULL`（锁表、须挑时间）。守卫 `pack_test.go`（往返、坏块、合并）、`pack_pg_test.go`（打包前后读出一致、筛选与分页、缺口、迟到重打包、保留期）。
- 通道：`node.proto` 的 `AccessReport` / `AccessAck`，特性 `access_v1`。面板只有装配了入账端口（`nodeSvc.UseAccess`）才在会话里协商它；没协商的流发来的上报被忽略。
- 幂等键是（服务器，窗口起止），不是 report_id：节点重启后同一批窗口可能装进不同的 report_id。已登记过的窗口整个跳过。回 ack 的规则：入账成功或上报本身不合规（`ErrReportInvalid`）都回；临时失败不回，节点 2 分钟后按同一游标重发。
- 校验（`IngestAccess`）：整份不合规直接拒（窗口时间不对、长于 2 小时、比 35 天更旧、比面板快 10 分钟以上、超过 64 个窗口或 20000 个桶）；单个桶不合规（用户号、来源、连接数、目标、网络取值不对）跳过并计数，能修的（失败数超过连接数、首末颠倒、文本超长）修正不丢。
- 日汇总按窗口结束前一纳秒所在的 UTC 日归档，与节点端文件同口径；来源 IP 存完整地址（不并 /64；自家中转除外，见上），目标不合并。`node_uid` 是名单里的订阅整数号，换成账号走 subscription。
- 表：`access_windows`（去重，保留 35 天，须不短于节点本地 30 天）、`access_daily`（保留 90 天，热表）、`access_packed_daily`（保留 90 天，旧日打包）、`access_relay_daily`（保留 90 天）、`access_gaps`（保留 90 天；迁移 00101 去掉了到窗口的外键，不再随窗口级联删除）、`access_status`。保留期清理是 `access/task` 的 `retention:access`（每天 03:52，`service/retention.go` 的 `PurgeRetention` 按表分批删，守卫 `retention_pg_test.go`）。
- 分流规则审计（pdnd 批 1e，迁移 00178，特性 `audit_v1`，`service/audit.go`、`repo/audit.go`）：只有审计编号与次数，不收访问目标。`audit_names` 归 access：审计名登记（1–32 字、去首尾空白、不分大小写唯一），编号稳定，node 保存分流规则时经 `EnsureAuditNames` 把名字换成编号写 `node_routes.audit_id`（`node_routes` 整组替换，行 id 不能当编号）。`IngestAudit` 按（服务器, report_id）登记 `audit_reports`（保留 35 天，只为去重）后把命中累加进面板收到那天（UTC）的 `audit_daily`（每（订阅 uid, 日, 编号, 服务器）一行，保留 90 天），同一事务；重发不重复计数，登记表里没有的编号由 JOIN 丢弃，整份不合规（无 report_id、超 64 字、超 1 万条）回 `ErrAuditInvalid`（会话仍回 ack，不让节点死循环重发），单条坏的跳过。读：`AuditDaysForUIDs`（用户详情，identity 经 `OpsAuditHits` 端口按账号的订阅 uid 读）与 `AuditRules`（安全中心，每个名字的总数、涉及订阅数、前 10 个订阅；app 的 `guardAudit` 把 uid 换成账号）；天数 1–90。守卫 `audit_pg_test.go`。
- 告警：`access/task` 的 `access:health` 每 10 分钟跑 `service/health.go` 的 `EvaluateHealth`，读 `access_status`：超过 6 小时没上报（超过 7 天视为已下线不再提）、或记不全（`lost_disk`/`write_errors` 大于 0）→ 经 `AlertSender` 端口（app 层适配到 notify 的管理员群组）发出，去重键含事件标识（同一次事件只发一次）。服务器名经 `ServerNamer`（node service 的 `ServerNames`）取，查不到退回 id 前 8 位。守卫 `service/health_test.go`。
- 面板内告警（11-05，用户定：暂不配 Telegram 管理员群组，只通知到面板）：仪表盘「系统状态」多一行 `node_access`「节点访问留证」（report 的 `accessComponent`，端口 `AccessHealth` 由 app 的 `reportAccess` 适配到 `access/service` 的 `CurrentIssues`，与外发告警同一套判断）；只会是 ok / warn，消息带服务器名。群组配了以后外发告警照常，两路并存。
- 守卫：`service/service_pg_test.go`（幂等、合并、归档日、无效桶、拒收、仅 stats），`node/service/session_access_test.go`（协商与 ack 规则）。
- 读（切片 3）：access 只提供 `ListDaily`（按节点用户号、UTC 日期范围 ≤ 31 天、精确来源、目标包含匹配；缺口只带这个账号用过的服务器）。账号到节点用户号的对应、打码与审计在 identity：`GET /v1/users/:id/node-access`（`identity/service/node_access.go`），用户的全部订阅（含到期、停用）经 subscription 的 `NodeUIDsByUser`。来源 IP 只给打码串和「显示」令牌，明文走溯源总览同一套 `/v1/trace/reveal`（那里写 `security.source_ip_viewed`）；每次查询先写 `security.node_access_viewed`（只记账号、日期范围、返回条数、是否带筛选，不记 IP 与目标），审计写不进去就不给数据。注意：这是用户 11-04 确认的隐私默认值，与访问日志、画像读取不记审计（10-21）不同，不要照那个口径去掉。
- 前端：用户详情的「节点访问」页签（`frontend/src/admin/screens/users/NodeAccessTab.tsx`，纯函数 `nodeAccess.ts`，假后端 `dev/mock/admin/users-node-access.ts`）：时间范围分段（今天 / 近 3 / 7 / 31 天，按 UTC 日）+ 目标搜索，表列 日期 / 目标 / 来源（打码，「显示」走 `useTraceReveal`）/ 连接 / 失败 / 最近；缺口合并成一条 Callout 说明「这段时间记录不完整」。查询不自动重取（每次查询后端都写审计）。
- 活跃分钟（11-05 迁移 00103，11-10 迁移 00141 换存法）：`access_daily.minutes bytea` 记当天（UTC）哪几分钟有过这条连接，同键重复的桶合并进同一行、只留分钟不留逐桶明细。存法是升序的大端 uint16 分钟序号、每个 2 字节（多数行一天只活跃几分钟，比原来固定 180 字节的 `bit(1440)` 小一个数量级）。入账在 `service/minutes.go` 先在内存位图里标（跨度超过 10 分钟只标首末两格）再编成列表（`bitmap.list`），`UpsertDaily` 用库函数 `access_minutes_union` 取并集；读出整理成区间（`SpansFromMinutes`），`GET /v1/users/:id/node-access` 每行多 `active: [[起,止],…]`（UTC 分钟序号），前端「活跃时段」列按本地时区显示（`activeText`）；00103 之前入账的旧行列表为空，前端退回显示首末时间。
- 日汇总的存法（11-10，迁移 00141，用户要求压体积、内容与保留期不变）：
  - `(server_id, inbound)` 不逐行存，换成字典表 `access_origins` 的整数号 `origin_id`；`UpsertDaily` 先补登记缺的（已有的不写），再连字典表写入，写入行数对不上就整笔失败（留证不许悄悄丢）。读取连回字典表，service 以上的形状没变。字典表不清孤儿：`access_status` 本来就永久以 RESTRICT 引用服务器，行为不变。
  - `network` 存成 `udp boolean`，读出时换回 `tcp` / `udp`。
  - 主键是 `(node_uid, day, origin_id, src, dst, port, udp)`：既是合并键也是账号时间线的读取路径，不要再建含 `last_at` 的索引（每次合并都改它，索引会越用越胀——旧的 `access_daily_uid_idx` 线上 44 万行胀到 115 MB）。流键用真实列、不用哈希：`dst` 是用户可控的，哈希相撞会把两条证据并成一条。
  - 没有按 `src` 单独查的路径（读取一律带 `node_uid`），所以没有 src 索引；以后要「某来源 IP 干过什么」再按那时的查询加。
  - 本机同分布 44.5 万行实测：246 MB → 96 MB（线上带膨胀是 373 MB）；迁移整表重写 3.6 秒，Up → Down 内容校验一致。
