---
paths:
  - "panel/internal/module/identity/**"
  - "panel/internal/module/auth/**"
---

# 身份（identity）与登录会话（auth）

> 部分小节已拆到 `module-identity-ops.md`（按路径单独加载）。

> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 会话（Redis）、邮件链接登录 → `module-identity-session.md`（`auth/**`）
> - 注册与登录设置、邀请 → `module-identity-signup.md`（`captcha*`、`signup_policy*`、`registration*`、`invite*`、`referr*`）
> - 后台改用户、注销、彻底删除、用户组、批量 → `module-identity-admin-edit.md`（`admin_edit*`、`account*`、`purge*`、`groups*`、`ops_*`）
> - 两步验证、迁入账号的旧口令 → `module-identity-credentials.md`（`*two_factor*`、`*legacy_password*`）

## 分工
- identity 管用户、口令、注册、找回密码、改密、邀请码、用户组与后台用户管理；auth 管登录、refresh、登出、重认证、快捷登录、管理员名单。会话状态全在 Redis（`panel/internal/module/auth/service/store.go`），PG 里 auth 只有管理员名单。
- 两边互相要的能力走 `panel/internal/module/identity/service/ports.go` 的接口：`SessionRevoker`、`AdminGuard`、`StaffGuard` 由 auth 实现，`VerificationMailer` 由 notify 实现，启动时 `Use*` 注入。改这些接口要同时改实现方。
- 注册试用、注销与解绑走 `ports_xb.go`：`TrialGranter`、`AccountCloser` 由 subscription 实现，`OrderCanceller` 由 order 实现，`CommissionVoider`（注销时锁佣金、作废未打款的佣金与申请中的提现，有已批准未打款的提现时拒绝）由 commission 实现，`TelegramUnbinder` 由 notify 实现；没注入时调用处回 Internal，`MissingPorts` 会列出来（wire.go 启动时检查）。
- 后台权限只分有和没有：在管理员名单里且账号 active 就能做全部后台操作，没有角色和权限码（用户 2026-10-12 定）。

## 账号存在与否的对外口径（用户 11-09 定：「没有用户那你就说没有，管理员需要保护，其他用户的就正常做回复」）
- 门户如实回，普通用户不再防枚举：登录邮箱没注册 404 `ErrEmailNotRegistered`「该邮箱未注册」、口令错 401 `ErrInvalidCredentials`「密码错误」；注册第 1 步邮箱已有账号 409 `ErrEmailTaken`（第 2 步之前被别人抢注同样回它）；注册的其余拒绝各自一句：`ErrRegistrationClosed`、`ErrInviteRequired`、`ErrInviteInvalid`、`ErrRegistrationExpired`（令牌无效、用掉或次数用完），验证码错回 422 `errCodeInvalid`；找回密码第 1 步与邮件链接登录第 1 步邮箱没注册回「该邮箱未注册」、停用账号回停用。邮箱不存在时登录仍 `dummyVerify`（占名额、限流照旧）。成功提示随之写死（「验证码已发送」「登录链接已发出」），不再写「如果这个邮箱已注册」。
- **管理员账号在门户一律当作没注册**：登录（口令对或错）、找回第 1 步、邮件链接第 1 步都回 `ErrEmailNotRegistered`（auth 的 `credentialError` 与登录里的 staff 分支、`reset.go`、`mail_link.go`），审计里仍记 staff_portal_blocked；注册第 1 步对管理员邮箱照旧签发令牌、不发码（与没注册的邮箱看起来一样），第 2 步走到建号时回 `ErrRegistrationExpired`。守卫：auth `TestLoginPublicExplicitErrors`、`TestLoginStaffPortalBlocked`、`TestStartMailLoginNoMailForIneligible`，identity `TestPGStartRegistrationExistingEmail`、`TestPGCompleteRegistrationEmailTakenMeanwhile`、`TestPGPasswordResetFlow`。
- 后台入口不变（IAM-006）：口令错、用户不存在、不是管理员一律同一个 `errInvalidCredentials`「邮箱或密码不正确」。
- 停用 / 封禁账号**口令对时**回 403 `errAccountDisabled`「账号已停用」（用户 10-21 定）：门户一律这样回；后台只对管理员名单里的人这样回，其余同口令错。前提是 identity 只在 `verifyPHC` 通过之后才回 `ErrAccountInactive`，不许把状态判断提前（否则不知道口令的人也能探出停用状态）；口令对也计一次登录失败（第 11 次 429），不建会话。快捷登录第 2 步遇停用账号同样回它；邮件链接第 2 步先比凭据纪元、停用会推进纪元，所以停用前签发的链接通常回「登录链接无效或已过期」，只有状态已改、纪元还没推进的竞态才回「账号已停用」。已知代价：拿到停用管理员正确口令的人，在后台入口从 403 / 401 能看出它是不是管理员（账号活跃时正确口令本来就看得出，增量很小），不当成泄漏处理。守卫：auth 的 `TestLoginDisabledPublic`、`TestLoginDisabledCountsAsFailure`、`TestLoginDisabledAdminAudience`、`TestQuickLoginDisabledAccount`，identity `flows_pg_test.go` 断言停用账号口令错仍是 `ErrInvalidCredentials`。
- 找回密码第 2 步一切「对不上」（没有码、过期、次数用完、账号不可用）统一回 `errCodeInvalid`。

## 口令与 Argon2id
- Argon2id 走 `passwordHasher` 的两道并发闸（public、admin 各一），排不上回 503；一律在事务外算好再开事务（`panel/internal/module/identity/service/password.go`）。参数内嵌在 PHC 串里，调强后随登录静默重算。
- 口令策略只有长度与「同时含字母和数字」，不加大写、符号组合规则。管理员（`StaffGuard.IsStaff`）至少 12 位：看账号不看入口，从门户改密也一样（`validatePassword`）。
- 改密：15 分钟错 5 次后一律 429；成功后门户保留当前会话、吊销其余，后台连当前会话一起吊销（`ChangePassword`）。

## 管理员与用户管理
- 停用、封禁用户前在同一事务里过 `AdminGuard`：是最后一个有效管理员就 409。批量停用同源账号跳过管理员（`DisableIPClusterAccounts`）。
- 管理员不能走门户自助找回密码，只能用 `pandora admin reset-password`。
