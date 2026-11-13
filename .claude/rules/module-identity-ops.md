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

## 后台用户列表的筛选（2026-11-07）
- `GET /v1/users` 的筛选只收一个 `filter` 参数（JSON，≤4096 字节，`service/filter_json.go` 的 `ParseUserFilter`，批量运营与群发邮件的 handler 也调它；`DisallowUnknownFields`、只收一个 JSON 值，格式不对 422 `fields.filter`）；分页另走 `limit` / `offset`（`pagination.Parse`）。旧的 `q` / `status` / `group_id` / `sub_state` 散参数已删（不留双轨）。键：`q`（邮箱、显示名片段或用户 id）、`status`（数组）、`group_id`（uuid 或 none）、`sub_state`（经 subscription 端口圈人）、`email_verified`、`email_domain`、`created_from` / `created_to`、`last_login_from` / `last_login_to`（RFC 3339，区间 [from, to)）、`never_logged_in`、`has_referrer`、`referrer`（邀请人邮箱片段或 id）、`invitees_min`、`has_note`、`note`。
- 不选账号状态时列表不含已注销（2026-11-12 二次升级批 2）：`ListUsers` 在 `Statuses` 为空且不是按 id 精确查（`ExactID`）时套 `liveStatuses()`（active / suspended / banned），与批量运营 `bulkQuery` 的缺省是同一个函数，所以列表「全部」与批量预览人数相同；选「已注销」或粘贴用户 id 照常能看到。守卫 `service/admin_list_deleted_pg_test.go`、`ops_bulk_parity_pg_test.go` 的 `TestPGBulkNeverMatchesDeleted`。
- 校验在 `service/admin_filter.go` 的 `userListQuery`：文字 ≤200 字、域名只收小写字母数字点短横线、`invitees_min` 0–1000000、起止要 from < to；互相矛盾的组合（从没登录过 + 登录时间、没有邀请人 + 邀请人内容、没有备注 + 备注内容）422 并标到对应字段。所有 LIKE 经 `db.ContainsPattern` 转义（`%` `_` 当字面量）。
- 身份类条件落在 `repo.IdentityCond`（`repo/users_filter.go`）：邀请关系读生效视图 `effective_referrals`（后台改过邀请人的以最新一条为准）；「有备注」把只有空白的备注算没有；邀请人数用 `GROUP BY referrer_user_id HAVING count(*) >= ?` 的子查询，不逐行数。
- 列表行比通用行多邀请人 `referrer`、邀请人数 `invitee_count`、后台备注 `admin_note`（`service.UserListItem`，`listUserRowResponse`）：整页用 `ReferrersOf` / `InviteeCounts` 两条 `= ANY` 批量查，与行数无关。详情另有同名的 `referrer` / `admin_note`，不在通用行里。
- 订阅与金额类条件（第 3 阶段）：`plan_id`（当前订阅的套餐）、`expire_from` / `expire_to`（当前订阅的期末，[from, to)）、`trial`（领没领过注册试用）、`balance_min` / `balance_max`（**整数分**，闭区间；JSON 里是数字不是字符串）。与 `sub_state` 合成一个 `SubFilter` 交 subscription 端口 `subIDs` 圈人，试用走 `OpsSubscriptions.TrialUserIDs`，余额走 `OpsWallets.UserIDsByBalance`（ledger；没开过户的人余额按 0 算，区间含 0 时它返回「区间外」的集合并让 identity 取反，所以不必列出全部没户的用户）。结果都是 `repo.IDSet{IDs, Exclude}` 放进 `UserListQuery.Sets`，由 `applyUserListWhere` 逐个套 `u.id = ANY(...)` 或 `NOT (...)`；以后别的模块再给用户列表加条件，也走 `Sets`，不在 identity 里读别人的表。矛盾组合 422：到期止 ≤ 起、`sub_state=none` 又带套餐 / 到期、余额为负、余额上限小于下限。
- 流量与累计付款条件（第 6 步，11-07，无迁移）：`traffic_used_min` / `traffic_used_max`（当前订阅**主流量配额行**的已用字节，闭区间，JSON 里是整数字节，上限 2^50）、`traffic_pct_min`（已用占上限的百分比下限，整数 1–1000，已用 ×100 ≥ 上限 × 百分比；**不限量的不满足**，上限 0 算已用满，超额用掉的会超过 100）、`paid_min` / `paid_max`（累计付款，**整数分**，闭区间）。「主流量配额行」= 用户当前订阅（与到期、套餐筛选同一挑法）上 `traffic.bytes` 里 `period_start` 最新、同起点 `period` 升序的第一条，与列表「本期流量」那一格同一行（`subscription/repo/ops_traffic.go`，经 `OpsSubscriptions.UserIDsByTraffic`；没有订阅或没有流量行的人不满足任何流量条件，送的量 bonus 不计入上限）。累计付款 = 已付、已履约订单的 `payable_amount` 之和，不含余额抵扣，与详情「累计实付」、导出的「累计实付」同口径（`order/repo/ops_reads.go` 的 `UserIDsByPaid`，经 `OpsOrders.UserIDsByPaid`；没订单按 0 算，区间含 0 时返回「区间外」名单并让 identity 取反，做法同余额）。校验：负数、超上限、下限大于上限、比例不在 1–1000 都 422 并标到对应字段（`checkTraffic`）。命中名单进 `UserListQuery.Sets`，批量运营四个入口自动认这些条件（审计摘要 `userFilterDigest` 共 27 个键）。守卫：`service/admin_traffic_paid_pg_test.go`（条件、排序、校验，端口用替身）；端口真实现的 SQL 在 `subscription/service/ops_traffic_pg_test.go`、`order/service/ops_paid_pg_test.go`。10 万用户库实测（11-07，WSL 本机 PG 18，7 次取中位）：流量条件 84–169 ms、累计付款 70–159 ms（对照既有 `sub_state=active` 163 ms），五项叠加 340 ms；按流量、付款排序命中全体回 422，命中约 2 万人时 69 / 56 ms。
- 排序（`GET /v1/users` 的 `sort` + `dir`，`service/admin_sort.go`）：键 `created`（缺省）、`last_login`、`expire`、`balance`、`invitees`，`traffic`（当前订阅主流量行的已用量，没有订阅的排最后，经 `OpsSubscriptions.TrafficUsed`）、`paid`（累计付款，没订单按 0、不算「没有值」，经 `OpsOrders.UserOrderStats`）、`dir` 为 `asc` / `desc`（缺省 desc；只给 `dir` 不给 `sort` 按注册时间）。`created`、`last_login` 在 SQL 里排（后者 NULLS LAST，同值按注册时间新的在前、再按 id）。`expire`、`balance`、`invitees` 的值在别的模块：先 `repo.MatchingIDs` 取全部命中的 id（上限 `sortCandidateMax` = 20000，超了 422 `fields.sort`，文案让用户缩小筛选），再用 `UserBalances` / `CurrentSubs` / `InviteeCounts` 批量读值，`sort.SliceStable` 排（同值保持注册时间新的在前），没有值的（没订阅）不论升降排最后，最后按这一页的 id 再 `ListUsers` 取行并还原顺序。这条路径的代价随命中人数线性增长，所以设了上限；真遇到更大的站再改成物化列，不要在上限上硬加。
- 用户详情「邀请与佣金」的下线名单：`GET /v1/users/:id/invitees`（`handler/invitees.go`，登录即可，`pagination.Parse` 缺省 20、上限 100），响应 `{ invitees: [{ id, email, display_name, status, created_at, bound_at }], total }`；读生效视图 `effective_referrals`（后台改过邀请人的以最新一条为准），绑定时间新的在前、同时刻按 id 倒序（`repo.InviteesOf`，总数与一页两条 SQL）。没邀请过或用户不存在都是空页，不 404。佣金部分不在 identity：同页签读 commission 的 `GET /v1/users/:id/commission`（见 module-order「账本与佣金」）。
- 批量运营（预览 / 导出 / 群发 / 批量封禁，2026-11-07 第 5 步）与用户列表是**同一套筛选**：请求里的 `filter` 都经 `ParseUserFilter`（预览 POST `{filter}`、导出 GET `?filter=&limit=`、封禁 POST `{filter, expected_total, reason}`、群发 POST `{filter, subject, body}`；旧的顶层筛选字段与 `BulkFilter`、`CountBulk`、`applyBulkWhere`、`SubFilter` 的 `HasLive` / `ExpiresWithinDays` 都已删），校验走 `userListQuery`，取人走 `applyUserListWhere`（`repo.BulkUsers` / `ExportBulk` 收 `UserListQuery`），所以每个新增条件自动四个入口都认。批量独有的规则只有 `bulkQuery`（`service/ops_filter.go`）：状态只能是 active / suspended / banned（给 deleted 回 422 `fields.status`），不给状态等于这三态，所以**永远圈不到已注销**；封禁另要至少一个条件、`expected_total` 对得上、≤500 人。审计摘要 `userFilterDigest`（只列设了的条件，22 个键，文字去空白、时间 UTC、余额两位小数）。守卫：`service/ops_bulk_parity_pg_test.go`（真库：列表总数 = 预览 = 导出行数 = 群发收件人，再封禁命中同一批人；14 种条件）、`ops_bulk_pg_test.go`、`filter_json_test.go`、`service/admin_filter_pg_test.go`、`handler/ops_test.go`、`handler/users_filter_test.go`。

