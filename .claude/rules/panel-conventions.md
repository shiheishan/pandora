---
paths:
  - "panel/internal/**"
---

# 面板的统一做法：错误、日志、加密、钱、实时、Redis、站点地址

## 错误
- 对外错误只有 `panel/internal/pkg/errs` 一套：封闭的码表、HTTP 状态和中性中文文案。service 返回 `*errs.Error`（`errs.New` / `errs.Newf` / `errs.Wrap` / `errs.Invalid`），handler 交给 `httpx` 写信封；未知错误一律 500 `internal_error`，原因只进日志。
- 前端 `panel/frontend/src/core/api.ts` 的 `SERVER_ERROR_CODES` 按同一张表解析，新增码两处同改；守卫是 `errs` 包的 `TestServerErrorCodesMatchFrontend`。
- 框架层的出口同样回信封：错方法 405 `method_not_allowed`（引擎开 `HandleMethodNotAllowed` 并挂 `httpx.NoMethod`，带 `Allow` 头）；请求体超限 413 `payload_too_large`（`httpx.BindJSON` 与幂等中间件按 `*http.MaxBytesError` 判；支付回调与 Telegram webhook 的超限照旧 400，对方不解析信封）；请求 ctx 到期（`httpx.Timeout`）后 handler 报的 5xx 且错误链含 `context.DeadlineExceeded`，由 `httpx.Errors` 改成 504 `timeout`——handler 自己另设的短期限到期不算。客户端取消只在原始请求 context 已取消且错误链明确含 `context.Canceled` 时分类，公共响应形状不变；前端没有信封时按状态兜底（405/413/504 各对应上面的码，502/503 是 `service_unavailable`）。
- 库的约束违例只经 `db.ConstraintErrors`（`panel/internal/pkg/db/constraint.go`）翻译成模块哨兵：各 repo 一张 `constraintErrs` 表（按约束名 ByName、按 SQLSTATE ByCode），不自己 import pgconn 判码、不用 `gorm.ErrDuplicatedKey` 一类逐个判断；要看码用 `db.AsViolation`（只在 repo 里），死锁与序列化失败用 `db.IsRetryable`。service 只用 `errors.Is(err, 本模块哨兵)` 判；翻译后的哨兵用 `%w` 包着原 PgError，对别的模块传上来的错误调 `db.AsViolation` 会把它的违例当成本模块的。
- LIKE / ILIKE 的用户输入一律经 `db.EscapeLike` / `db.ContainsPattern` 转义 `\ % _`，不再各写一份。

## 日志
- zap，字段带 req_id。请求日志只写路由模板（`c.FullPath()`，未匹配写 `-`），不写原始路径、完整 URL、查询串：订阅令牌是路径段。
- 出站 HTTP 失败先过 `log.StripURL(err)`（只留 scheme://host）再返回或记录，渠道密钥、Bot Token 可能在 URL 里。
- 敏感键名脱敏由 `NewRedactingCore` 统一做（键名表在 `panel/internal/pkg/log/redact.go`），加新的敏感字段名加进表里，不要各处手抹。
- 服务日志由进程内 lumberjack 滚动，不要再给它们配 logrotate。
- 请求取消的分类统一用 `errs.IsCanceled(ctx, err)`：操作所用的 ctx（请求链上传下来的）已取消，且错误链含 `context.Canceled`，或含 `os.ErrDeadlineExceeded`（pgx 取消落在写阶段时驱动把连接期限设成过去打断写，错误是 `*pgproto3.writeError: write failed: … i/o timeout`，pgconn 这条路径没换成 `context.Canceled`），才算客户端取消；数据库、限流、私有 DoH、订阅拉取与订阅附加设置快照的这类错误降到 Debug 或直接返回；独立 SQL、Redis、I/O 故障、`context.DeadlineExceeded`，以及请求没取消时出现的取消错误或 I/O 超时，仍按原错误级别记录，不能用错误字符串判断。守卫：`errs` 包的 `TestIsCanceled`；`db/cancel_pg_test.go` 用真实 pgx + GORM 证明取消、到期、独立 SQL 故障各自的错误形状（取消时驱动给的就是 `context.Canceled` 本身，到期是 `*pgconn.errTimeout`），`TestRealDriverCancelDuringWrite` 用卡住写的回环代理复现写阶段取消的 `write failed … i/o timeout`。

