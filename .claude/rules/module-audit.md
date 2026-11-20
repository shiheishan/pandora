---
paths:
  - "panel/internal/module/audit/**"
---

# 审计（audit）模块

> 从 `module-report-audit.md` 拆出的小节，文字未改。其余规则在 `module-report-audit.md`；完整原文见 `docs/rules-history/`。

## audit 写入与表

- **动作代号与前端中文名对照**：守卫 `service/actions_frontend_test.go` 的 `TestAuditActionsMatchFrontend`——`service/actions_scan_test.go` 用 go/ast 扫 `panel/internal` 全部非测试文件里写进 audit `Event.Action` 的代号（字面量、本包或别包常量、包装函数参数如 `nodeAudit(ctx, "node.create", …)`、局部变量、结构体字段如 order 的 `AuditAction`），与前端 `screens/security/logic.ts` 的 `ACTION_NAMES` 双向比对（前端多出的只许 `frontendOnlyActions` 里的访问日志伪动作 `subscription.fetch`）。**加、改名、删审计动作要同改前端表**；守卫解析不了的写法（多返回值赋给动作变量、从 map 或函数返回值取动作）直接判红，改成常量 / 字面量，或扩展扫描器。
- 业务模块只经 `panel/internal/module/audit/service` 的 `Service.Write`（→ `repo.Insert`）写 `audit_events`；无哈希链（设计见 `docs/architecture.md` §1 决定 12）。
- 表只追加：`panel/db/migrations/00003_audit.sql` 的 `audit_events_append_only`；清理只走 `purge_audit_events`，worker 任务 `retention:audit`（`audit/task/task.go`，保留 400 天）。
- `Event.Data` 不放秘密；`ActorID` 与 ctx 登录主体不一致直接报错，操作对象放 `ResourceID` / `Data`（`service/service.go`）。
- ctx 有主体时一律记主体；`auth_context` 在 `RecentlyReauthed` 时为 `reauth`（`actorFromPrincipal`）。

## 来源 IP：哈希、密文、AAD

- 写入：`reqmeta` 的 IP → `keys.HMAC(crypto.InfoHMACIP, …)` 进 `ip_hash`；`sealer.Seal(..., ipAAD)` 进 `ip_enc`，`ipAAD` = `"audit_events.ip"`（`service/service.go`）。
- 展示/导出：`enrich` / `openIP` 用同一 `ipAAD` 解 `ip_enc`；解不开则列表里来源 IP 为空。
- 按 IP 筛选访问明细：`AccessEvents` 对查询 IP 做 `netip` 规范写法再算 `InfoHMACIP`（`service/ops.go`），与写入一致。
- **不要**用审计侧的 `ip_hash` 去查订阅拉取日志：拉取日志 HMAC 盐是 `crypto.InfoHMACSubAudit`，封存 AAD 是 `subscription/service/fetchlog.go` 的 `fetchLogAAD`（`"sub-fetch-log"`），与审计不是同一用途。
- `SharesSource`（commission 同源）只比 `audit_events` 里两人的 `ip_hash`（`service/sources.go`）。

## 查询、导出与敏感查看

- 列表多取整份 `data`（`selectRecords(..., "data")` → `Row.Data` → DTO `data`，空时回 `{}`），后台展开一行看细节用；导出不取。所以 **`Event.Data` 里的东西后台页面都看得到**：秘密只记 `*_changed` 布尔，不放令牌、口令、私钥、整份请求体或带秘密字段的结构体。单条 data 上限 16KB（`maxDataBytes`，超了整笔写失败），长文本只记条数与摘要（首页 FAQ 记 `home.faq_count` / `home.faq_sha256`，通知模板记 `body_sha256_*`）。节点注册 `server.enrollment.commit` 的 `remote_ip` 是服务器自己的公网地址（后台本来就显示），不属于「来源 IP 只进封存列」的范围。
- 列表/导出共用 `repo.Query` 形状（`repo/repo.go`）；导出先 `Count`，超过 `ExportMax`（50000）回 422，再 `Write` 动作 `audit.export`，再写 CSV（`service/query.go`）。
- 搜索框（`Filter.Query` → `repo.Query.Text`）：动作 ILIKE 包含；邮箱包含反查出的用户 id（`ActorDirectory.IDsByEmail`，存 `TextUserIDs`）命中 `actor_id IN` 或 `resource_type = 'user' AND resource_id IN`（别人对他的操作、冲着他的匿名登录失败都能搜到）；整串是 uuid 时 `resource_id =` 或 `actor_id =`（用户详情「看审计记录」传用户 id 跳过来，只搜这一个人，不走邮箱包含匹配混进别人）。对象名（套餐名、节点名）不能搜：可读名只有登记了 labeler 的类型（`wire.go` 的 `UseResourceLabeler`：user → 邮箱、ticket → 工单号、plan → 套餐名、plan_version → 「套餐名 · v版本号」），查不到的 id 与其余类型前端显示「类型 · id 前 8 位」。守卫 `service/query_pg_test.go` 的 `TestListQueryMatchesUserAsResource`。
- 访问明细 `AccessEvents`（`service/ops.go`、`repo/ops.go`）：`FilterActors` 时只看 `ActorIDs` 这些操作者；再带 `TargetActions` 时这些动作另按对象匹配（`resource_type = 'user' AND resource_id = ANY(ActorIDs)`，identity 用它把匿名的 `user.login_failed` 挂到被试账号上）；行里带 `ResourceType`（没有为空串）与 `ResourceID`。守卫 `service/ops_pg_test.go` 的 `TestAccessEventsTargetActionsPG`。
- 自由文本列（邮箱、标签、reason 等）过 `csvSafe`；对外复用 `CSVSafe`（identity 用户导出）。单测 `service/csv_test.go` 的 `TestCsvSafe`。
- `RecordSourceIPView` → `security.source_ip_viewed` 只给溯源总览「显示」明文 IP 用（`data.view` = `ViewTrace`，见下一节）。访问日志、聚类列表、用户画像的读取不记（用户 10-21 定）。
- 路由：`audit/handler/handler.go` 导出只要 `k.RequireAuth`。