## 溯源总览（2026-10-20）
- 读服务在 `service/trace.go`（编排）与 `trace_merge.go`（纯函数），类型在 `trace_types.go`；两路数据：审计经 `auditOps.TraceIPs` / `TraceUsers`，拉取日志经端口 `TraceFetches`（subscription 实现，`UseTraceFetches` 注入，`MissingPorts` 会列）。两路 HMAC 盐不同，按解封后的明文（`normTraceIP`）合并，不比哈希。
- IP 排行：两路各取头部 `TraceScanIPs`（5000），拉取一路额外带回审计头部 200 个 IP，审计一路再补拉取头部 200 个里缺的（`Limit 0` + `ExtraIPs`）；任一路独立 IP 数超过 5000 时概览的独立 IP 数是估算（`DistinctIPsApprox`）。UA 种类两路相加不去重；关联账号每路明细最多 20 个，超了 `AccountsCapped`。
- 账号排行：缺省按关联 IP（两路 IP 合并去重）；共用 IP 只在各自一路内判断再按明文去重；按「机房命中」排时只在关联 IP 选出的候选里重排。
- IP 只给打码串（`maskIP`：IPv4 `a.b.*.*`，IPv6 前两段加 `:*`，前端 `users/RiskTab.tsx` 的 `maskIp` 同口径）与「显示」令牌：`base64url(Seal("unix|ip", AAD "identity.trace_reveal:"+管理员 id))`，2 小时有效，换管理员解不开。`TraceReveal` 先写 `security.source_ip_viewed`（`data.view = trace`，`data.filter` 里是 `masked` 与 `ip_hash`：`traceAuditIPHash`，与审计 ip_hash 同口径）再返回明文，审计写不进去就不给明文；令牌失效（篡改、过期、别的管理员签发）回 422 `fields.token`、不写审计。用例在 `trace_reveal_test.go`（假 auditOps）与 `trace_reveal_pg_test.go`。
- 路由 `GET /v1/trace/{ips,subscribers,accounts,reveal}` 挂在后台安全页同组，只要 `RequireAuth`；window / sort 的取值在 service 校验（422 `fields.window` / `fields.sort`）。
- 客户端排行 `GET /v1/trace/clients`（2026-11-10 第 3 批，`service/trace_clients.go`、`handler/trace_clients.go`）：经端口 `TraceFetches.TraceFetchClients`（subscription 一条 SQL，`GROUPING SETS ((ua_family), (result))`）按客户端家族、按返回结果各汇总次数、失败、来源 IP 数、账号数（行内去重）；只收 24h、7d，30d 回 422「客户端排行最多看 7 天」（两组去重计数在整表上会顶到语句超时）。只有统计、没有 IP，不写审计。