## 加密
- 主密钥只做根：子密钥经 HKDF 派生，用途串是 `panel/internal/pkg/crypto/keys.go` 的 `Info*` 常量（`InfoSeal`、`InfoHMACIP`、`InfoHMACNodeDevice`、`InfoSS2022ServerPSK` 等）。新用途新加一个 info 串，不复用已有的；已落了存量哈希或密文的 info 串不能改。

## 钱
- 规则见 `docs/architecture.md` 第 6 节。改钱的代码必须知道：库里 numeric(20,2) 元，repo 写入前 `money.Check` / `money.CheckNonNegative`（PG 会静默四舍五入，库里拦不住）；/v1 JSON 是整数分，经 `money.FromCents` / `money.ToCents` 换算；按比例的金额向零截断、只截一次，只在 service 的领域计算里算，SQL 里不做金额算术。

## 实时推送
- `panel/internal/pkg/realtime`：事件只带 topic 与定位 id，不带业务数据，客户端收到后经 REST 拉，权限过滤留在 REST。topic 常量在 `realtime.go`，新增 topic 同步前端 `core/query.ts` 的 `REALTIME_TOPICS`；守卫是 `realtime` 包的 `TestRealtimeTopicsMatchFrontend`。
- 由属主 service 在提交后发（`Publisher.Changed` / `Publisher.Notify`，配合 `tx.AfterCommit`）。发布失败只记日志，不回滚业务；没发出的次数（客户端取消不算）由 `Publisher.Failures` 计进进程内的 `redisx.Degraded`，系统状态页 sse 一项近 10 分钟内有就转 warn 并写累计次数（只是 serve 进程的，worker 的不在里面，2026-11-13 批 6.1）。

## Redis
- 客户端一律经 `redisx.New` / `redisx.Options` 构造：打开 `ContextTimeoutEnabled`，读写、拨号、等池超时收在同一量级，ctx 期限才对命令生效（go-redis 缺省不看 ctx 期限）。
- 会话、鉴权在 Redis 故障时回 503 `service_unavailable`，不放行。
- 限流用 `internal/pkg/ratelimit` 的 `Limiter`；试错计数（先占名额再验、通过后 `Reset`、没结论 `Release`，可选「第 N 次把期限改成暂停时长」）用同包的 `Counter`，不在模块里另写 Lua 计数器。

## 列表分页
- offset 分页的列表接口，limit、offset 一律经 `internal/pkg/pagination.Parse(c, 缺省, 上限)` 解析（游标分页、Top-N、导出上限不在此列）：非法值回 422 `validation_failed`，超上限截到上限。不手写 strconv，不把分页参数当字符串绑定。

## 站点地址（主域名）
- 面板拼出去的链接（邮件链接、支付回调与回跳、订阅链接兜底、canonical、Telegram webhook、内容 `{{siteUrl}}`、探测的门户源）只经 settings 的 `SiteURL(ctx)` 取（以 / 结尾）；人机验证来源核对、CoinPayments 验签候选、回跳白名单用 `SiteURLAliases(ctx)`（当前、改后 30 天内的上一个、配置的，去重）。消费方在自己已有的 settings 读取接口里加这两个方法，不另存配置字符串、不加 `UsePublicBaseURL` 一类注入。
- 值：后台站点设置的 `site.url`（`settings/service/site_url.go`），空就回落配置的 `public_base_url`。只收 `scheme://host[:port]`，生产只收 https，开发环境也收 http；不支持子路径（门户与后台都在根 / 下发、回调与订阅路径从根拼，nginx 不跟这个设置走，填子路径只会让链接 404）。主机名转小写、去末尾的点与默认端口，只收 IP 字面量或 `a-z0-9-.` 组成的名字（中文域名填 punycode）。
- 写：沿用 `POST /v1/settings/site`。新值非空且与存的不同时，事务外先经 `internal/pkg/safehttp`（生产拦内网与回环）GET `<新地址>/v1/site-config`：5 秒、不跟随跳转、200 + `application/json` + 带 `registration_mode`，不过回 422 `fields.url`「这个地址打不开本面板」；清空不核对。改动另写审计 `site.url_changed`（新旧值与生效值，域名不是秘密），同时把改之前的生效值写进 `site.url_previous`、把「认到什么时候」（改时 + 30 天，`siteURLPreviousFor`）写进 `site.url_previous_until`；过期或缺期限的旧值不进别名（旧域名停续后可能被别人注册）。
- 读：进程内快照，本进程提交后（`tx.AfterCommit`）立即失效，worker 等别的进程最多晚 30 秒（`siteURLTTL`）；读库失败回落配置值并 Warn，不缓存失败。用 `testkit.TxCtx` 的用例提交钩子不跑，改值之前别先读 `SiteURL`。
- nginx、面板证书、节点连面板的地址（`node_channel.go`、`UsePdndDist`）只看配置的 `public_base_url`，不跟主域名走；`grep -rn PublicBaseURL panel/internal` 只该剩 config、`wire.go` 的 `UseSiteURLConfig`、这两处与测试。运维顺序见 `panel/deploy/RUNBOOK.md` 第 15 章。

