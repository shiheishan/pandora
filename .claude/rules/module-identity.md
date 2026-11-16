---
paths:
  - "panel/internal/module/identity/**"
  - "panel/internal/module/auth/**"
---

# 身份（identity）与登录会话（auth）

> 部分小节已拆到 `module-identity-ops.md`（按路径单独加载）。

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

## 会话（Redis）
- refresh cookie 是 `<sid>.<代数>.<随机串>`，第 g 代的随机串 = `refreshSecret`：`HMAC(InfoHMACRefresh, sid ‖ 0 ‖ rt_seed ‖ 0 ‖ g)`，`rt_seed` 是会话建立时的随机种子（存 Redis），登录是第 0 代；Redis 存种子明文与当前、上一代的哈希。不要去掉种子：sid 不保密（审计、会话列表），没有种子时只泄漏主密钥就能算出任意会话的第 0 代。读出会话后先 `refreshAuthentic` 核真伪：假值只回 401、不吊销。Logout 凭本会话任一代真值都吊销。轮换用 Lua 原子 CAS 换成第 g+1 代；`refreshGrace` 内拿上一代来不改状态，发 access 并把当前那一枚原样再发一遍（轮换响应丢了、前端超时放弃的旧请求晚到，都不会把别人手里那枚换掉）；超出宽限再用上一代、或拿出更早的任一代（被人连换了几次），都是重放，整条会话吊销并写 `session.refresh_reuse` 审计（`refreshReused`）。不要改成「宽限内发一枚新的随机值」或「对不上的真值只回 401」：前者让偷到上一枚的人把合法用户那枚挤出记录，后者让偷到当前那枚的人连换两次就把合法用户静默踢掉。守卫：`session_test.go` 的 `TestRefreshLostResponseRecovers`、`TestRefreshGraceThenRotateStillDetectsReuse`、`TestRefreshLateGraceDoesNotDisturbCurrent`、`TestRefreshDoubleRotateDetectsReuse`、`TestRefreshRandomSecretDoesNotRevoke`，`session_refresh_test.go` 的 `TestRefreshSeedBindsValue`、`TestRefreshOtherSessionValueDoesNotRevoke`、`TestLogoutWithOlderGenerationRevokes`、`TestRefreshEmptySeedNeverAuthentic`。
- 每个用户有凭据纪元（`uepoch:`）：登录在验口令之前读纪元，建会话时纪元变了（期间改密、被停用）就不建。吊销用户会话一律经 `SessionRevoker.RevokeUser`：事务里先删 Redis 会话，Redis 失败回 `errs.Unavailable` 让业务事务回滚，提交后再扫一遍并推进纪元。
- 后台会话有绝对寿命与空闲超时（`AdminSessionTTL`、`AdminIdleTimeout`），门户只有绝对寿命。`last_seen` 按 `lastSeenEvery` 节流写。
- Lua 脚本会拼出不在 KEYS 里的键，只适用于单实例 Redis（部署就是单实例）；要上集群先改脚本。
- 登录失败计数按账号跨门户与后台共用（邮箱不存在时用邮箱哈希）：先原子占名额再验口令，窗口内第 11 次起口令对也 429；成功清零，没有结论的结果退回名额（`panel/internal/module/auth/service/login.go`）。`pandora admin reset-password` 成功后调 `ClearLoginFailures`。
- 登录失败审计记 anonymous，被撞账号只作 ResourceID；同一邮箱或同一 IP 在窗口内只记一条（`loginFailed`）。
- 邮件链接免密登录（`panel/internal/module/auth/service/mail_link.go`，`signup.mail_link_login` 开且配好发信才可用，否则 403；降级开关 `notify.email`（暂停邮件投递）开着时第 1 步回 503，只看设置）：第 1 步读开关用 `SignupWithoutSecret`（不解封 secret）；链接拼在 settings 的 `SiteURL` 上（主域名），令牌不绑域名（旧域名上的 hash 路由照常能用）；令牌一次性、15 分钟、Redis 只存哈希、同一用户只留最新一条、签发时记凭据纪元（之后改密、停用、后台改邮箱、注销即失效）；第 1 步开了人机验证时先过人机验证（auth 经 `MailLinkCaptcha` 端口调 identity 的 `VerifyCaptcha`，action `mail_login`，放在限频之前），再按邮箱 15 分钟 3 次限频，然后才看账号（没注册与管理员回「该邮箱未注册」、停用回「账号已停用」，见上面「对外口径」）；第 2 步与快捷登录一样建门户会话（`amr` 记 `mail_link`），管理员不能用。

