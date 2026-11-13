---
paths:
  - "panel/internal/module/*/handler/**"
  - "panel/internal/pkg/httpx/**"
  - "panel/internal/pkg/ratelimit/**"
  - "panel/internal/pkg/route/**"
  - "panel/internal/pkg/authn/**"
  - "panel/internal/pkg/reqmeta/**"
  - "panel/internal/module/idempotency/**"
  - "panel/internal/module/realtime/**"
---

# HTTP：路由、中间件、幂等、限流

## 中间件链
- 两个引擎（public、admin）都由 `panel/internal/app/serve.go` 的 `newEngine` 建，顺序：`RequestID` → `OpsMark` → `AccessLog` → `Recovery` → `Errors` → `SecurityHeaders` → `Concurrency` → `Timeout` → 引擎专属（admin 先 `AdminWritesGate`，再 `Authenticate` → `DomainGuard`）。SSE `/v1/events` 不占并发名额、不设请求超时（`isStream`）。`AccessLog` 记录低基数 `request_end`：`completed`、`canceled`、`deadline`；取消需同时有原始请求 context 的取消和错误链中的 `context.Canceled`，不能用 `Timeout` 返回后的已取消子 context 猜测（`Timeout` 返回时总会 cancel 自己的子 ctx）。`request_end=canceled` 的请求即使状态码 ≥ 500，访问行也只记 Info（客户端已断开，没人收到；独立的依赖故障由 `Errors` 另记 `request failed` ERROR，不靠访问行），`deadline` 与 `completed` 的 5xx 照旧 ERROR（`httpx/access_test.go`）。所以 `AccessLog` 与 `Errors` 各在进入时取一份 `Timeout` 包装之前的 ctx 当局部变量，必须排在 `Timeout` 外面，不往 gin 的 Keys 里存（热路径零额外分配）。守卫：`httpx/cancel_test.go` 走完整中间件链，覆盖「客户端中途断开」与「处理器自己取消、客户端没断」两种。
- 服务器限额：请求头 64 KiB（`serve.go` 的 `maxHeaderBytes`）；JSON 请求体 1 MiB（`httpx.MaxBodyBytes`，回调与 webhook 各自 LimitReader）；超时、并发、连接池在 config 缺省值里（`internal/pkg/config/load.go`），改 `database.max_conns` 缺省要同步 `deploy/postgresql-pandora.conf` 的 `max_connections` 预算（serve 30 + worker 10）与 RUNBOOK 的连接预算一节。节点 gRPC 每条连接最多 16 条流（`node/grpc/server.go`）。
- 安全响应头只在 `httpx.SecurityHeaders`（nosniff、X-Frame-Options、Referrer-Policy、COOP/CORP same-origin、Permissions-Policy、no-store；生产加 HSTS 一年、不带 includeSubDomains；路径是 `/v1` 或 `/v1/…` 时加 `X-Robots-Tag: noindex, nofollow`，入口页与静态资源不加，由入口页的 meta robots 与 robots.txt 管）。订阅拉取（`subscription/handler/subscribe.go`）在 handler 开头自己加同一个 `X-Robots-Tag`：所有两段路径都进那里，真假路径（含伪装 404）带的头一样。入口页的 CSP 在 `internal/pkg/webapp`（`indexCSP`）；webapp 不读设置，门户入口页经 `webapp.WithExtraSources` 由 app 装配注入额外来源（`internal/app/portal_csp.go`：只在开了人机验证时追加所选那家的固定来源；只读服务商一键、不解封 secret，进程内缓存：成功 30 秒、读失败 5 秒，本进程保存注册设置后（`SignupGeneration` 变了）立即重读，同一时刻只有一趟读库（singleflight，不持锁、上限 2 秒）；CSP 变了 ETag 跟着变）。HSTS 不放 nginx：location 一旦写了自己的 `add_header` 就不继承 server 级的。
- 路由级中间件经 `route.Kit` 传给每个模块（`panel/internal/pkg/route/route.go`）：`RequireAuth`、`Idempotency(scope)`、`Switch(code)`。模块之间不互相 import handler。
- 幂等中间件读请求体的上限是 `idempotency/service.MaxBodyBytes`，超限回 413 `payload_too_large`。
- 后台不再要求重新认证（用户 2026-11-09 定：后台只留确认框，不弹验证身份）；`RecentReauth` 中间件与路由挂载已删，新路由不要再加。降级开关门排在幂等之前。
- 后台不分权限：`RequireAuth` 在 admin 上就是「已登录的管理员」，没有权限码、角色。
- 哪些后台写不要求重认证是产品决定，改之前先问用户：后台查单 `POST /v1/orders/:id/query` 只要幂等（只记渠道已确认的那笔，造不出钱）；节点 `activate` 不要重认证，`retire` 要（`panel/internal/module/node/handler/routes_inventory.go`）。