## 后台安全读路径（`service/ops_*.go`）

- 访问明细 `AccessLog`：按账号筛选时给 audit 传 `TargetActions: [auditsvc.ActionLoginFailed]`，冲着这个账号的匿名登录失败也列出；匿名登录失败的被试账号由 `accessTarget` 取（操作者为空、动作 `user.login_failed`、对象 user），放进 `TargetUserID` / `TargetUserEmail`，与操作人邮箱同一次 `Emails` 查完；别的匿名事件（如 `session.refresh_reuse`）不挂到人身上。登录失败的动作代号只有 audit service 的 `ActionLoginFailed` 一份（auth 写、identity 读都用它）。访问分类 login 含 `user.login`（及 `user.login_failed`）、`auth.quick_login`、`auth.mail_link_login`（`accessCategoryRules`，假后端 `CATEGORY_RULES` 同步），「看登录记录」才不漏快捷登录与邮件链接登录。守卫 `ops_access_test.go` 的 `TestAccessTarget`、`ops_risk_pg_test.go` 的 `TestPGAccessLog`。
- 用户画像 `UserProfile`：每个 IP 读时 `locate` 出归属地与网络类型；近 90 天与别的账号共用（`Accounts > 1`）时按 `clusterRisk` 给 `Risk`（与风控聚类同一条规则），顶层 `Risk` 取最高一档（`higherRisk`）。`users.risk_level` 列从没有代码写，10-21 迁移 00067 删列。
- 访问明细导出 `GET /v1/access-log/export`（2026-11-10 第 3 批，`service/ops_access_export.go`、`handler/access_export.go`）：与列表同一套筛选（category、outcome、ip、user），service 按 200 一页循环 `AccessLog` 取到 `AccessExportMax`（5000）行为止，交出前写审计 `security.access_exported`（对象类型 `access_log`，`data` 记非空的筛选键与行数）；审计写不进去就不交出（导出带明文来源 IP）。CSV 列：时间（UTC）、分类、动作、结果、来源 IP、归属地、网络类型、账号、账号 ID、被试账号、客户端，文字格过 `CSVCell`。只要登录，不挂幂等。守卫 `handler/access_export_test.go`、`service/ops_access_export_pg_test.go`。
- 读访问明细、聚类列表、画像**不记** `security.source_ip_viewed`（用户 10-21 定：访问日志 5 秒轮询会把审计刷满；代价是事后查不到谁翻看过用户 IP）。只有溯源总览「显示」明文 IP 记（见上一节 `TraceReveal`）。守卫 `ops_risk_pg_test.go` 断言读画像后计数为 0。
- 给用户端看的邮箱打码只有 `MaskEmail`（`invite.go`）一套：邀请记录与 commission 的佣金来源（`From`）都经它；已注销账号的占位邮箱（`DeletedEmail`，`reservedEmail` 判）写「已注销的账号」（`DeletedAccountLabel`），用户端不露占位邮箱、也不给别人的短 id（后台另写「已注销 #短id」）。notify 的管理员群组提醒与 report 的流量排行各有自己的后台打码，不给用户看。

