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

> 部分小节已拆到 `module-security-http.md`（按路径单独加载）。

## 中间件链
- 两个引擎（public、admin）都由 `panel/internal/app/serve.go` 的 `newEngine` 建，顺序：`RequestID` → `OpsMark` → `AccessLog` → `Recovery` → `Errors` → `SecurityHeaders` → `Concurrency` → `Timeout` → 引擎专属（admin 先 `AdminWritesGate`，再 `Authenticate` → `DomainGuard`）。SSE `/v1/events` 不占并发名额、不设请求超时（`isStream`）。`AccessLog` 记录低基数 `request_end`：`completed`、`canceled`、`deadline`；取消需同时有原始请求 context 的取消和错误链中的 `context.Canceled`，不能用 `Timeout` 返回后的已取消子 context 猜测（`Timeout` 返回时总会 cancel 自己的子 ctx）。`request_end=canceled` 的请求即使状态码 ≥ 500，访问行也只记 Info，且 `status` 记 499、实际写出的码放 `resp_status`（客户端已断开，没人收到，按 5xx 统计与告警时不算；独立的依赖故障由 `Errors` 另记 `request failed` ERROR，不靠访问行；只改日志，响应不变），`deadline` 与 `completed` 的 5xx 照旧 ERROR（`httpx/access_test.go`）。所以 `AccessLog` 与 `Errors` 各在进入时取一份 `Timeout` 包装之前的 ctx 当局部变量，必须排在 `Timeout` 外面，不往 gin 的 Keys 里存（热路径零额外分配）。守卫：`httpx/cancel_test.go` 走完整中间件链，覆盖「客户端中途断开」与「处理器自己取消、客户端没断」两种。
- 服务器限额：请求头 64 KiB（`serve.go` 的 `maxHeaderBytes`）；JSON 请求体 1 MiB（`httpx.MaxBodyBytes`，回调与 webhook 各自 LimitReader）；超时、并发、连接池在 config 缺省值里（`internal/pkg/config/load.go`），改 `database.max_conns` 缺省要同步 `deploy/postgresql-pandora.conf` 的 `max_connections` 预算（serve 30 + worker 10）与 RUNBOOK 的连接预算一节。节点 gRPC 每条连接最多 16 条流（`node/grpc/server.go`）。
- 安全响应头只在 `httpx.SecurityHeaders`（nosniff、X-Frame-Options、Referrer-Policy、COOP/CORP same-origin、Permissions-Policy、no-store；生产加 HSTS 一年、不带 includeSubDomains；路径是 `/v1` 或 `/v1/…` 时加 `X-Robots-Tag: noindex, nofollow`，入口页与静态资源不加，由入口页的 meta robots 与 robots.txt 管）。订阅拉取（`subscription/handler/subscribe.go`）在 handler 开头自己加同一个 `X-Robots-Tag`：所有两段路径都进那里，真假路径（含伪装 404）带的头一样。入口页的 CSP 在 `internal/pkg/webapp`（`indexCSP`）；webapp 不读设置，门户入口页经 `webapp.WithExtraSources` 由 app 装配注入额外来源（`internal/app/portal_csp.go`：只在开了人机验证时追加所选那家的固定来源；只读服务商一键、不解封 secret，进程内缓存：成功 30 秒、读失败 5 秒，本进程保存注册设置后（`SignupGeneration` 变了）立即重读，同一时刻只有一趟读库（singleflight，不持锁、上限 2 秒）；CSP 变了 ETag 跟着变）。HSTS 不放 nginx：location 一旦写了自己的 `add_header` 就不继承 server 级的。
- 路由级中间件经 `route.Kit` 传给每个模块（`panel/internal/pkg/route/route.go`）：`RequireAuth`、`Idempotency(scope)`、`Switch(code)`。模块之间不互相 import handler。
- 幂等中间件读请求体的上限是 `idempotency/service.MaxBodyBytes`，超限回 413 `payload_too_large`。
- 后台不再要求重新认证（用户 2026-11-09 定：后台只留确认框，不弹验证身份）；`RecentReauth` 中间件与路由挂载已删，新路由不要再加。降级开关门排在幂等之前。
- 后台不分权限：`RequireAuth` 在 admin 上就是「已登录的管理员」，没有权限码、角色。
- 哪些后台写不要求重认证是产品决定，改之前先问用户：后台查单 `POST /v1/orders/:id/query` 只要幂等（只记渠道已确认的那笔，造不出钱）；节点 `activate` 不要重认证，`retire` 要（`panel/internal/module/node/handler/routes_inventory.go`）。

## 来源地址
- 引擎只信 nginx 覆写的 `X-Real-IP`（`TrustedPlatform`，不解析 X-Forwarded-For），所以两个 HTTP 监听在生产必须绑回环（`panel/internal/pkg/config/validate.go` 强制）。
- `RequestID` 中间件接受合法 `X-Request-ID`，缺失或非法则新建；HTTP 统一转为小写 UUID，响应头、日志上下文与 `reqmeta.Meta.RequestID` 是同一个值。IP、UA 同样写入 `reqmeta`，不沿调用链传参。编号可由客户端提供，不能用作身份、唯一性或送达证明。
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