## 来源地址
- 引擎只信 nginx 覆写的 `X-Real-IP`（`TrustedPlatform`，不解析 X-Forwarded-For），所以两个 HTTP 监听在生产必须绑回环（`panel/internal/pkg/config/validate.go` 强制）。
- IP、UA 由 `RequestID` 中间件写进 ctx（`reqmeta.With`），审计、限流、登录记录用 `reqmeta.From(ctx)` 取，不沿调用链传参。
- 运维请求（2026-11-10，用户定「本机也有节点，不能按回环放行；agent 的操作和用户的操作要分开」，迁移 00130）：请求头 `X-Pandora-Ops` 与配置的 `secrets.ops_token`（只来自环境变量 `PANDORA_SECRETS_OPS_TOKEN`，可选、≥32 字节）相同时，`httpx.OpsMark` 给 `reqmeta.Meta.Ops` 打标（两边先 sha256 再常量时间比较），不论对错都删掉这个头；没配令牌一律不认，带错的照普通用户处理、不回提示。打了标的：guard 的 `Check` 直接放行且不计数不记事件，`NoteDenied`（猜链接、自动封禁）、`NoteProbe`、`NoteAccountSource` 不记，identity 的设备特征不记，订阅拉取不改凭据的「最近拉取」；拉取日志与审计照写但列 `ops = true`。统计与判断类的读一律 `AND NOT ops`：subscription 的 `FetchRows` / `FetchDaily` / `FetchRowsByIPHash` / `FetchRowsByUser`（防御）、`TraceIPs` / `TraceUsers` / `TraceClients`（溯源）、`ActiveUsersByDay`（看板）、`LinksByUser` 的来源数（门户）、`OpsFetchSources`（画像）；audit 的 `ActorIPStats`、`Clusters` / `ClusterMembers`、`TraceIPs` / `TraceUsers`、`SharesSource`（佣金同源）、`Registrations`、`ActivityByDay`。展示类的读（访问明细 `AccessEvents` / `OpsFetches`、画像拉取列表 `OpsUserFetches`）照列并带 `ops`，后台访问日志行上标「运维」。新加按拉取日志或审计做统计、判断的 SQL 要同样排除。守卫：`httpx/ops_test.go`、`security/service/ops_test.go`、`subscription/service/ops_marker_pg_test.go`、`audit/service/ops_marker_pg_test.go`。

## handler 与 DTO
- handler 只做绑定、校验、调 service、写响应。每个接口在 handler 包里单独定义请求与响应 DTO，不把 model 或 service 结构直接序列化，不把请求体直接解码进 service 输入。JSON 键名就是前端契约。
- 请求体经 `httpx.BindJSON`（1 MiB、`DisallowUnknownFields`），校验失败 422 `validation_failed`，`fields` 写中文；业务校验在 service。
- 成功响应不包信封：直接回 DTO，状态码表达结果，经 `httpx.OK` / `Created` / `Accepted` / `NoContent` 写；要录进幂等表的经 `idemsvc.JSON`。handler 里不直接调 `c.JSON`。
- 错误交给 `httpx.Fail`（或 `c.Error`）统一写信封，不要自己拼 JSON。面向用户的文案是中文，页面原样显示。
- 不直接写响应由 forbidigo 钉住（`c.JSON` 家族、`c.String`、`c.Data`、`c.Status`、`c.AbortWith*`、`c.Redirect`、`c.File*`、`gin.H`、`c.Writer.Write*`、`http.Error` / `NotFound` / `ServeContent` / `ServeFile` / `Redirect`）。非 JSON 出口按文件放行，白名单在 `panel/tools/depguardgen` 模板的 `exclusions.rules`：httpx、webapp、`realtime/sse.go`、幂等的 `recorder.go`、`robots.go`、订阅的 `subscribe.go` / `probe_frame.go`、节点端发布包的 `fleet/handler/pdnd_dist.go`、identity / giftcard / audit 的 `csv.go`、支付的 `ack.go`、工单图片下载的 `support/handler/image.go`。新的非 JSON 出口把写响应的那几行抽到同包单独文件再加进白名单，不用 `//nolint`。经 `io.Writer` 接口写正文（`csv.NewWriter(c.Writer)`、幂等重放的 `Serve(c.Writer)`）不在检查范围内，评审时看。
- 引擎关了 `RedirectTrailingSlash`：后台在 nginx 前缀后面，gin 的跳转不带前缀会跳到门户；多一个尾斜杠就是 404。

