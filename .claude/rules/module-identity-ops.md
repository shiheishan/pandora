---
paths:
  - "panel/internal/module/identity/service/admin_filter*"
  - "panel/internal/module/identity/service/admin_sort*"
  - "panel/internal/module/identity/service/filter_json*"
  - "panel/internal/module/identity/service/ops_*"
  - "panel/internal/module/identity/service/trace*"
  - "panel/internal/module/identity/service/rings*"
  - "panel/internal/module/identity/service/device_probe*"
  - "panel/internal/module/identity/handler/ops_*"
  - "panel/internal/module/identity/handler/trace*"
  - "panel/internal/module/identity/handler/rings*"
  - "panel/internal/module/identity/handler/overseas*"
  - "panel/internal/module/identity/handler/access_export*"
  - "panel/internal/module/identity/handler/invitees*"
  - "panel/internal/module/identity/handler/users_filter*"
  - "panel/internal/module/identity/repo/users_filter*"
  - "panel/internal/module/identity/repo/device_probes*"
  - "panel/internal/module/identity/repo/ops_*"
---

# 后台用户筛选、溯源与风控

> 从 `module-identity.md` 拆出的小节，文字未改。其余规则在 `module-identity.md`；完整原文见 `docs/rules-history/`。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 后台用户列表的筛选、排序、批量运营共用筛选、下线名单 → `module-identity-ops-filter.md`（`service/admin_filter*`、`admin_sort*`、`filter_json*`、`handler/invitees*`、`users_filter*`）
> - 风控聚类共用出口、境外注册观察、设备特征与关联团伙 → `module-identity-ops-risk.md`（`service/device_probe*`、`rings*`、`ops_risk*`、`ops_overseas*`、`handler/rings*`、`overseas*`）

## 溯源总览（2026-10-20）
- 读服务在 `service/trace.go`（编排）与 `trace_merge.go`（纯函数），类型在 `trace_types.go`；两路数据：审计经 `auditOps.TraceIPs` / `TraceUsers`，拉取日志经端口 `TraceFetches`（subscription 实现，`UseTraceFetches` 注入，`MissingPorts` 会列）。两路 HMAC 盐不同，按解封后的明文（`normTraceIP`）合并，不比哈希。
- IP 排行：两路各取头部 `TraceScanIPs`（5000），拉取一路额外带回审计头部 200 个 IP，审计一路再补拉取头部 200 个里缺的（`Limit 0` + `ExtraIPs`）；任一路独立 IP 数超过 5000 时概览的独立 IP 数是估算（`DistinctIPsApprox`）。UA 种类两路相加不去重；关联账号每路明细最多 20 个，超了 `AccountsCapped`。
- 账号排行：缺省按关联 IP（两路 IP 合并去重）；共用 IP 只在各自一路内判断再按明文去重；按「机房命中」排时只在关联 IP 选出的候选里重排。
- IP 只给打码串（`maskIP`：IPv4 `a.b.*.*`，IPv6 前两段加 `:*`，前端 `users/RiskTab.tsx` 的 `maskIp` 同口径）与「显示」令牌：`base64url(Seal("unix|ip", AAD "identity.trace_reveal:"+管理员 id))`，2 小时有效，换管理员解不开。`TraceReveal` 先写 `security.source_ip_viewed`（`data.view = trace`，`data.filter` 里是 `masked` 与 `ip_hash`：`traceAuditIPHash`，与审计 ip_hash 同口径）再返回明文，审计写不进去就不给明文；令牌失效（篡改、过期、别的管理员签发）回 422 `fields.token`、不写审计。用例在 `trace_reveal_test.go`（假 auditOps）与 `trace_reveal_pg_test.go`。
- 路由 `GET /v1/trace/{ips,subscribers,accounts,reveal}` 挂在后台安全页同组，只要 `RequireAuth`；window / sort 的取值在 service 校验（422 `fields.window` / `fields.sort`）。
- 客户端排行 `GET /v1/trace/clients`（2026-11-10 第 3 批，`service/trace_clients.go`、`handler/trace_clients.go`）：经端口 `TraceFetches.TraceFetchClients`（subscription 一条 SQL，`GROUPING SETS ((ua_family), (result))`）按客户端家族、按返回结果各汇总次数、失败、来源 IP 数、账号数（行内去重）；只收 24h、7d，30d 回 422「客户端排行最多看 7 天」（两组去重计数在整表上会顶到语句超时）。只有统计、没有 IP，不写审计。

