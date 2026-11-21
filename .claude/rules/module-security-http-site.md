---
paths:
  - "panel/internal/module/security/service/score*"
  - "panel/internal/module/security/service/challenge*"
  - "panel/internal/module/security/service/analysis*"
  - "panel/internal/module/security/service/alerts.go"
  - "panel/internal/module/security/service/alerts_test*"
  - "panel/internal/module/security/handler/challenge*"
---

# 防御中心：风险评分与蜜罐、网站防御、人机验证、门户只收 IPv4

- 风险评分与蜜罐、网站防御、告警、IP 归属（2026-11-03，迁移 00087）：`guard.Service.Check` 返回 `pass | block | honeypot`（订阅 handler 的 `Guard` 接口同值）；顺序 allow 名单 → deny 名单 → 按来源网络 → 每分钟上限（范围各自的 `scopePolicy`）→ 评分（只订阅，`score.go`：线索与分值写在常量里，三档线 0 = 不启用）。`honeypot` 交给 `subscription.Service.Decoy`（`decoy.go`）：与真订阅同格式、节点是 RFC 5737 文档地址的占位线路、不读库。网站入口经 `route.Kit.Guard`（`Kit.Site()`，serve.go 的 `siteGuard`）挂在登录、快捷登录、邮件登录、注册、找回密码、后台登录上，被拦回 429「操作太频繁」。疑似泄露用 Redis HyperLogLog 数同一令牌 24 小时的不同来源 IP（`guard:tip:`），到 `alert_leak_ips` 每令牌每天一次（`guard:tleak:` 标志）入队，后台循环经 `Alerter`（app 适配 notify 的 `NotifyAdminsDefense`）发管理员群组；每小时命中数到 `alert_hits_per_hour` 同样告警。`GET v1/guard/ip-analysis` 用 `FetchSource`（app 适配 subscription 的 `TraceFetchIPs`）取头部 5000 个来源 IP，逐个 `ClassifySource` 后汇总。`guard.Service.MissingPorts` 列 `IPClassifier`、`Alerter`、`FetchSource`，漏接启动即失败。repo 的 `settingsUpdates` 有测试核对覆盖 `model.Settings` 的每一列，加设置列漏写会让测试失败。切换与回退预案见 `docs/defense-integration-plan.md` 第 7 节。
- 名单命中告警（2026-11-21，`service/alerts_listhit.go`）：来源 IP 命中 IP 拦截名单（原因 `ip_deny`，订阅与网站范围都算，监控模式「本应拦」也算）就在 `Check` 里非阻塞登记，后台循环经 `Alerter` 告警（警告级，带 `ip=` 溯源链接）；同一 IP 同一天（UTC）一条、一天最多逐个告 50 个来源，再多只发一条汇总，不为名单命中加新开关。
- 异常来源先过人机验证（2026-11-03，迁移 00088 `guard_settings.site_challenge`，缺省关）：网站入口在拦截模式下命中「按来源 IP 每分钟上限 / 机房与云厂商 / 公开扫描器」（`challengeable`，名单的 deny 不算）且 `site_challenge` 开着、人机验证已配好（`Challenger.ChallengeConfig` ok，进程内缓存 30 秒）时，`Check` 返回 `DecisionChallenge`（事件结果 `challenged`，计入命中），`siteGuard` 回 403 `captcha_required`（`errs.CaptchaRequired`）；这个来源 IP 已过验证（Redis `guard:solved:<ip>`，15 分钟）时这三类命中直接放行。没配好人机验证或没开挑战时退回直接拦；监控模式只记「本应拦」不挑战。`guard.Service.MissingPorts` 加了 `Challenger`（app 装配 `UseChallenger(identitySvc)`）。
- 用户门户只接受 IPv4（2026-11-05，迁移 00102 `guard_settings.site_require_ipv4`，缺省关）：开着时公开引擎的 `requireIPv4`（`app/ipv4_only.go`，排在 Authenticate/DomainGuard 之后）对 IPv6 来源拒绝两类请求——`POST /v1/auth/*`（登录、注册、找回、刷新）和带登录态的任何请求，回 403 `forbidden` 与提示「请切换到 IPv4」；匿名公开读取、订阅拉取、支付回调、节点通道不受影响，后台引擎不挂。读 `guard.Service.RequireIPv4()`（快照，热路径不查库）。 被拒记进防御总览（网站范围、已拦、原因 `ipv6_rejected`，不计入每小时命中告警），登录类尝试另记一条事件（`Service.RejectIPv6`）。订阅泄露检测数“不同来源 IP”时 IPv6 按 /64 归一（`sourceNet`）。
- 挑战接口 `GET /v1/guard/challenge`（给前端 provider 与 site key，没配好为 `{captcha:null}`）、`POST /v1/guard/challenge {token}`（`SolveChallenge`：按来源 IP 每分钟 10 次严格限流 → identity 的 `VerifyChallenge`，action `guard_challenge` → 记已通过），门户与后台两个引擎都挂、不登录、不经防御判定；失败回人机验证的 422 `fields.captcha`。注册设置新增 `signup.captcha_mode`（`always` 缺省 / `suspicious`）：`suspicious` 时口令登录、注册、找回、邮件登录平时不验（`Signup.CaptchaRequired()` 为假，`signup-config` 与 `login-config` 的 `captcha` 为 null，页面不出验证部件），只在被挑战时由全局弹窗验；`always` 与以前完全一样。

> 从 `module-security-http.md` 拆出，按路径单独加载，文字未改。