## 幂等
- `panel/internal/module/idempotency/handler/middleware.go` 的 `Middleware(scope)`：按 `Idempotency-Key` 认领；业务在同一事务里已调 `service.Complete*` 时中间件不再写库，否则按录下的响应完成或释放（非 2xx 释放，同键重试会重新执行）。
- 需要与业务同事务完成的写（下单、续费、换套餐、充值、流量包、工单等）在 service 事务里完成认领；不要在事务外补写。
- 每条幂等路由用自己的 scope 名，只有同一动作的别名路由才共享，否则同一个键在两边会被当成重放。

## 只读模式放行表（`admin.writes`）
- 后台降级开关 `admin.writes` 关着时，写接口只放行 `settings/handler/middleware.go` 的 `adminWriteAllowlist`：登录（含两步验证第二步 `POST /auth/login/second-factor`）、刷新、登出、改自己密码、自己的两步验证（`/me/two-factor/setup|enable|disable`，2026-11-13 批 7）、切开关本身、邮件模板预览。新挂的写接口默认受只读模式约束；加项要同步假后端 `ADMIN_WRITE_ALLOWLIST`（守卫 `TestAdminWriteAllowlistMatchesMock`）。后台替用户关两步验证（`/users/:id/two-factor/reset`）不在表里，只读时照样被拦。
- 两步验证第二步在两个引擎上都挂（public `sameOrigin` + 与登录同一个 `authLimit`；admin `Site()` + `sameOrigin` + 与后台登录同规则的限流），`serve_pg_test.go` 的 open 表登记它是不要登录的接口。

## 限流
- `panel/internal/pkg/ratelimit`：缺省 GCRA（`PerMinute` / `PerWindow`）；产品写死的严格上限（如「每天 5 次」）用 `FixedWindow` 或 `Cooldown`。Redis 故障时普通规则放行，`StrictMode()` 的规则拒绝（注册、找回密码这类用它）；放行经 `Limiter.fallback` 记日志并计数（`Limiter.Fallbacks`，进程内 `redisx.Degraded`），系统状态页 redis 一项近 10 分钟内有放行就转 warn 写累计次数，不伪装成限流正常（2026-11-13 批 6.1）；请求已被客户端取消（ctx 已取消）时不再访问后续限流维度，也不走 Redis 故障放行，回 Unavailable；请求到期（deadline）仍按 Redis 的实际结果处理。
- 中间件 `Limiter.Middleware(dims...)` 按声明顺序判，首个超限即停：「间隔」要声明在「总次数」前面。按 IP 的键用 `ByIP` / `ByIPPrefix` / `ByRoute`，不要拿原始路径做键。