## 域名分工（2026-11-03，用户定：官网不走通信，通信不能开官网，订阅只给订阅用；2026-11-04 加支付）
- 支付域名（第四类）：支付回调地址前缀 `payment.notify_base_url` 的主机，没设就沿用官网域名；只收渠道的异步回调 `/v1/webhooks/payments/…`（用户付款后的回跳仍回官网）。设了独立支付域名后，官网域名上的回调路径回 404、支付域名上的其他路径也回 404，所以要先在各渠道后台把回调地址换成新域名、再设前缀，顺序反了回调会被拒。下面「三类」按「四类」读，数据来源多一个 `settings.PaymentCallback`。
- 三类域名：官网（`site.url`，用户端与后台）、订阅（订阅域名分组，`subscription` 模块，没登记就沿用官网域名；配置的私有 DoH 域名也算订阅类）、通信（`domain.node`，节点一键安装 `/pdnd/` 与节点 gRPC 的连接地址；空 = 配置的 `public_base_url`）。三类缺省都是安装时的那一个域名，分工不起作用。
- 强制在应用层：`internal/pkg/domainrole` 按路径把请求分成官网 / 订阅（`/<12 位十六进制>/<令牌>[/dns-query|/e]`、`/v1/sub-probe`）/ 通信（`/pdnd/…`），主机属于某一类却不属于请求要的那一类 → 回与「路径不存在」同形的 404；主机不属于任何一类（回环、IP、DoH 转发机）放行，`/healthz`、`/readyz` 不管。两个引擎（public、admin）都挂（`serve.go` 的 `roles`），主机表是 `internal/app/domain_roles.go` 的进程内快照 5 秒，数据来自 `settings.SiteURLAliases`、`settings.NodeURL`、`subscription.DomainBaseURLs`。
- 通信域名：`settings/service/node_domain.go`（`NodeURL` 生效值、`NodeURLStored` 存的值、`SetNodeURL`，格式规则同主域名但不做连通核对——它不该回应官网接口；写审计 `domain.node_changed`，快照 30 秒、本进程写后立即失效）；`GET/POST /v1/settings/domains`（写要重认证）。设了以后新签的安装命令、安装脚本里的默认下载源（`PdndInstallScript`，2026-11-07）、在线升级都用它当下载地址（用户 11-07 定：下载只用通信域名，官网域名不放行 /pdnd/）（`node/service` 的 `installTarget`；2026-11-04 起 gRPC 主机与端口不再跟它走，仍是配置的 `grpc.node.public_host`：通信域名可以走 CDN 代理，代理不支持 gRPC 的端口也不透传 mTLS，用户定「通信走小黄云，只用于下载」），gRPC 服务端证书的 SAN 仍带上它（`grpc.Options.ExtraHosts`，握手时发现主机列表变了就重签）；没设仍用配置值。已装好的节点按安装时写的地址连，不受影响。
- nginx：官网与订阅域名早有；通信域名另有 `PANDORA_NODE_DOMAINS`（`render-nginx.sh`，只放行 `/pdnd/` 三个 GET 路径，证书 `/etc/pandora/tls/node/<域名>/`）。把域名真的分开要三步：DNS 指到本机、配证书、在 deploy.env 登记并重渲染 nginx，再到后台填。分工只在应用层拦错域名，不替代这三步。

## 错误信封增量字段（2026-11-12 批 3，未部署）
- 保留 request_id，不新增同义 req_id。httpx 统一加 retryable（恒有）与 retry_after（正整数秒、有值才带，与 Retry-After 头相同）。可重试码：rate_limited、internal_error、service_unavailable、timeout、payment_in_progress；只表示重发可能成功，不保证未提交，也不保证写重试安全。
- 前端 core/api.ts 解析进 ApiError.retryable / retryAfterSeconds。旧信封与 nginx 信封可能没有，保留 undefined；不新增自动重试，不改变幂等键和现有重试逻辑。本批不声称事务是否提交：现有错误没有这个事实，不能猜 false。
