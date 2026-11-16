---
paths:
  - "panel/internal/module/identity/**/two_factor*"
  - "panel/internal/module/identity/**/legacy_password*"
  - "panel/internal/module/auth/**/two_factor*"
  - "panel/internal/module/auth/service/store_two_factor*"
---

# 身份（identity）：两步验证、迁入账号的旧口令

## 迁入账号的旧口令（V-77，2026-11-04，迁移 00093，迁移专用、限期）
- 从 Xboard 迁来的账号口令是 bcrypt，`user_passwords.phc` 仍只收 Argon2id；迁入的 bcrypt 哈希放 `user_legacy_passwords`（只收 `$2a/b/x/y$`）。`Authenticate` 在账号没有 Argon2id 口令、但有旧哈希时走 `authenticateLegacy`（`service/legacy_password.go`）：用 bcrypt 验（口令超过 72 字节照 PHP 截断），验过先判账号状态（停用回 `ErrAccountInactive`、不换哈希），再在同一个并发名额里算 Argon2id、写 `user_passwords`，触发器 `user_passwords_clear_legacy`（INSERT/UPDATE/DELETE 都触发）同时删旧哈希——所以改密、重置、清除口令之后旧口令不再可用。
- 旧哈希保留 `LegacyPasswordRetentionDays`（730，用户 11-04 定两年）天，`retention:identity` 清理；超期没登录的账号走找回密码。写入旧哈希的迁入工具已于 2026-11-13 删除（批 4.9），不再有新的旧哈希写进来；测试里直接写表造数据。迁移结束、旧哈希清空后，这套兼容代码与表整体删除（不留长期双轨）。

## 两步验证（TOTP，2026-11-13 批 7，迁移 00146，用户定「2FA 和正常登录都支持」）
- 账号自选开关，用户端与后台都能开；没开的照常一步登录。开了的账号，口令登录（门户、后台）与邮件链接登录第一步通过后**不建会话**，只回 `{two_factor_required: true, challenge, expires_in}`（不种 cookie）；再 `POST /v1/auth/login/second-factor` `{challenge, code}` 交动态码或恢复码才建会话、发令牌（`auth/service/two_factor.go` 的 `CompleteSecondFactor`）。快捷登录链接由已过两步的会话签发，不再要第二步（工程取舍）。用户 11-13 定：邮件链接登录也要动态码。
- 待验证凭证：Redis 只存哈希，5 分钟（`secondFactorTTL`），每张最多试 5 次（`secondFactorAttempts`），绑定域（门户的凭证拿到后台交回 401），记第一步之前读到的凭据纪元（两步之间改了密、被停用就不建会话）。过期、作废、试满一律 401「验证已超时，请重新登录」；码错 422 `fields.code`「动态码不正确或已用过」。
- 失败计数：第二步的错码计进同一个账号登录失败计数（`lf:`），第一步口令对时只退回名额、不清零，所以口令与动态码合起来 15 分钟最多错 10 次，重新输口令换不来新额度（守卫 `TestSecondFactorSharesFailureCounter`）。会话 `amr` 记 `[第一步, otp|recovery_code]`。
- 表（属主 identity）：`user_totp`（每账号至多一行；密钥只存封存密文，AAD `identity.user_totp:<用户 id>`；`enabled_at` 为空是扫了码还没输对的待开启态，重新生成覆盖；`last_step` 是最近用过的时间片，同一时间片的码不能用第二次）、`user_totp_recovery`（10 个一次性恢复码只存 HMAC `InfoHMACIdentity` + `totp-recovery:<用户 id>:<码>`，用过记 `used_at`）。算法用 `github.com/pquerna/otp`（SHA1、30 秒、6 位、前后各容一个时间片），不自己写。恢复码明文格式 `xxxxx-xxxxx`（字母表去掉 0 1 i l o），校验时大小写、空格、短横线不论。
- 「我的」四个接口（门户、后台同一组，`handler/two_factor.go`，登录即可、没挂幂等）：`GET /v1/me/two-factor`（`{enabled, enabled_at, recovery_codes}` 剩余数）、`POST …/setup`（`{secret, otpauth_url, qr}`，qr 是 PNG data URL；已开启 409「两步验证已经开启」）、`POST …/enable` `{code}`（没生成过 409「请先生成二维码并用验证器扫码」，码错 422；成功回 10 个恢复码明文，只给这一次）、`POST …/disable` `{password, code}`（口令错 **422 `fields.password`「当前密码不正确」，不是 401**，前端不用 `passwordCheck`；没开 409「这个账号没有开启两步验证」）。
- 后台替用户关闭：`POST /v1/users/:id/two-factor/reset` `{reason?}`（原因选填 ≤500 字；没开 409）；用户详情多 `two_factor` 布尔。管理员自己的验证器和恢复码都丢了，只走本机命令 `pandora admin reset-2fa --email`（见 panel-app.md），不做成 HTTP 接口。注销（`DeleteUser`）在同一事务里删掉整组；彻底删除经 `DeleteUser`，用户行保留为空壳，外键不受影响。
- 审计动作 `user.two_factor_enabled` / `_disabled` / `_reset` / `_recovery_used`（前端 `ACTION_NAMES` 已登记）。守卫：`two_factor_pg_test.go`（开启、重放、恢复码只用一次、关闭与后台关闭）、`auth/service/two_factor_test.go`（跨域凭证、共用失败计数）、`auth/handler/two_factor_test.go`（两个入口的响应形状、不种 cookie）。

> 从 `module-identity.md` 拆出，按路径单独加载，文字未改。