## 管理员与用户管理
- 停用、封禁用户前在同一事务里过 `AdminGuard`：是最后一个有效管理员就 409。批量停用同源账号跳过管理员（`DisableIPClusterAccounts`）。
- 管理员不能走门户自助找回密码，只能用 `pandora admin reset-password`。
- 删用户组先锁组、数组内用户（有就 409），再按引用统计拦权限组名单、套餐可见名单、优惠券（409，`ensureGroupUnused`），再删（`DeleteGroup`）。套餐可见名单里引用着这个组的套餐都算（套餐没有归档了，2026-11-05），要先在套餐里解除。组内人数（删组判断与后台列表的 `users`）不算已注销账号：它们改不了组（`AssignGroup` 409），删组时在同一事务里经 `DetachDeletedFromGroup` 把它们的 `user_group_id` 清空（外键是 RESTRICT，不清删不掉；11-02 修，之前组里只要有过一个注销账号就永远删不掉，守卫 `TestPGDeleteGroupWithDeletedMember`）。用户组专属价已删（10-16，00056 删 `prices.user_group_id`），组的引用统计只剩套餐可见、优惠券、权限组。组的 code 建后不可改。
- 用户组停用（用户 10-14 定 B，`user_groups.status` active / disabled，`SetGroupStatus`，`POST /v1/user-groups/:id/status`，幂等、写审计 `user_group.status_changed`，可再启用）：只挡新成员——`AssignGroup` 对不在该组的用户回 409（本来就在组里再提交同组不拦），批量生成入队回 422 `fields.group_id`「分组已停用」、执行时复查（`errGenerationGroupDisabled`，任务失败）；读组状态用 `repo.GroupStatus`（FOR SHARE，与停用、删组互斥）。已有成员完全不受影响：门户、订阅拉取、节点名单、订阅域名都不看 status。后台各处的分配下拉隐藏停用组（前端，见 screens-admin-users）。
- 批量生成账号是 asynq 任务 `identity:generate_users`：请求只登记任务、写审计、提交后入队；任务 ID 带认领代数 `attempts`，`reconcile:user_generation` 每分钟补排卡住的任务并清过期结果。结果含明文初始口令，只存密文（`generationResultAAD`），只有提交人能下载、要近期重认证、每次下载记审计，24 小时后清密文。
- 用户导出、按条件预览、群发收件人、批量封禁与用户列表共用同一套筛选（`UserFilter`，见下面「后台用户列表的筛选」）；导出审计写不进去就整单失败，不交出名单（`ExportUsers`）。CSV 单元格过 `CSVCell`。