## 防御中心（guard，2026-11-03）
- 订阅拉取与私有 DoH 在限流之前先过 `guard`：`subscription/handler` 的 `Guard` 接口（`Check(ctx, scope, ip, ua, token) bool`，`UseGuard` 注入，`serve.go` 装配），被拦时回与失败同形的响应（拉取 = 伪装 404，DoH = `httpx.NoRoute`）。判定只读进程内快照（`security/service/snapshot.go`，原子替换），不查库；事件与小时计数由 `Run` 每 10 秒批量落库、30 秒重读名单、每小时清保留期（事件 30 天、汇总 400 天），只在 serve 里跑。缺省 `monitor`（只记「本应拦」不拦），切 `enforce` 是后台的写（要重认证）。名单优先级：任一 allow 命中放行；否则令牌、IP、UA 的 deny 命中即拦；再看按来源 IP 每分钟上限（0 = 不额外限）。令牌只存 sha256。
- 后台接口 `GET v1/guard/{overview,settings,rules,events}`、`PUT v1/guard/settings`、`POST v1/guard/rules`（`values` 最多 1000 行）、`DELETE v1/guard/rules/:id`；写要近期重认证，不挂幂等（名单有唯一约束，重发不会重复加）。表在 `00085_guard.sql`。
- 按来源网络判定（2026-11-03，迁移 00086）：不另存云 IP 段，复用 node 模块的 IP 情报——`security/service` 的 `IPClassifier`（`ClassifySource(ctx, addr) ipintel.Class`，app 装配时 `guardSvc.UseIPClass(nodeSvc)`）。设置 `block_datacenter` / `block_scanner` 打开后，订阅拉取里来源分类为机房（含云厂商）或公开扫描器、且把握为 high 的判为命中（原因 `datacenter_ip` / `scanner_ip`，事件 `detail` 写 AS 名）；中把握不动、住宅与手机网络不动、范围只管订阅；IP 白名单照样压过它。监控模式下打开开关只记「本应拦」，用来先看真实占比，再决定切拦截。
- 风险评分与蜜罐、网站防御、告警、IP 归属（2026-11-03，迁移 00087）：`guard.Service.Check` 返回 `pass | block | honeypot`（订阅 handler 的 `Guard` 接口同值）；顺序 allow 名单 → deny 名单 → 按来源网络 → 每分钟上限（范围各自的 `scopePolicy`）→ 评分（只订阅，`score.go`：线索与分值写在常量里，三档线 0 = 不启用）。`honeypot` 交给 `subscription.Service.Decoy`（`decoy.go`）：与真订阅同格式、节点是 RFC 5737 文档地址的占位线路、不读库。网站入口经 `route.Kit.Guard`（`Kit.Site()`，serve.go 的 `siteGuard`）挂在登录、快捷登录、邮件登录、注册、找回密码、后台登录上，被拦回 429「操作太频繁」。疑似泄露用 Redis HyperLogLog 数同一令牌 24 小时的不同来源 IP（`guard:tip:`），到 `alert_leak_ips` 每令牌每天一次（`guard:tleak:` 标志）入队，后台循环经 `Alerter`（app 适配 notify 的 `NotifyAdminsDefense`）发管理员群组；每小时命中数到 `alert_hits_per_hour` 同样告警。`GET v1/guard/ip-analysis` 用 `FetchSource`（app 适配 subscription 的 `TraceFetchIPs`）取头部 5000 个来源 IP，逐个 `ClassifySource` 后汇总。`guard.Service.MissingPorts` 列 `IPClassifier`、`Alerter`、`FetchSource`，漏接启动即失败。repo 的 `settingsUpdates` 有测试核对覆盖 `model.Settings` 的每一列，加设置列漏写会让测试失败。切换与回退预案见 `docs/defense-integration-plan.md` 第 7 节。
- 异常来源先过人机验证（2026-11-03，迁移 00088 `guard_settings.site_challenge`，缺省关）：网站入口在拦截模式下命中「按来源 IP 每分钟上限 / 机房与云厂商 / 公开扫描器」（`challengeable`，名单的 deny 不算）且 `site_challenge` 开着、人机验证已配好（`Challenger.ChallengeConfig` ok，进程内缓存 30 秒）时，`Check` 返回 `DecisionChallenge`（事件结果 `challenged`，计入命中），`siteGuard` 回 403 `captcha_required`（`errs.CaptchaRequired`）；这个来源 IP 已过验证（Redis `guard:solved:<ip>`，15 分钟）时这三类命中直接放行。没配好人机验证或没开挑战时退回直接拦；监控模式只记「本应拦」不挑战。`guard.Service.MissingPorts` 加了 `Challenger`（app 装配 `UseChallenger(identitySvc)`）。
- 用户门户只接受 IPv4（2026-11-05，迁移 00102 `guard_settings.site_require_ipv4`，缺省关）：开着时公开引擎的 `requireIPv4`（`app/ipv4_only.go`，排在 Authenticate/DomainGuard 之后）对 IPv6 来源拒绝两类请求——`POST /v1/auth/*`（登录、注册、找回、刷新）和带登录态的任何请求，回 403 `forbidden` 与提示「请切换到 IPv4」；匿名公开读取、订阅拉取、支付回调、节点通道不受影响，后台引擎不挂。读 `guard.Service.RequireIPv4()`（快照，热路径不查库）。 被拒记进防御总览（网站范围、已拦、原因 `ipv6_rejected`，不计入每小时命中告警），登录类尝试另记一条事件（`Service.RejectIPv6`）。订阅泄露检测数“不同来源 IP”时 IPv6 按 /64 归一（`sourceNet`）。
- 挑战接口 `GET /v1/guard/challenge`（给前端 provider 与 site key，没配好为 `{captcha:null}`）、`POST /v1/guard/challenge {token}`（`SolveChallenge`：按来源 IP 每分钟 10 次严格限流 → identity 的 `VerifyChallenge`，action `guard_challenge` → 记已通过），门户与后台两个引擎都挂、不登录、不经防御判定；失败回人机验证的 422 `fields.captcha`。注册设置新增 `signup.captcha_mode`（`always` 缺省 / `suspicious`）：`suspicious` 时口令登录、注册、找回、邮件登录平时不验（`Signup.CaptchaRequired()` 为假，`signup-config` 与 `login-config` 的 `captcha` 为 null，页面不出验证部件），只在被挑战时由全局弹窗验；`always` 与以前完全一样。