## audit 给 identity 境外注册观察的读（`service/registrations.go`，2026-11-10 第 3 批）
- `Registrations(ctx, since)`：窗口内 `user.registered`（操作者是用户）最多 `RegistrationScanMax`（20000）条、新的在前，解封明文 IP，带「同一 ip_hash 上注册过的账号数」（整个保留期）。一条 SQL：先 `MATERIALIZED` 取这批注册，再只对这批 ip_hash 聚合一次注册数（不对每行跑相关子查询，共用出口 IP 的审计行很多），两段都走 `audit_events_action_idx`。守卫 `service/registrations_pg_test.go`。

## audit 给 report 的读模型

- `audit/service/report_reads.go` 的 `ActivityByDay`：按站点时区切日统计注册/登录/下单与 `unique_ips`（`ip_hash` 去重）；report 的 `liveActivity` / `RefreshActivity` 只调此端口，不在 report repo 里拼 audit SQL。

## audit 给 identity「操作排行」的读（`service/trace_actions.go`、`repo/trace_actions.go`）
- `TraceActions`：按动作分组（`traceActionsEvCTE` 的 CASE，与前端 `trace.ts` 的 `ACTION_GROUPS` 同值）统计次数、IP 数、账号数，加前 200 个操作最多的 IP；支付用 `LATERAL` 按 `resource_id` 回挂最早的下单行（`order.created` / `balance.topup_created`，actor 为 user）的 ip_hash / ip_enc；`TraceUnmatchedPayments` 数挂不上的。守卫 `service/trace_actions_pg_test.go`。

## audit 给 identity 溯源总览的读（`service/trace_reads.go`，2026-10-20）
- `TraceIPs`（按来源 IP 聚合，只算 actor_kind 为 user / anonymous、带 ip_hash 的事件；窗口总数用窗口函数随行带回）与 `TraceUsers`（按用户聚合，带每人最多 100 个 IP 与是否和别人共用）。取头部（Limit > 0）各一条 SQL，走 `audit_events_time_idx`；按 IP 的那条先窄聚合到 (ip_hash, user_agent, actor_kind, actor_id) 再按 IP 合并（直接在原表上 count(DISTINCT) 会让规划器顺着 `audit_events_ip_idx` 逐行回表，30 天 113 万行 4.4 秒 → 1.1 秒）；按用户的那条先在原表窄聚合到 (actor_id, ip_hash, user_agent)，后面几个 CTE 都从它派生，不让整窗原始行因被引用两次而物化。只补查（Limit = 0）走另一条窄 SQL：按 ip_hash 过滤（`audit_events_ip_idx`）或按操作者过滤（`audit_events_actor_idx`，共用 IP 用 EXISTS 回查），不算全窗总数（为 0）。排序列只从 repo 的白名单取（`traceUserSort`），拼进 SQL 的不是用户输入。
- 按明文补查的 IP 在这里做 `netip` 规范写法再算 `InfoHMACIP`；数组参数以文本字面量传（`CAST(? AS text[])`），GORM 会把切片展开成列表。
- 「显示」明文 IP 记 `security.source_ip_viewed`，`data.view` = `ViewTrace`（`"trace"`），`data.filter` 里是打码串 `masked` 与 `ip_hash`（`InfoHMACIP` 的小写 hex，与 `audit_events.ip_hash` 同口径，可按哈希对上是哪个 IP），不记明文。