## 注册与登录设置（settings 的 signup 组，2026-10-14）
- 人机验证（reCAPTCHA v2 / v3、Turnstile）在注册第 1 步、找回密码第 1 步、邮件链接登录第 1 步、口令登录（门户与后台，`POST /v1/auth/login` 带 `captcha_token`）校验（`captcha.go`），没开时不查；第三方校验接口连不上回 422 `fields.captcha`，不放行。服务商回的 `hostname` 必须是 settings `SiteURLAliases` 里某个地址的主机名（当前主域名、改之前的那个、配置的 `public_base_url`：改域名期间旧域名上打开的页面也是本站；一个都取不到时按不可用处理）；v3 的 `action` 必须与入口一致（`register`、`password_reset`、`mail_login`、`login`，前端 `getToken` 传同一个值）。口令登录经 auth 的 `LoginWithCaptcha`（HTTP 入口只调它，不再直接调 `Login`）：先验人机验证、再查账号占失败名额，所以没过验证码的请求不占账号的失败计数（脚本不能不解验证码就把别人账号刷到暂停）、验证码错时对外只有 `captcha` 字段的 422、不暴露账号存不存在、不写登录失败审计；没装配 `UseLoginCaptcha` 时失败关闭。后台管理员被人机验证挡住时用 `pandora admin disable-captcha`（只清服务商，密钥保留，写审计）。注册第 1 步先做 IP 限额再调第三方（少打一次出站请求；代价是共用出口 IP 时不过人机验证的脚本也能耗光这个 IP 的注册额度，影响只限这个 IP）；找回与邮件链接第 1 步先过人机验证，再按邮箱限频（按邮箱的额度不能让没过人机验证的请求占用，否则换 IP 就能锁住别人的找回）。只看设置的拒绝排在这些之前：注册关闭、要验证邮箱而邮件暂停（注册第 1 步），没配 SMTP、邮件暂停（找回第 1 步）都在 IP 限额与人机验证之前直接回，不占额度、不打第三方（site-config 本就公开这些状态）。secret 只经 Sealer 封存，后台只回 `has_captcha_secret`。门户与后台入口页 CSP 的放行来源在 `panel/internal/app/portal_csp.go`。
- 邮箱规则在 `signup_policy.go`：后缀白名单开时域名必须在名单里；Gmail 别名限制只管 gmail.com / googlemail.com 的 `.` 与 `+`。注册第 1 步按 IP 限额（缺省开、10 次 / 1 分钟、可关），路由上的 `reg_start` 只留全局维度。
- 注册试用在 `CompleteRegistration` 的同一事务里调 `TrialGranter`，每人终身一次（`subscription_trials` 主键）；套餐不可用时 subscription 记日志跳过，不挡注册。
- `signup.invite_never_expire` 关时个人邀请码用一次就失效（`ConsumeInvite(id, singleUse)`）；后台发的码不受影响。

## 邀请（2026-10-14）
- 一人可同时持有多个 active 个人码，上限 `signup.invite_max_codes`（缺省 5）；`MyInvite` 懒生成第一个码前先锁用户行，`CreateInviteCode` 在锁内数 active 再插。
- 邀请访问量 `RecordInviteVisit`：同一 IP 对同一码 24 小时只计一次，Redis 键是 IP 与码的 HMAC，不存 IP 原文；任何失败都静默返回（访问量只是参考），路由限流不加 StrictMode。
- referrals 只追加：后台改邀请人写 `referral_changes`（只追加），「当前邀请人」一律读视图 `effective_referrals`（`Referrer`、`ReferralCount`、`Invitees` 都已改读它）。改邀请人先锁全局邀请图（`LockReferralGraph`），沿视图往上查 100 层防环，不能设成自己或自己的下线；只影响以后订单的计佣。