## 防御中心：行为判定、案件、溯源、水印（2026-11-03，迁移 00089）
- 接口（都在 `security/handler/behavior.go`、`profile.go`）：`POST guard/simulate`（拿表单里的设置重放最近 ≤14 天拉取日志，令牌名单不参与）、`GET guard/attention`、`GET guard/behavior/rules`、`GET guard/verdicts`、`POST guard/verdicts/:user_id/review`、`GET guard/pull-history/:user_id`、`GET|POST guard/cases`、`GET|PATCH guard/cases/:id`（PATCH 带 revision 防覆盖）、`POST guard/cases/:id/snapshots`、`GET guard/cases/:id/diff`、`POST guard/cases/:id/suspend|restore`（重认证）、`GET guard/search`、`GET guard/profile/ip`（只看 7 天：拉取日志没有 ip_hash 索引，不加）、`GET guard/profile/account/:user_id`、`POST guard/trace-mark`（重认证，写审计 `guard.trace_mark`，只记命中的账号）。
- 行为判定是定时任务按拉取日志算：11 条规则（`service/behavior_rules.go`，另 5 条里 2 条已在 V-76 做成「入口」家族，其余 3 条做不了或已由节点家族近似，原因写在文件头），只标记「关注 / 建议封禁」，不自动封号；复核为误报 30 天内不再算待处理。案件快照 `guard_case_snapshots` 有 SHA-256，追加写（BEFORE UPDATE 触发器 `deny_mutation`）。
- 猜链接：同一来源 10 分钟内试了 `sub_enum_limit` 个不存在的令牌就命中 `token_enum`（进程内计数，订阅 handler 未认证失败时 `NoteDenied` 上报）。
- 订阅水印：`guard_settings.sub_watermark`；标记 = `pdwm-` + HMAC(`InfoHMACSubWatermark`, 凭据 id) 的 base32，嵌法见 `module-subscription.md`。订阅 service 经可选端口 `Watermarker`（guard 的 `WatermarkOn`，读快照）决定是否加；查人经 guard 的 `MarkTracer`（`app/adapters.go` 的 `guardMarks` 包订阅的 `MarkOwners`，一条 SQL 取全部凭据再比对，只给后台用）。

## 防御中心：节点侧（V-73，2026-11-04）
- `security/service/node_side.go` 的可选端口 `NodeSide`（`UseNodeSide`，app 的 `guard_node.go` 适配 node 的 `UserDefense` / `DeviceHolders` / `AccountUsage` / `RuleFacts` 与 subscription 的 `OwnersBySubscription` / `ByUser`；没装配时画像不带节点侧、节点类规则不跑，不算 MissingPorts）。IP 画像多 `node`（该来源在节点防御层的现状 + 用过它的账号），账号画像多 `node`（每日设备数/节点数/流量、各节点、拉取来源里被节点防御层记过的）；没数据为 null，读失败只记警告。
- 行为规则多三条「节点」家族（都不是强证据，进不了「建议封禁」）：`node_multi_device`（20 分）、`node_shared_device`（10 分）、`node_scanner_link`（30 分）。作业读不到节点侧事实就整轮放弃重试，避免把已有的节点类命中当过期清掉。

## 防御中心：探测路径（V-75，2026-11-04，迁移 00091）
- 公开引擎（public）的 NoRoute 先调 `guard.NoteProbe(ctx, ip, ua, path)` 再回统一 404（`serve.go`，只记公开引擎；域名分工拦下的请求不记）。`security/service/probe.go`：路径净化 `sanitizeProbePath`（令牌形状的段换 `***`、≤6 段、≤128 字符、非 ASCII 换 `?`）、UA 归成固定类别（工具关键词 / browser / empty / other），热路径只动进程内缓冲（≤2000 键）和一次 Redis PFADD（键 `guard:probe:<日>:<哈希>`，72 小时过期，不存 IP），`Run` 每 10 秒 `flushProbes` 落 `guard_probe_daily`（每天最多 500 个新 (路径, 类别)，超出丢弃并记 Warn），每小时清 30 天前的行。
- 订阅入口 `/:prefix/:token` 吃掉所有两段 GET 路径：失败时第一段不是 12 位十六进制（不是订阅前缀）的，`noteDenied` 改记探测路径、不再算猜令牌；是订阅前缀形状的仍走猜链接检测。
- `GET v1/guard/probes?days=1..30`（只读，登录即可）：合计次数、客户端类别占比、前 100 个路径（次数、来源数〔单日最大值，估算〕、类别分布、最近一次）。只统计，不进判定、不自动封。