## 风控聚类：共用出口排除（V-80，2026-11-05，借鉴订阅网关的查内鬼功能）
- 每个同源 IP 聚类多带 `registered`（在这个来源 IP 上注册 `user.registered` 的账号数，审计保留期内；`audit/repo/ops.go` 的 `Clusters` 在聚合里用相关子查询取，走 `(ip_hash, occurred_at)` 索引）。注册数达到 `auditsvc.SharedEgressRegistrations`（20）的是**共用出口**（CDN、公司、移动网络出口）：`clusterRisk` 一律 low、响应 `shared_egress` 为真、排在列表最后（SQL 的 ORDER BY 第一键），免得它们占满 50 个名额把真正的批量注册（3–19 个）挤出去；前端标「共用出口 · 注册 N 个」，3 个以上标「同 IP 注册 N 个」。
- 风险档新口径：账号数 ≥5 → high；账号数 ≥3 **或机房出口** → mid（以前机房出口直接判 high，机房本身不等于批量注册）；2 个 → low。用户画像里每个 IP 的 Risk 同一口径（`ActivityIP.Registered`）。
- 阈值 20 是订阅网关按它的线上观察定的，上线后用 Pandora 自己的数据再校准（常量，没进设置）。
- 用户画像带注册地（`registered_geo`）与「境外注册」线索（`registered_overseas`：注册 IP 国家不是中国、香港、澳门；查不到归属地不算）。只是观察线索，开 VPN 注册很常见，所以不改风险等级、不自动处置（2026-11-05 定的规则）。
- 境外注册观察 `GET /v1/risk/overseas?window=7d|30d|90d`（缺省 30d，2026-11-10 第 3 批，`service/ops_overseas.go`、`handler/overseas.go`）：读 audit 的 `Registrations`（窗口内 `user.registered`，最多 `RegistrationScanMax` 20000 条，带同 IP 注册账号数），按 `registeredPlace` 同一口径判境外；同一注册 IP 注册数达到 `SharedEgressRegistrations`（20）的是共用出口，不计入、只给 `shared_skipped`；查不到归属地的计 `unknown`；境外账号批量补邮箱、状态与当前订阅主流量行已用（`OpsSubscriptions.TrafficUsed`），已用 ≥ 1 GiB 为「已转正」；按国家汇总，名单最多 500 个（新的在前）。只读，不写审计（同访问日志）。纯函数 `overseasPick` / `overseasCountries` 有单测。