## 后台改用户与注销（2026-10-14）
- 后台写操作的原因 2026-11-10 起一律选填（用户定「到处填原因是功能缺陷」，后台重做第三批）：`SetStatus`、`AdminSetEmail`、`AdminSetReferrer`、`DeleteUser`、`PurgeUser`、`BulkBan`、`DisableIPClusterAccounts`、批量生成的 `reason` 都经 `util.go` 的 `optionalReason`（去首尾空白，只拦 >500 字与 NUL，422 `fields.reason`「原因最多 500 个字」）；没填就不写进审计 `data.reason`，审计动作照写。迁移 00123 把 `referral_changes` / `user_generation_jobs` / `purged_identities` 的 reason CHECK 从 5–500 放宽到 ≤500（Down 以 NOT VALID 加回）。`PurgeUser` 同时去掉 `confirm_email`。
- 改邮箱（原因选填、撞号 409、改后未验证；同一事务里作废发往旧邮箱的找回码、吊销全部会话并推进纪元，邮件登录链接随之失效；找回第 2 步另核码对应的邮箱仍是用户现在的邮箱）、改显示名与备注（备注只在后台详情出现，审计只记字段与长度）、改邀请人、注销都在 `admin_edit.go` / `referrer.go`，各写一条审计。审计不记明文邮箱：改邮箱只记打码值（`MaskEmail`）与 `auditEmailHMAC`（`InfoHMACIdentity`，前缀 `audit-email:`）。
- 占位邮箱的域名 `deleted.invalid`（任何大小写）在注册、命令行建号、批量生成、后台改邮箱一律拒（`reservedEmail`），否则有人抢注 `DeletedEmail(某人)` 会让那个人注销时撞唯一约束。
- 注销 `DeleteUser` 不可撤销：同一事务里锁用户 → `CommissionVoider.LockForDeletion`（拿 commission 的用户咨询锁）→ `OrderCanceller` 取消全部待付订单（order 释放资源、作废在途支付意图，原因 `account_deleted`；之后到的付款回调走迟到付款挂账，不开订阅、不计佣金）→ `AccountCloser` 停订阅 → `CommissionVoider.VoidForDeletedUser` 作废名下未打款的佣金（用户 10-14 定：冻结中、待复核的条目逐条作废；有已批准待打款的提现就拒绝注销（409），申请中的驳回；驳回后剩下的可提现佣金作废；原因都是 `account_deleted`；已打款、已转余额的不动，口径与锁序见 module-order）→ 解绑 Telegram → 吊销会话 → 作废找回码 → 匿名化（占位邮箱 `DeletedEmail`、清显示名与备注、`status='deleted'`、`deleted_at`）→ 删口令 → 停用他的邀请码 → 插件事件 `user.deleted`（只带 `user_id` 与 `deleted_at`）；审计 `user.deleted` 另记作废条目数 `voided_commission_entries`、条目金额 `voided_commission_pending`、作废的可提现 `forfeited_commission`、驳回提现数 `rejected_withdrawals` 与金额 `rejected_withdrawal_amount`（金额都是 "0.00" 形式的字符串）；订单、账本、佣金与提现记录、审计、邀请关系保留（作废只追加冲回分录、改状态）。不能注销自己与管理员。锁序与别处一致：先用户行（FOR NO KEY UPDATE），再佣金咨询锁（取消待付单会锁他的余额科目，转余额是拿着这把锁再锁余额，所以要先拿），再订单行（与付款结算「先订单、后订阅」同序），再按 id 升序锁订阅行；作废佣金要锁平台收入，放在停完订阅之后（结算先锁库存、券、订阅再锁平台收入）、改占位邮箱之前（那时用户行只是 NO KEY UPDATE，与计提插条目时外键的 KEY SHARE 相容）；改占位邮箱（唯一列）的 UPDATE 放在订阅都停完之后，此时锁才升到 FOR UPDATE，用户自己操作订阅（先锁订阅、再插 actor 指向他的事件行）不会与之互等。界面显示「已注销 #<id 前 8 位>」（`DeletedShortID`，与前端 `shortId` 同口径）。
- 已注销账号：`SetStatus`、`AdminResetPassword`、`AssignGroup`、改邮箱、改备注、改邀请人一律 409「账号已注销」；别的模块对用户的写入口（order 下单与后台开单、ledger 后台加钱、giftcard 兑换、subscription 后台改订阅）在各自 service 里经 `IsDeleted` 判断、同码同文案 409；ledger 后台扣减不拒（注销账号只能扣减，用于线下退款后冲账）。`IsDeleted` 读时给用户行加共享锁（FOR SHARE）并持有到调用方提交，与注销互斥；调用方必须在事务里第一个调（先于锁自己的行），锁序才与注销一致。commission 对已注销账号：门户转余额、提现申请，自动转余额，后台批准提现、标记已打款、通过待复核条目一律 409「账号已注销」（无锁的 `AccountDeleted`，各自先锁住会与注销作废冲突的行再读）；后台驳回提现、作废条目照常。计提时已注销的邀请人等同比例 0（跳过、仍占那一级），读的是无锁的 `AccountDeleted`：结算事务那时已持有库存、券等行锁，不能再等用户行锁（理由见 module-order）；批量筛选不带状态时排除已注销，IP 聚类停用跳过已注销。
- 彻底删除 `PurgeUser`（2026-11-08，`service/purge.go`、`repo/purge.go`、`handler/purge.go`，迁移 00118）：只对已注销账号（没注销的先走 `DeleteUser` 再清）、管理员与自己不可；路由 `GET /users/:id/purge-preview`（条数与拦截原因）、`POST /users/:id/purge`（body `{reason}`，原因选填；11-10 起不再要 `confirm_email`）。真正的删除在一个 `SECURITY DEFINER` 函数 `purge_user_data(uuid)` 里（这是「每张表单一属主」的唯一例外：要同时清十几张别的模块的表，其中有 deny_delete 触发器的追加表，只能在库里关触发器做；app 角色只有 EXECUTE，已登记 `configure-app-role.sql`）：物理删流量、用量、拉取日志、订阅事件、凭据、试用、节点授权、工单与消息、通知、Telegram 绑定、验证码、风控记录；被订单引用的订阅保留并清掉备注名，订单的订阅备注名清空，提现的收款封存字段置空；订单、账本、佣金、提现金额保留；users 行留成「只剩 id 的空壳」。函数在 replica 模式下跑（外键触发器不生效），所以自带残留引用检查，有就整体回滚。同一事务里写 `purged_identities`（邮箱的 HMAC 指纹，标签 `purged-email:`，不可逆）；之后同邮箱再注册（注册、后台建号与导入）经 `markReregistered` 写审计 `user.reregistered`，用户详情的 `purged_before` 给出曾于何时、因何被彻底删除。审计 `user.purged` 记各类条数。守卫 `service/purge_pg_test.go`。
- 批量封禁 `BulkBan` 复用用户列表的筛选（`UserFilter`）：至少一个条件（`userFilterDigest(f)` 非空，只有空白的文字不算）；命中人数必须等于预览时的 `expected_total`；一次最多 `BulkBanMax`（500）人，同步执行；自己、管理员、已封禁、已注销跳过并计数；路由要 reauth 与幂等键 `user_bulk_ban`。