## 防御中心：登录与注册来源、「入口」两条规则（V-76，2026-11-04，迁移 00092）
- 门户登录成功（`auth.Service.Login`，只 public 域）与注册成功（`identity.CompleteRegistration`）经可选端口 `auth.LoginObserver` / `identity.RegistrationObserver` 通知 guard（`app/guard_node.go` 的 `guardSources`），`guard.NoteAccountSource` 在内存里用 `IPClassifier` 把 ctx 里的来源 IP 归类，**只存归类结果**（ASN、国家、网络性质、是否大陆、次数、首末次，表 `guard_login_sources`），不存 IP 也不存哈希；热路径只动进程内缓冲（≤2000 键），`Run` 每 10 秒落库，每账号最多留 8 个来源（新来源超出丢弃），保留 90 天。认不出（无 ASN 且无国家）的不记。
- 两条规则都不是强证据（`login_source_rules.go`）：`foreign_paid_no_activity_48h`（25 分：境外注册 + 已付款〔order 的 `PaidUsers`，口径同 `HasPaidOrder`，经 `UsePaid` 注入，没接就不跑〕+ 开通 ≥ 48 小时 + 近 7 天无成功拉取 + 流量 0）、`entry_ip_change_subscription_correlation`（15 分：近 7 天登录来源国家与成功拉取来源国家没有交集，拉取 ≥ 3 次，只算认得出国家的；拉订阅经代理时也会命中，所以分低）。只对功能上线之后的登录与注册生效，没有回填。读不到登录来源或付费状态时规则作业整轮放弃重试（同节点侧事实）。
- 账号画像多 `logins`（登录与注册来源列表，没有 IP）。
- 防御总览合计与趋势必须带齐每种处置结果（含 `challenged`），否则前端 zod 约定不符、整页「读取失败」（11-03 加 challenged 时漏了总览，`handler/overview_shape_test.go` 守着）；事件落库按（范围、结果、原因、来源 IP、令牌）一分钟内去重（`service/event_dedup.go`），重复的只进计数，事件列表不被重试与扫描淹没。
- 收银台付款方式两步选（11-05，用户指出「先选渠道再出详情」）：`GET /v1/payment-methods` 每项多 `provider_name`（渠道显示名）；前端 `PayMethodPicker` 按渠道分组（`catalog.ts` 的 `methodGroups`）：先选渠道（momo、奈何桥、USDT…各一张卡，11-09 起两列小卡），渠道下有多个支付类型（支付宝/微信，USDT 的各条链）才出第二步类型胶囊（紧跟渠道卡，「选支付类型」只给读屏）；只有一个类型的渠道不出。选中的仍是具体方式，后面付款流程不变。

## 防御中心：加固批（2026-11-07，防御审核 H1–H4）
- UA 放行只豁免 UA 相关的判定（UA 黑名单、评分里的 UA 分）：UA 是调用方自己填的，可伪造。只有 IP 放行与令牌放行（不可伪造）整体放行；UA 放行的请求照走 IP、令牌黑名单、来源网络、猜链接、按来源限流和评分里的来源分（`check.go` 的 `uaTrusted`，`simulate.go` 同口径）。
- 按来源限流与猜链接计数都按 `sourceNet` 计键：IPv4 原样，IPv6 取 /64，同一 /64 里换地址换不到新额度。认证接口的 `ratelimit.ByIPPrefix` 是 /24 与 /48，口径不同，不要混用。
- 名单写入防自锁（`service/rules.go`）：IP 规则的网段 IPv4 不能比 /16 宽、IPv6 不能比 /32 宽（放行、拦截都一样）；拦截规则不能包含发起请求的来源地址（`reqmeta.From(ctx).IP`）；整批任一条不合规就整批 422 `fields.values`，不落库。后台登录挂在站点防御后面，站点范围拦了自己会连后台一起锁，逃生口是本机 `pandora admin guard-reset`（见 `panel-app.md`）。
- 写操作收原因但选填（`reason`，去空白后 ≤200 个字，超长 422 `fields.reason`，空串放行；11-10 后台重做第五批起，此前必填）：`PUT guard/settings`、`POST guard/rules`、`DELETE guard/rules/:id`（删除带请求体 `{reason}`，没有请求体按空处理）；案件停用 `POST guard/cases/:id/suspend` 的 `reason` 同样选填（≤2000 字）。审计记具体值：加名单记 `values`（最多 100 个，超出写 `values_total`；令牌只记哈希前 12 位）和原因，删名单记被删的值和原因，设置保存记原因。`guard/simulate` 的请求体沿用设置的形状，带的 `reason` 忽略。

