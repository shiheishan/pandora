---
paths:
  - "panel/internal/module/auth/**"
---

# 登录会话（auth）：会话（Redis）

- refresh cookie 是 `<sid>.<代数>.<随机串>`，第 g 代的随机串 = `refreshSecret`：`HMAC(InfoHMACRefresh, sid ‖ 0 ‖ rt_seed ‖ 0 ‖ g)`，`rt_seed` 是会话建立时的随机种子（存 Redis），登录是第 0 代；Redis 存种子明文与当前、上一代的哈希。不要去掉种子：sid 不保密（审计、会话列表），没有种子时只泄漏主密钥就能算出任意会话的第 0 代。读出会话后先 `refreshAuthentic` 核真伪：假值只回 401、不吊销。Logout 凭本会话任一代真值都吊销。轮换用 Lua 原子 CAS 换成第 g+1 代；`refreshGrace` 内拿上一代来不改状态，发 access 并把当前那一枚原样再发一遍（轮换响应丢了、前端超时放弃的旧请求晚到，都不会把别人手里那枚换掉）；超出宽限再用上一代、或拿出更早的任一代（被人连换了几次），都是重放，整条会话吊销并写 `session.refresh_reuse` 审计（`refreshReused`）。不要改成「宽限内发一枚新的随机值」或「对不上的真值只回 401」：前者让偷到上一枚的人把合法用户那枚挤出记录，后者让偷到当前那枚的人连换两次就把合法用户静默踢掉。守卫：`session_test.go` 的 `TestRefreshLostResponseRecovers`、`TestRefreshGraceThenRotateStillDetectsReuse`、`TestRefreshLateGraceDoesNotDisturbCurrent`、`TestRefreshDoubleRotateDetectsReuse`、`TestRefreshRandomSecretDoesNotRevoke`，`session_refresh_test.go` 的 `TestRefreshSeedBindsValue`、`TestRefreshOtherSessionValueDoesNotRevoke`、`TestLogoutWithOlderGenerationRevokes`、`TestRefreshEmptySeedNeverAuthentic`。
- 每个用户有凭据纪元（`uepoch:`）：登录在验口令之前读纪元，建会话时纪元变了（期间改密、被停用）就不建。吊销用户会话一律经 `SessionRevoker.RevokeUser`：事务里先删 Redis 会话，Redis 失败回 `errs.Unavailable` 让业务事务回滚，提交后再扫一遍并推进纪元。
- 后台会话有绝对寿命与空闲超时（`AdminSessionTTL`、`AdminIdleTimeout`），门户只有绝对寿命。`last_seen` 按 `lastSeenEvery` 节流写。
- Lua 脚本会拼出不在 KEYS 里的键，只适用于单实例 Redis（部署就是单实例）；要上集群先改脚本。
- 登录失败计数按账号跨门户与后台共用（邮箱不存在时用邮箱哈希）：先原子占名额再验口令，窗口内第 11 次起口令对也 429；成功清零，没有结论的结果退回名额（`panel/internal/module/auth/service/login.go`）。`pandora admin reset-password` 成功后调 `ClearLoginFailures`。
- 登录失败审计记 anonymous，被撞账号只作 ResourceID；同一邮箱或同一 IP 在窗口内只记一条（`loginFailed`）。
- 邮件链接免密登录（`panel/internal/module/auth/service/mail_link.go`，`signup.mail_link_login` 开且配好发信才可用，否则 403；降级开关 `notify.email`（暂停邮件投递）开着时第 1 步回 503，只看设置）：第 1 步读开关用 `SignupWithoutSecret`（不解封 secret）；链接拼在 settings 的 `SiteURL` 上（主域名），令牌不绑域名（旧域名上的 hash 路由照常能用）；令牌一次性、15 分钟、Redis 只存哈希、同一用户只留最新一条、签发时记凭据纪元（之后改密、停用、后台改邮箱、注销即失效）；第 1 步开了人机验证时先过人机验证（auth 经 `MailLinkCaptcha` 端口调 identity 的 `VerifyCaptcha`，action `mail_login`，放在限频之前），再按邮箱 15 分钟 3 次限频，然后才看账号（没注册与管理员回「该邮箱未注册」、停用回「账号已停用」，见上面「对外口径」）；第 2 步与快捷登录一样建门户会话（`amr` 记 `mail_link`），管理员不能用。

> 从 `module-identity.md` 拆出，按路径单独加载，文字未改。