## 迁入账号的旧口令（V-77，2026-11-04，迁移 00093，迁移专用、限期）
- 从 Xboard 迁来的账号口令是 bcrypt，`user_passwords.phc` 仍只收 Argon2id；迁入的 bcrypt 哈希放 `user_legacy_passwords`（只收 `$2a/b/x/y$`）。`Authenticate` 在账号没有 Argon2id 口令、但有旧哈希时走 `authenticateLegacy`（`service/legacy_password.go`）：用 bcrypt 验（口令超过 72 字节照 PHP 截断），验过先判账号状态（停用回 `ErrAccountInactive`、不换哈希），再在同一个并发名额里算 Argon2id、写 `user_passwords`，触发器 `user_passwords_clear_legacy`（INSERT/UPDATE/DELETE 都触发）同时删旧哈希——所以改密、重置、清除口令之后旧口令不再可用。
- 旧哈希保留 `LegacyPasswordRetentionDays`（730，用户 11-04 定两年）天，`retention:identity` 清理；超期没登录的账号走找回密码。写入旧哈希的迁入工具已于 2026-11-13 删除（批 4.9），不再有新的旧哈希写进来；测试里直接写表造数据。迁移结束、旧哈希清空后，这套兼容代码与表整体删除（不留长期双轨）。

## 迁入的邀请码（V-79，2026-11-05）
- 旧站邀请码迁入时原样写进了 `invite_codes`（所有者、访问量、来源渠道 `xboard`；不限次数、不过期；写入方法 `ImportInvites` 随迁入工具在 2026-11-13 删除），老链接 `/?invite=旧码` 继续能用。旧码是 8 位大小写字母数字，含 0/1/I/L/O，所以 `RecordInviteVisit` 的字符检查放宽到字母数字（新生成的码仍用 31 字符表）。
- 迁入的码是个人码：设置「邀请码永不失效」关闭时，与别的个人码一样用一次即失效。