## 告警中心（2026-11-10，迁移 00126）
- `GET v1/alerts`、`POST v1/alerts/:id/ack`、`POST v1/alerts/ack-all`（notify 模块，`handler/alerts.go`）：只要登录，不挂幂等（确认只改「算不算待处理」，重发结果一样）；`TestAdminRoutesRequireAuth` 逐条钉住。口径见 module-notify.md「告警中心」。

## 防御中心：拦截报告（2026-11-13，迁移 00151；用户「按方案做」，参考别家订阅网关的「管理员 IP 黑名单拦截」通知）
- 开关 `guard_settings.block_report`（缺省关，防御设置「拉取额度与自动封禁」卡里一行）。拦截模式下名单类原因（`token_deny` / `ip_deny` / `auto_ban` / `ua_deny`，`blockReportReasons`）拦下一次带令牌的订阅拉取时，热路径只非阻塞入队（`noteBlockHit`，队列 128）；`Run` 每 10 秒 `processBlockReports`：一趟最多查 `blockReportBatch`（10）个，其余这趟丢掉（扫描器用随机令牌刷也打不满库）。
- 一次报告（`service/block_report.go` 的 `reportBlock`）：先 `EXISTS guard:brep:<哈希前 16>:<来源网络>`（报过的不再查库）→ 经可选端口 `BlockedSubs`（app 的 `guardBlockedSubs` → subscription 的 `BlockedTokenOwner`，与拉取同一条 `PullByTokenHash`，凭据有效或宽限内、订阅生效或可救回才算）→ `SETNX` 同一键 6 小时（令牌无效不写键）→ 邮箱（`UserDirectory`）、归属地（`GeoLookup`）、网络类型（`IPClassifier`）、同令牌 24 小时来源数（`guard:tip:` 的 HLL）、近 7 天拉取（`FetchByUser`，≤2000 行）→ `blockReportAlert` 纯函数出告警：标题「名单拦下了有效订阅」、`Server` 是命中原因（如「IP 黑名单」，告警卡上显示成「订阅防御 · IP 黑名单」）、正文含结论、邮箱打码（`maskEmail`）、套餐、剩余流量、到期、令牌指纹（哈希前 12）、来源与归属、客户端、风险分（`score`）、近 7 天成功 / 失败 / 来源数 / 最近成功；建议按 `blockVerdict`（家宽或手机且别处正常在用 → 疑似误拦；机房 / 扫描器 / 来源 ≥10 → 疑似外泄；分数 ≥60 → 高风险；其余「已拦下」）。级别 warn，`Trace` 是 `account=<用户 id>`。只报告，不改拦截、不封号；监控模式不报。
- 没接 `UseBlockedSubs` 时开关打开也不出（可选端口，不进 MissingPorts）。守卫 `service/block_report_test.go`（只报一次、关着 / 只记录 / 令牌无效 / 没被拦都不报、一趟只查 10 个、结论分档、正文不带令牌与完整邮箱）。

## 防御中心：拦截记录标账号、访问日志「被拦截」分段（2026-11-13，迁移 00152；用户「拦截/告警/谁被封」「先做 1 和 2」）
- 拦截记录（`GET guard/events`、IP 画像里的事件）每行多 `user_id`（可空）与 `email`：`service/event_owners.go` 的 `fillOwners` 按令牌哈希经 `BlockedSubs.TokenOwners`（subscription 的 `TokenOwners`，含已吊销的凭据，一条 SQL 走 `token_hash` 唯一索引）认主人，再经 `UserDirectory.Emails` 补邮箱；一页最多两条 SQL，尽力而为，读失败只记 Warn。前端 `guard/ScopeView.tsx` 的「账号」列链到 `#/security/todo/trace?account=`，认不出照旧显示令牌指纹。
- 访问日志并进防御中心**真拦下**的请求（`hitVerdicts`：blocked / honeypot / challenged；只记录与「本应拦」不算）：identity 的必需端口 `AccessBlocks`（app 的 `accessBlocksAdapter` → security `HitEvents`）。行的分类 `blocked`、动作 `guard.<范围>`（前端 `ACTION_NAMES` 有，Go 守卫的 `frontendOnlyActions` 登记了这两个伪动作）、结果是处置、`reason` 是命中原因（DTO `reason`，omitempty）。全部与「仅错误」（outcome=error）带上它，其余结果与分段不查。按账号筛时先经 `BlockedSubs.TokenHashesByUsers` 取账号名下全部令牌哈希（≤2000），再按 `token_hash` 查（`guard_events_token_idx`，00152）；网站范围的拦截没有令牌，按账号筛不出来。假后端 `security.ts` 经 `setGuardHitSource` 由 `guard.ts` 登记数据。守卫 `security/service/hit_events_pg_test.go`、`identity/service/ops_access_blocked_pg_test.go`、`tests/mock-admin-security.test.ts`。