- 订阅类型汇总：`/trace/clients` 多一张 `kinds`（key `reseller` / `retail`，同一条 SQL 的第三个 GROUPING SET，按 `subscriptions.reseller` 分；没认出令牌的请求算零售那一栏，只有汇总、没有逐 IP）。
- 操作排行 `GET /v1/trace/actions`（`service/trace_actions.go`、`handler/trace_actions.go`，经 `auditOps.TraceActions`）：用户关键操作按类型（登录成功、登录失败、注册、换链接、改密、下单、支付）合计，加操作最多的前 200 个来源 IP（打码 + 「显示」令牌，同上）；只算 actor_kind 为 user / anonymous 且排除运维。**支付算下单时的真实 IP**：`payment.succeeded` 是支付商回调写的（来源是支付商），按订单号回挂到同订单的 `order.created` / `balance.topup_created` 行的 IP；挂不上的（后台、分销代开）不进来源表，只计 `unmatched_payments`。不新增动作、表、迁移。

- 加入名单 `POST /v1/trace/rules`（`service/trace_rules.go`、`handler/trace_rules.go`）：只收「显示」令牌 `token` 加 `action`（deny / allow）、`scope`、`note`、`reason`、`expires_minutes`；服务端 `openTraceToken` 取明文 IP（令牌失效回 422 `fields.token`），经端口 `TraceRules`（`UseTraceRules` 注入，`MissingPorts` 会列；`app/adapters.go` 的 `traceRulesAdapter` 调 security 的 `AddRules`，校验、审计 `guard.rule_add`、快照刷新照旧）写防御名单，明文不回前端、不写 `source_ip_viewed`。**拦截不收本机、内网、链路本地、未指定、组播地址**（`publicSource`，422 `fields.action`）；放行不限；已在名单回 `existing: true`。**自家地址也不能拦**（用户 11-20 定：自家机器可能被别人借用，所以只统计、不手动拦）：端口 `TraceRules.IsOwnIP` → security 的 `IsOwnAddr`（`servers` 表公网地址经 node 的 `DefenseInfraAddrs`，加「自己的机器」标记网段），命中回 422 `fields.action`，读失败也不放行拦截；放行与统计不受影响，自家来源照常进排行。守卫 `trace_rules_pg_test.go`（已做红绿对照）。

## 后台安全读路径（`service/ops_*.go`）

- 访问明细 `AccessLog`：按账号筛选时给 audit 传 `TargetActions: [auditsvc.ActionLoginFailed]`，冲着这个账号的匿名登录失败也列出；匿名登录失败的被试账号由 `accessTarget` 取（操作者为空、动作 `user.login_failed`、对象 user），放进 `TargetUserID` / `TargetUserEmail`，与操作人邮箱同一次 `Emails` 查完；别的匿名事件（如 `session.refresh_reuse`）不挂到人身上。登录失败的动作代号只有 audit service 的 `ActionLoginFailed` 一份（auth 写、identity 读都用它）。访问分类 login 含 `user.login`（及 `user.login_failed`）、`auth.quick_login`、`auth.mail_link_login`（`accessCategoryRules`，假后端 `CATEGORY_RULES` 同步），「看登录记录」才不漏快捷登录与邮件链接登录。守卫 `ops_access_test.go` 的 `TestAccessTarget`、`ops_risk_pg_test.go` 的 `TestPGAccessLog`。
- 用户画像 `UserProfile`：每个 IP 读时 `locate` 出归属地与网络类型；近 90 天与别的账号共用（`Accounts > 1`）时按 `clusterRisk` 给 `Risk`（与风控聚类同一条规则），顶层 `Risk` 取最高一档（`higherRisk`）。`users.risk_level` 列从没有代码写，10-21 迁移 00067 删列。
- 访问明细导出 `GET /v1/access-log/export`（2026-11-10 第 3 批，`service/ops_access_export.go`、`handler/access_export.go`）：与列表同一套筛选（category、outcome、ip、user），service 按 200 一页循环 `AccessLog` 取到 `AccessExportMax`（5000）行为止，交出前写审计 `security.access_exported`（对象类型 `access_log`，`data` 记非空的筛选键与行数）；审计写不进去就不交出（导出带明文来源 IP）。CSV 列：时间（UTC）、分类、动作、结果、来源 IP、归属地、网络类型、账号、账号 ID、被试账号、客户端，文字格过 `CSVCell`。只要登录，不挂幂等。守卫 `handler/access_export_test.go`、`service/ops_access_export_pg_test.go`。
- 读访问明细、聚类列表、画像**不记** `security.source_ip_viewed`（用户 10-21 定：访问日志 5 秒轮询会把审计刷满；代价是事后查不到谁翻看过用户 IP）。只有溯源总览「显示」明文 IP 记（见上一节 `TraceReveal`）。守卫 `ops_risk_pg_test.go` 断言读画像后计数为 0。
- 给用户端看的邮箱打码只有 `MaskEmail`（`invite.go`）一套：邀请记录与 commission 的佣金来源（`From`）都经它；已注销账号的占位邮箱（`DeletedEmail`，`reservedEmail` 判）写「已注销的账号」（`DeletedAccountLabel`），用户端不露占位邮箱、也不给别人的短 id（后台另写「已注销 #短id」）。notify 的管理员群组提醒与 report 的流量排行各有自己的后台打码，不给用户看。