## 两步验证（TOTP，2026-11-13 批 7，迁移 00146，用户定「2FA 和正常登录都支持」）
- 账号自选开关，用户端与后台都能开；没开的照常一步登录。开了的账号，口令登录（门户、后台）与邮件链接登录第一步通过后**不建会话**，只回 `{two_factor_required: true, challenge, expires_in}`（不种 cookie）；再 `POST /v1/auth/login/second-factor` `{challenge, code}` 交动态码或恢复码才建会话、发令牌（`auth/service/two_factor.go` 的 `CompleteSecondFactor`）。快捷登录链接由已过两步的会话签发，不再要第二步（工程取舍）。用户 11-13 定：邮件链接登录也要动态码。
- 待验证凭证：Redis 只存哈希，5 分钟（`secondFactorTTL`），每张最多试 5 次（`secondFactorAttempts`），绑定域（门户的凭证拿到后台交回 401），记第一步之前读到的凭据纪元（两步之间改了密、被停用就不建会话）。过期、作废、试满一律 401「验证已超时，请重新登录」；码错 422 `fields.code`「动态码不正确或已用过」。
- 失败计数：第二步的错码计进同一个账号登录失败计数（`lf:`），第一步口令对时只退回名额、不清零，所以口令与动态码合起来 15 分钟最多错 10 次，重新输口令换不来新额度（守卫 `TestSecondFactorSharesFailureCounter`）。会话 `amr` 记 `[第一步, otp|recovery_code]`。
- 表（属主 identity）：`user_totp`（每账号至多一行；密钥只存封存密文，AAD `identity.user_totp:<用户 id>`；`enabled_at` 为空是扫了码还没输对的待开启态，重新生成覆盖；`last_step` 是最近用过的时间片，同一时间片的码不能用第二次）、`user_totp_recovery`（10 个一次性恢复码只存 HMAC `InfoHMACIdentity` + `totp-recovery:<用户 id>:<码>`，用过记 `used_at`）。算法用 `github.com/pquerna/otp`（SHA1、30 秒、6 位、前后各容一个时间片），不自己写。恢复码明文格式 `xxxxx-xxxxx`（字母表去掉 0 1 i l o），校验时大小写、空格、短横线不论。
- 「我的」四个接口（门户、后台同一组，`handler/two_factor.go`，登录即可、没挂幂等）：`GET /v1/me/two-factor`（`{enabled, enabled_at, recovery_codes}` 剩余数）、`POST …/setup`（`{secret, otpauth_url, qr}`，qr 是 PNG data URL；已开启 409「两步验证已经开启」）、`POST …/enable` `{code}`（没生成过 409「请先生成二维码并用验证器扫码」，码错 422；成功回 10 个恢复码明文，只给这一次）、`POST …/disable` `{password, code}`（口令错 **422 `fields.password`「当前密码不正确」，不是 401**，前端不用 `passwordCheck`；没开 409「这个账号没有开启两步验证」）。
- 后台替用户关闭：`POST /v1/users/:id/two-factor/reset` `{reason?}`（原因选填 ≤500 字；没开 409）；用户详情多 `two_factor` 布尔。管理员自己的验证器和恢复码都丢了，只走本机命令 `pandora admin reset-2fa --email`（见 panel-app.md），不做成 HTTP 接口。注销（`DeleteUser`）在同一事务里删掉整组；彻底删除经 `DeleteUser`，用户行保留为空壳，外键不受影响。
- 审计动作 `user.two_factor_enabled` / `_disabled` / `_reset` / `_recovery_used`（前端 `ACTION_NAMES` 已登记）。守卫：`two_factor_pg_test.go`（开启、重放、恢复码只用一次、关闭与后台关闭）、`auth/service/two_factor_test.go`（跨域凭证、共用失败计数）、`auth/handler/two_factor_test.go`（两个入口的响应形状、不种 cookie）。