## 防御中心：首页两张排行（2026-11-13，用户「做第 3 步」）
- `GET v1/guard/top?hours=1..720`（缺省 24，只要登录，`handler/top_hits.go`）：被拦最多的来源 IP（带归属地）与账号，各前 10，外加认不出主人的令牌命中条数 `unknown_token_hits`。读 `guard_events`（窗口走 `guard_events_at_idx`，两条 GROUP BY），算「命中规则」的处置（`rankVerdicts`：本应拦 / 已拦 / 本应给假订阅 / 给了假订阅 / 要求验证，观察不算，与总览「命中」同口径）；次数是事件条数，同一来源一分钟内重复只算一条。账号排行先取前 500 个令牌（`topTokenScan`）经 `BlockedSubs.TokenOwners` 认主人再按人合并（`tokens` = 被拦过的链接数），认主人、补邮箱失败只记 Warn。合计与原因不在这里，前端用现成的 `guard/overview`。守卫 `service/top_hits_pg_test.go`、`tests/mock-admin-guard-top.test.ts`。

## 防御中心：每日拉取额度与自动临时封禁（2026-11-10 第 2 批，迁移 00127）
- 用户定「开关不开，不然会误杀很多人」：`guard_settings.sub_daily_pull_limit`（0 = 不限，缺省 0）与 `auto_ban`（缺省关）默认都不生效；`auto_ban_hits`（5–10000，缺省 30）、`auto_ban_minutes`（5–43200，缺省 60）保存时填 0 补缺省（`withBanDefaults`）。
- 每日额度（`service/autoban.go` 的 `dailyPulls`）：只管订阅，同一令牌北京时间一天的拉取在 Redis `guard:daily:<yyyymmdd>:<哈希前 32 位>` 上 INCR（26 小时过期），超了原因 `daily_quota`，按处置方式记或拦；排在猜链接之后、按来源限流之前，只数还没被前面拦下的；令牌 / IP 放行整体豁免；Redis 不可用时不计不拦。配置模拟按「账号 × 北京日」近似（日志里没有令牌）。
- 自动临时封禁：只管订阅。热路径只计数（进程内 `banTracker`，按 `sourceNet`，10 分钟窗口，≤20000 个来源）。坏请求 = `NoteDenied`（不存在 / 失效的令牌）加命中 `token_enum` / `rate_ip` / `ua_deny` / `scanner_ip` / `score_block`（`autoBanCounts`；每日额度与机房来源不算）。到阈值非阻塞入队（256），`Run` 每 10 秒 `processBans` 后台处理 ≤20 个：放行名单里的不封、7 天内拉成功过（`FetchByIP` 有 ok / expired）的不封，否则 `repo.UpsertAutoBan` 写 `guard_rules`（ip、deny、subscription、`source='auto'`、`expires_at`）；已有自动封禁只把到期往后推，已有手加的同一条不动。审计 `guard.rule.auto_ban`，告警中心每天一条 `guard-autoban:<日>`（提示级）。监控模式下也写名单（名单在监控模式只记「本应拦」）。快照里自动封禁单独一个集合，命中原因 `auto_ban`。
- 名单有效期：`guard_rules.expires_at`（空 = 永久）与 `source`（manual / auto；CHECK：auto 只能是带到期的 IP 拦截，到期必须晚于 created_at）。`POST guard/rules` 多收 `expires_minutes`（0–525600，0 = 永久）；`GET guard/rules` 每行多 `expires_at`、`source`。快照（`AllRules(now)`）只读没到期的，`Run` 每小时 `PurgeExpiredRules` 删到期的。迁移 Down 先删带到期的行再删列（否则它们会变成永久规则）。
