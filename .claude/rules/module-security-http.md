---
paths:
  - "panel/internal/module/security/**"
---

# 防御中心 HTTP 规则（security 模块）

> 从 `panel-http.md` 拆出的小节，文字未改。其余规则在 `panel-http.md`；完整原文见 `docs/rules-history/`。

> 按路径再拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 风险评分与蜜罐、网站防御、人机验证挑战、门户只收 IPv4 → `module-security-http-site.md`（`service/score*`、`challenge*`、`analysis*`、`alerts.go`、`handler/challenge*`）
> - 行为判定、案件、溯源、水印、节点侧画像、登录与注册来源 → `module-security-http-behavior.md`（`service/behavior*`、`cases*`、`verdicts*`、`profile*`、`simulate*`、`trace_mark*`、`node_side*`、`login_source*`）
> - 网关历史归档、探测路径、拦截报告、拦截记录标账号、首页排行、每日额度与自动临时封禁 → `module-security-http-reports.md`（`gateway_history*`、`probe*`、`block_report*`、`event_owners*`、`top_hits*`、`autoban*`）

## 防御中心（guard，2026-11-03）
- 订阅拉取与私有 DoH 在限流之前先过 `guard`：`subscription/handler` 的 `Guard` 接口（`Check(ctx, scope, ip, ua, token) bool`，`UseGuard` 注入，`serve.go` 装配），被拦时回与失败同形的响应（拉取 = 伪装 404，DoH = `httpx.NoRoute`）。判定只读进程内快照（`security/service/snapshot.go`，原子替换），不查库；事件与小时计数由 `Run` 每 10 秒批量落库、30 秒重读名单、每小时清保留期（事件 30 天、汇总 400 天），只在 serve 里跑。缺省 `monitor`（只记「本应拦」不拦），切 `enforce` 是后台的写（要重认证）。名单优先级：任一 allow 命中放行；否则令牌、IP、UA 的 deny 命中即拦；再看按来源 IP 每分钟上限（0 = 不额外限）。令牌只存 sha256。
- 后台接口 `GET v1/guard/{overview,settings,rules,events}`、`PUT v1/guard/settings`、`POST v1/guard/rules`（`values` 最多 1000 行）、`DELETE v1/guard/rules/:id`；写要近期重认证，不挂幂等（名单有唯一约束，重发不会重复加）。表在 `00085_guard.sql`。
- 按来源网络判定（2026-11-03，迁移 00086）：不另存云 IP 段，复用 node 模块的 IP 情报——`security/service` 的 `IPClassifier`（`ClassifySource(ctx, addr) ipintel.Class`，app 装配时 `guardSvc.UseIPClass(nodeSvc)`）。设置 `block_datacenter` / `block_scanner` 打开后，订阅拉取里来源分类为机房（含云厂商）或公开扫描器、且把握为 high 的判为命中（原因 `datacenter_ip` / `scanner_ip`，事件 `detail` 写 AS 名）；中把握不动、住宅与手机网络不动、范围只管订阅；IP 白名单照样压过它。监控模式下打开开关只记「本应拦」，用来先看真实占比，再决定切拦截。
- 判定顺序 allow 名单 → deny 名单 → 按来源网络 → 猜链接 → 每日额度 → 每分钟上限 → 评分（只订阅）；`Check` 返回 `pass | block | honeypot | challenge`。热路径只读快照、只动进程内缓冲与 Redis，不查库；落库都在 `Run` 的后台循环里。`MissingPorts` 列的端口漏接启动即失败；可选端口（`NodeSide`、`BlockedSubs`、`UsePaid` 等）没接时对应功能不跑，不算 MissingPorts。
- 行为判定只标记「关注 / 建议封禁」，不自动封号；每日拉取额度与自动临时封禁的开关默认都不开（用户定，免得误杀）；探测路径只统计，不进判定、不自动封；拦截报告只报告，不改拦截、不封号。
- 登录与注册来源**只存归类结果**，不存 IP 也不存哈希；网关历史不参与实时统计、评分、名单或自动封禁，不开放 HTTP 写口。

- 防御总览合计与趋势必须带齐每种处置结果（含 `challenged`），否则前端 zod 约定不符、整页「读取失败」（11-03 加 challenged 时漏了总览，`handler/overview_shape_test.go` 守着）；事件落库按（范围、结果、原因、来源 IP、令牌）一分钟内去重（`service/event_dedup.go`），重复的只进计数，事件列表不被重试与扫描淹没。
- 收银台付款方式两步选（11-05，用户指出「先选渠道再出详情」）：`GET /v1/payment-methods` 每项多 `provider_name`（渠道显示名）；前端 `PayMethodPicker` 按渠道分组（`catalog.ts` 的 `methodGroups`）：先选渠道（momo、奈何桥、USDT…各一张卡，11-09 起两列小卡），渠道下有多个支付类型（支付宝/微信，USDT 的各条链）才出第二步类型胶囊（紧跟渠道卡，「选支付类型」只给读屏）；只有一个类型的渠道不出。选中的仍是具体方式，后面付款流程不变。

## 防御中心：加固批（2026-11-07，防御审核 H1–H4）
- UA 放行只豁免 UA 相关的判定（UA 黑名单、评分里的 UA 分）：UA 是调用方自己填的，可伪造。只有 IP 放行与令牌放行（不可伪造）整体放行；UA 放行的请求照走 IP、令牌黑名单、来源网络、猜链接、按来源限流和评分里的来源分（`check.go` 的 `uaTrusted`，`simulate.go` 同口径）。
- 按来源限流与猜链接计数都按 `sourceNet` 计键：IPv4 原样，IPv6 取 /64，同一 /64 里换地址换不到新额度。认证接口的 `ratelimit.ByIPPrefix` 是 /24 与 /48，口径不同，不要混用。
- 名单写入防自锁（`service/rules.go`）：IP 规则的网段 IPv4 不能比 /16 宽、IPv6 不能比 /32 宽（放行、拦截都一样）；拦截规则不能包含发起请求的来源地址（`reqmeta.From(ctx).IP`）；整批任一条不合规就整批 422 `fields.values`，不落库。后台登录挂在站点防御后面，站点范围拦了自己会连后台一起锁，逃生口是本机 `pandora admin guard-reset`（见 `panel-app.md`）。
- 写操作收原因但选填（`reason`，去空白后 ≤200 个字，超长 422 `fields.reason`，空串放行；11-10 后台重做第五批起，此前必填）：`PUT guard/settings`、`POST guard/rules`、`DELETE guard/rules/:id`（删除带请求体 `{reason}`，没有请求体按空处理）；案件停用 `POST guard/cases/:id/suspend` 的 `reason` 同样选填（≤2000 字）。审计记具体值：加名单记 `values`（最多 100 个，超出写 `values_total`；令牌只记哈希前 12 位）和原因，删名单记被删的值和原因，设置保存记原因。`guard/simulate` 的请求体沿用设置的形状，带的 `reason` 忽略。

## 告警中心（2026-11-10，迁移 00126）
- `GET v1/alerts`、`POST v1/alerts/:id/ack`、`POST v1/alerts/ack-all`（notify 模块，`handler/alerts.go`）：只要登录，不挂幂等（确认只改「算不算待处理」，重发结果一样）；`TestAdminRoutesRequireAuth` 逐条钉住。口径见 module-notify.md「告警中心」。