## 设备特征与关联团伙（2026-11-10 第 3 批 d，迁移 00128，用户选「加采设备特征」）
- 表 `user_device_probes`（属主 identity）：主键（user_id, device, ip_hash），device 是「平台|屏幕|核数|时区」（`service/device_probe.go` 的 `deviceKey` 校验并拼，≤128 字），来源 IP 只存 HMAC（`InfoHMACIP`，与 `audit_events.ip_hash` 同口径）与封存密文（AAD `user_device_probes.ip`），first_at / last_at / hits。每个用户最多 50 组（`deviceProbesPerUser`），满了只更新已有的。保留 90 天（`DeviceProbeRetentionDays`，`retention:identity` 按 last_at 分批删）；彻底删除用户时 `PurgeUser` 在同一事务里删（不经库函数 `purge_user_data`，审计计数键 `purged_device_probes`）。
- 上报 `POST /v1/me/device`（门户，登录即可，按账号每小时 10 次，`handler/rings.go` 的 `deviceLimit`）：body `{platform, screen, cores, timezone}`（多余字段 400），不合规的字段 422 标到对应键，四项全空 422；成功 204；ctx 里没有来源 IP 时不记。用户端各外框挂上时报一次（`portal/device-probe.ts`）。
- 关联团伙 `GET /v1/risk/rings`（后台，登录即可，只读不写审计，`service/rings.go`）：近 90 天，连线两种——同注册 IP（audit `Registrations`）、同设备同 IP（设备特征，按 ip_hash 连）；同一 IP 上注册或出现过 `SharedEgressRegistrations`（20）个以上账号是共用出口，不连线、计 `shared_skipped`；并查集合并（可传递），人多的在前，最多 100 伙、每伙列 40 人（`size` 照实）；成员补邮箱、状态、注册时间（注册审计的时间，没有就用账号建立时间）。纯函数 `ringGroups` / `ringsOf` 有单测（`rings_test.go`），真库 `rings_pg_test.go`。设备特征很粗、可伪造，所以只在「同设备 + 同 IP」时连；只作线索，不改风险等级、不自动处置。
