---
paths:
  - "panel/internal/module/identity/**"
  - "panel/internal/module/auth/**"
---

# 身份（identity）与登录会话（auth）

## 分工
- identity 管用户、口令、注册、找回密码、改密、邀请码、用户组与后台用户管理；auth 管登录、refresh、登出、重认证、快捷登录、管理员名单。会话状态全在 Redis（`panel/internal/module/auth/service/store.go`），PG 里 auth 只有管理员名单。
- 两边互相要的能力走 `panel/internal/module/identity/service/ports.go` 的接口：`SessionRevoker`、`AdminGuard`、`StaffGuard` 由 auth 实现，`VerificationMailer` 由 notify 实现，启动时 `Use*` 注入。改这些接口要同时改实现方。
- 注册试用、注销与解绑走 `ports_xb.go`：`TrialGranter`、`AccountCloser` 由 subscription 实现，`OrderCanceller` 由 order 实现，`CommissionVoider`（注销时锁佣金、作废未打款的佣金与申请中的提现，有已批准未打款的提现时拒绝）由 commission 实现，`TelegramUnbinder` 由 notify 实现；没注入时调用处回 Internal，`MissingPorts` 会列出来（wire.go 启动时检查）。
- 后台权限只分有和没有：在管理员名单里且账号 active 就能做全部后台操作，没有角色和权限码（用户 2026-10-12 定）。

## 账号枚举防护（IAM-006）
- 注册、登录、找回密码三个入口，账号存不存在对外的状态码、正文和耗时都一样：邮箱不存在时 `dummyVerify` 付一次真实校验的代价；找回密码第 1 步对不存在、非 active、管理员的邮箱回同样的响应，但不写码不发信。
- 口令错、用户不存在、登后台的不是管理员，auth 一律回同一个 `errInvalidCredentials`。管理员登门户也回同一个 `errInvalidCredentials`（用户 11-05 定：不暴露账号身份），审计里记 staff_portal_blocked。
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
- 邮件链接免密登录（`panel/internal/module/auth/service/mail_link.go`，`signup.mail_link_login` 开且配好发信才可用，否则 403；降级开关 `notify.email`（暂停邮件投递）开着时第 1 步回 503，只看设置）：第 1 步读开关用 `SignupWithoutSecret`（不解封 secret）；链接拼在 settings 的 `SiteURL` 上（主域名），令牌不绑域名（旧域名上的 hash 路由照常能用）；令牌一次性、15 分钟、Redis 只存哈希、同一用户只留最新一条、签发时记凭据纪元（之后改密、停用、后台改邮箱、注销即失效）；第 1 步开了人机验证时先过人机验证（auth 经 `MailLinkCaptcha` 端口调 identity 的 `VerifyCaptcha`，action `mail_login`，放在限频之前），再按邮箱 15 分钟 3 次限频，邮箱存不存在回同样的响应；第 2 步与快捷登录一样建门户会话（`amr` 记 `mail_link`），管理员不能用。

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
- 改邮箱（要原因、撞号 409、改后未验证；同一事务里作废发往旧邮箱的找回码、吊销全部会话并推进纪元，邮件登录链接随之失效；找回第 2 步另核码对应的邮箱仍是用户现在的邮箱）、改显示名与备注（备注只在后台详情出现，审计只记字段与长度）、改邀请人、注销都在 `admin_edit.go` / `referrer.go`，各写一条审计。审计不记明文邮箱：改邮箱只记打码值（`MaskEmail`）与 `auditEmailHMAC`（`InfoHMACIdentity`，前缀 `audit-email:`）。
- 占位邮箱的域名 `deleted.invalid`（任何大小写）在注册、命令行建号、批量生成、后台改邮箱一律拒（`reservedEmail`），否则有人抢注 `DeletedEmail(某人)` 会让那个人注销时撞唯一约束。
- 注销 `DeleteUser` 不可撤销：同一事务里锁用户 → `CommissionVoider.LockForDeletion`（拿 commission 的用户咨询锁）→ `OrderCanceller` 取消全部待付订单（order 释放资源、作废在途支付意图，原因 `account_deleted`；之后到的付款回调走迟到付款挂账，不开订阅、不计佣金）→ `AccountCloser` 停订阅 → `CommissionVoider.VoidForDeletedUser` 作废名下未打款的佣金（用户 10-14 定：冻结中、待复核的条目逐条作废；有已批准待打款的提现就拒绝注销（409），申请中的驳回；驳回后剩下的可提现佣金作废；原因都是 `account_deleted`；已打款、已转余额的不动，口径与锁序见 module-order）→ 解绑 Telegram → 吊销会话 → 作废找回码 → 匿名化（占位邮箱 `DeletedEmail`、清显示名与备注、`status='deleted'`、`deleted_at`）→ 删口令 → 停用他的邀请码 → 插件事件 `user.deleted`（只带 `user_id` 与 `deleted_at`）；审计 `user.deleted` 另记作废条目数 `voided_commission_entries`、条目金额 `voided_commission_pending`、作废的可提现 `forfeited_commission`、驳回提现数 `rejected_withdrawals` 与金额 `rejected_withdrawal_amount`（金额都是 "0.00" 形式的字符串）；订单、账本、佣金与提现记录、审计、邀请关系保留（作废只追加冲回分录、改状态）。不能注销自己与管理员。锁序与别处一致：先用户行（FOR NO KEY UPDATE），再佣金咨询锁（取消待付单会锁他的余额科目，转余额是拿着这把锁再锁余额，所以要先拿），再订单行（与付款结算「先订单、后订阅」同序），再按 id 升序锁订阅行；作废佣金要锁平台收入，放在停完订阅之后（结算先锁库存、券、订阅再锁平台收入）、改占位邮箱之前（那时用户行只是 NO KEY UPDATE，与计提插条目时外键的 KEY SHARE 相容）；改占位邮箱（唯一列）的 UPDATE 放在订阅都停完之后，此时锁才升到 FOR UPDATE，用户自己操作订阅（先锁订阅、再插 actor 指向他的事件行）不会与之互等。界面显示「已注销 #<id 前 8 位>」（`DeletedShortID`，与前端 `shortId` 同口径）。
- 已注销账号：`SetStatus`、`AdminResetPassword`、`AssignGroup`、改邮箱、改备注、改邀请人一律 409「账号已注销」；别的模块对用户的写入口（order 下单与后台开单、ledger 后台加钱、giftcard 兑换、subscription 后台改订阅）在各自 service 里经 `IsDeleted` 判断、同码同文案 409；ledger 后台扣减不拒（注销账号只能扣减，用于线下退款后冲账）。`IsDeleted` 读时给用户行加共享锁（FOR SHARE）并持有到调用方提交，与注销互斥；调用方必须在事务里第一个调（先于锁自己的行），锁序才与注销一致。commission 对已注销账号：门户转余额、提现申请，自动转余额，后台批准提现、标记已打款、通过待复核条目一律 409「账号已注销」（无锁的 `AccountDeleted`，各自先锁住会与注销作废冲突的行再读）；后台驳回提现、作废条目照常。计提时已注销的邀请人等同比例 0（跳过、仍占那一级），读的是无锁的 `AccountDeleted`：结算事务那时已持有库存、券等行锁，不能再等用户行锁（理由见 module-order）；批量筛选不带状态时排除已注销，IP 聚类停用跳过已注销。
- 彻底删除 `PurgeUser`（2026-11-08，`service/purge.go`、`repo/purge.go`、`handler/purge.go`，迁移 00118）：只对已注销账号（没注销的先走 `DeleteUser` 再清）、管理员与自己不可；路由 `GET /users/:id/purge-preview`（条数与拦截原因）、`POST /users/:id/purge`（reauth，body `{reason, confirm_email}`，邮箱要与该用户一致）。真正的删除在一个 `SECURITY DEFINER` 函数 `purge_user_data(uuid)` 里（这是「每张表单一属主」的唯一例外：要同时清十几张别的模块的表，其中有 deny_delete 触发器的追加表，只能在库里关触发器做；app 角色只有 EXECUTE，已登记 `configure-app-role.sql`）：物理删流量、用量、拉取日志、订阅事件、凭据、试用、节点授权、工单与消息、通知、Telegram 绑定、验证码、风控记录；被订单引用的订阅保留并清掉备注名，订单的订阅备注名清空，提现的收款封存字段置空；订单、账本、佣金、提现金额保留；users 行留成「只剩 id 的空壳」。函数在 replica 模式下跑（外键触发器不生效），所以自带残留引用检查，有就整体回滚。同一事务里写 `purged_identities`（邮箱的 HMAC 指纹，标签 `purged-email:`，不可逆）；之后同邮箱再注册（注册、后台建号与导入）经 `markReregistered` 写审计 `user.reregistered`，用户详情的 `purged_before` 给出曾于何时、因何被彻底删除。审计 `user.purged` 记各类条数。守卫 `service/purge_pg_test.go`。
- 批量封禁 `BulkBan` 复用用户列表的筛选（`UserFilter`）：至少一个条件（`userFilterDigest(f)` 非空，只有空白的文字不算）；命中人数必须等于预览时的 `expected_total`；一次最多 `BulkBanMax`（500）人，同步执行；自己、管理员、已封禁、已注销跳过并计数；路由要 reauth 与幂等键 `user_bulk_ban`。

## 后台用户列表的筛选（2026-11-07）
- `GET /v1/users` 的筛选只收一个 `filter` 参数（JSON，≤4096 字节，`service/filter_json.go` 的 `ParseUserFilter`，批量运营与群发邮件的 handler 也调它；`DisallowUnknownFields`、只收一个 JSON 值，格式不对 422 `fields.filter`）；分页另走 `limit` / `offset`（`pagination.Parse`）。旧的 `q` / `status` / `group_id` / `sub_state` 散参数已删（不留双轨）。键：`q`（邮箱、显示名片段或用户 id）、`status`（数组）、`group_id`（uuid 或 none）、`sub_state`（经 subscription 端口圈人）、`email_verified`、`email_domain`、`created_from` / `created_to`、`last_login_from` / `last_login_to`（RFC 3339，区间 [from, to)）、`never_logged_in`、`has_referrer`、`referrer`（邀请人邮箱片段或 id）、`invitees_min`、`has_note`、`note`。
- 校验在 `service/admin_filter.go` 的 `userListQuery`：文字 ≤200 字、域名只收小写字母数字点短横线、`invitees_min` 0–1000000、起止要 from < to；互相矛盾的组合（从没登录过 + 登录时间、没有邀请人 + 邀请人内容、没有备注 + 备注内容）422 并标到对应字段。所有 LIKE 经 `db.ContainsPattern` 转义（`%` `_` 当字面量）。
- 身份类条件落在 `repo.IdentityCond`（`repo/users_filter.go`）：邀请关系读生效视图 `effective_referrals`（后台改过邀请人的以最新一条为准）；「有备注」把只有空白的备注算没有；邀请人数用 `GROUP BY referrer_user_id HAVING count(*) >= ?` 的子查询，不逐行数。
- 列表行比通用行多邀请人 `referrer`、邀请人数 `invitee_count`、后台备注 `admin_note`（`service.UserListItem`，`listUserRowResponse`）：整页用 `ReferrersOf` / `InviteeCounts` 两条 `= ANY` 批量查，与行数无关。详情另有同名的 `referrer` / `admin_note`，不在通用行里。
- 订阅与金额类条件（第 3 阶段）：`plan_id`（当前订阅的套餐）、`expire_from` / `expire_to`（当前订阅的期末，[from, to)）、`trial`（领没领过注册试用）、`balance_min` / `balance_max`（**整数分**，闭区间；JSON 里是数字不是字符串）。与 `sub_state` 合成一个 `SubFilter` 交 subscription 端口 `subIDs` 圈人，试用走 `OpsSubscriptions.TrialUserIDs`，余额走 `OpsWallets.UserIDsByBalance`（ledger；没开过户的人余额按 0 算，区间含 0 时它返回「区间外」的集合并让 identity 取反，所以不必列出全部没户的用户）。结果都是 `repo.IDSet{IDs, Exclude}` 放进 `UserListQuery.Sets`，由 `applyUserListWhere` 逐个套 `u.id = ANY(...)` 或 `NOT (...)`；以后别的模块再给用户列表加条件，也走 `Sets`，不在 identity 里读别人的表。矛盾组合 422：到期止 ≤ 起、`sub_state=none` 又带套餐 / 到期、余额为负、余额上限小于下限。
- 流量与累计付款条件（第 6 步，11-07，无迁移）：`traffic_used_min` / `traffic_used_max`（当前订阅**主流量配额行**的已用字节，闭区间，JSON 里是整数字节，上限 2^50）、`traffic_pct_min`（已用占上限的百分比下限，整数 1–1000，已用 ×100 ≥ 上限 × 百分比；**不限量的不满足**，上限 0 算已用满，超额用掉的会超过 100）、`paid_min` / `paid_max`（累计付款，**整数分**，闭区间）。「主流量配额行」= 用户当前订阅（与到期、套餐筛选同一挑法）上 `traffic.bytes` 里 `period_start` 最新、同起点 `period` 升序的第一条，与列表「本期流量」那一格同一行（`subscription/repo/ops_traffic.go`，经 `OpsSubscriptions.UserIDsByTraffic`；没有订阅或没有流量行的人不满足任何流量条件，送的量 bonus 不计入上限）。累计付款 = 已付、已履约订单的 `payable_amount` 之和，不含余额抵扣，与详情「累计实付」、导出的「累计实付」同口径（`order/repo/ops_reads.go` 的 `UserIDsByPaid`，经 `OpsOrders.UserIDsByPaid`；没订单按 0 算，区间含 0 时返回「区间外」名单并让 identity 取反，做法同余额）。校验：负数、超上限、下限大于上限、比例不在 1–1000 都 422 并标到对应字段（`checkTraffic`）。命中名单进 `UserListQuery.Sets`，批量运营四个入口自动认这些条件（审计摘要 `userFilterDigest` 共 27 个键）。守卫：`service/admin_traffic_paid_pg_test.go`（条件、排序、校验，端口用替身）；端口真实现的 SQL 在 `subscription/service/ops_traffic_pg_test.go`、`order/service/ops_paid_pg_test.go`。10 万用户库实测（11-07，WSL 本机 PG 18，7 次取中位）：流量条件 84–169 ms、累计付款 70–159 ms（对照既有 `sub_state=active` 163 ms），五项叠加 340 ms；按流量、付款排序命中全体回 422，命中约 2 万人时 69 / 56 ms。
- 排序（`GET /v1/users` 的 `sort` + `dir`，`service/admin_sort.go`）：键 `created`（缺省）、`last_login`、`expire`、`balance`、`invitees`，`traffic`（当前订阅主流量行的已用量，没有订阅的排最后，经 `OpsSubscriptions.TrafficUsed`）、`paid`（累计付款，没订单按 0、不算「没有值」，经 `OpsOrders.UserOrderStats`）、`dir` 为 `asc` / `desc`（缺省 desc；只给 `dir` 不给 `sort` 按注册时间）。`created`、`last_login` 在 SQL 里排（后者 NULLS LAST，同值按注册时间新的在前、再按 id）。`expire`、`balance`、`invitees` 的值在别的模块：先 `repo.MatchingIDs` 取全部命中的 id（上限 `sortCandidateMax` = 20000，超了 422 `fields.sort`，文案让用户缩小筛选），再用 `UserBalances` / `CurrentSubs` / `InviteeCounts` 批量读值，`sort.SliceStable` 排（同值保持注册时间新的在前），没有值的（没订阅）不论升降排最后，最后按这一页的 id 再 `ListUsers` 取行并还原顺序。这条路径的代价随命中人数线性增长，所以设了上限；真遇到更大的站再改成物化列，不要在上限上硬加。
- 用户详情「邀请与佣金」的下线名单：`GET /v1/users/:id/invitees`（`handler/invitees.go`，登录即可，`pagination.Parse` 缺省 20、上限 100），响应 `{ invitees: [{ id, email, display_name, status, created_at, bound_at }], total }`；读生效视图 `effective_referrals`（后台改过邀请人的以最新一条为准），绑定时间新的在前、同时刻按 id 倒序（`repo.InviteesOf`，总数与一页两条 SQL）。没邀请过或用户不存在都是空页，不 404。佣金部分不在 identity：同页签读 commission 的 `GET /v1/users/:id/commission`（见 module-order「账本与佣金」）。
- 批量运营（预览 / 导出 / 群发 / 批量封禁，2026-11-07 第 5 步）与用户列表是**同一套筛选**：请求里的 `filter` 都经 `ParseUserFilter`（预览 POST `{filter}`、导出 GET `?filter=&limit=`、封禁 POST `{filter, expected_total, reason}`、群发 POST `{filter, subject, body}`；旧的顶层筛选字段与 `BulkFilter`、`CountBulk`、`applyBulkWhere`、`SubFilter` 的 `HasLive` / `ExpiresWithinDays` 都已删），校验走 `userListQuery`，取人走 `applyUserListWhere`（`repo.BulkUsers` / `ExportBulk` 收 `UserListQuery`），所以每个新增条件自动四个入口都认。批量独有的规则只有 `bulkQuery`（`service/ops_filter.go`）：状态只能是 active / suspended / banned（给 deleted 回 422 `fields.status`），不给状态等于这三态，所以**永远圈不到已注销**；封禁另要至少一个条件、`expected_total` 对得上、≤500 人。审计摘要 `userFilterDigest`（只列设了的条件，22 个键，文字去空白、时间 UTC、余额两位小数）。守卫：`service/ops_bulk_parity_pg_test.go`（真库：列表总数 = 预览 = 导出行数 = 群发收件人，再封禁命中同一批人；14 种条件）、`ops_bulk_pg_test.go`、`filter_json_test.go`、`service/admin_filter_pg_test.go`、`handler/ops_test.go`、`handler/users_filter_test.go`。

## 溯源总览（2026-10-20）
- 读服务在 `service/trace.go`（编排）与 `trace_merge.go`（纯函数），类型在 `trace_types.go`；两路数据：审计经 `auditOps.TraceIPs` / `TraceUsers`，拉取日志经端口 `TraceFetches`（subscription 实现，`UseTraceFetches` 注入，`MissingPorts` 会列）。两路 HMAC 盐不同，按解封后的明文（`normTraceIP`）合并，不比哈希。
- IP 排行：两路各取头部 `TraceScanIPs`（5000），拉取一路额外带回审计头部 200 个 IP，审计一路再补拉取头部 200 个里缺的（`Limit 0` + `ExtraIPs`）；任一路独立 IP 数超过 5000 时概览的独立 IP 数是估算（`DistinctIPsApprox`）。UA 种类两路相加不去重；关联账号每路明细最多 20 个，超了 `AccountsCapped`。
- 账号排行：缺省按关联 IP（两路 IP 合并去重）；共用 IP 只在各自一路内判断再按明文去重；按「机房命中」排时只在关联 IP 选出的候选里重排。
- IP 只给打码串（`maskIP`：IPv4 `a.b.*.*`，IPv6 前两段加 `:*`，前端 `users/RiskTab.tsx` 的 `maskIp` 同口径）与「显示」令牌：`base64url(Seal("unix|ip", AAD "identity.trace_reveal:"+管理员 id))`，2 小时有效，换管理员解不开。`TraceReveal` 先写 `security.source_ip_viewed`（`data.view = trace`，`data.filter` 里是 `masked` 与 `ip_hash`：`traceAuditIPHash`，与审计 ip_hash 同口径）再返回明文，审计写不进去就不给明文；令牌失效（篡改、过期、别的管理员签发）回 422 `fields.token`、不写审计。用例在 `trace_reveal_test.go`（假 auditOps）与 `trace_reveal_pg_test.go`。
- 路由 `GET /v1/trace/{ips,subscribers,accounts,reveal}` 挂在后台安全页同组，只要 `RequireAuth`；window / sort 的取值在 service 校验（422 `fields.window` / `fields.sort`）。

## 后台安全读路径（`service/ops_*.go`）

- 访问明细 `AccessLog`：按账号筛选时给 audit 传 `TargetActions: [auditsvc.ActionLoginFailed]`，冲着这个账号的匿名登录失败也列出；匿名登录失败的被试账号由 `accessTarget` 取（操作者为空、动作 `user.login_failed`、对象 user），放进 `TargetUserID` / `TargetUserEmail`，与操作人邮箱同一次 `Emails` 查完；别的匿名事件（如 `session.refresh_reuse`）不挂到人身上。登录失败的动作代号只有 audit service 的 `ActionLoginFailed` 一份（auth 写、identity 读都用它）。访问分类 login 含 `user.login`（及 `user.login_failed`）、`auth.quick_login`、`auth.mail_link_login`（`accessCategoryRules`，假后端 `CATEGORY_RULES` 同步），「看登录记录」才不漏快捷登录与邮件链接登录。守卫 `ops_access_test.go` 的 `TestAccessTarget`、`ops_risk_pg_test.go` 的 `TestPGAccessLog`。
- 用户画像 `UserProfile`：每个 IP 读时 `locate` 出归属地与网络类型；近 90 天与别的账号共用（`Accounts > 1`）时按 `clusterRisk` 给 `Risk`（与风控聚类同一条规则），顶层 `Risk` 取最高一档（`higherRisk`）。`users.risk_level` 列从没有代码写，10-21 迁移 00067 删列。
- 读访问明细、聚类列表、画像**不记** `security.source_ip_viewed`（用户 10-21 定：访问日志 5 秒轮询会把审计刷满；代价是事后查不到谁翻看过用户 IP）。只有溯源总览「显示」明文 IP 记（见上一节 `TraceReveal`）。守卫 `ops_risk_pg_test.go` 断言读画像后计数为 0。
- 给用户端看的邮箱打码只有 `MaskEmail`（`invite.go`）一套：邀请记录与 commission 的佣金来源（`From`）都经它；已注销账号的占位邮箱（`DeletedEmail`，`reservedEmail` 判）写「已注销的账号」（`DeletedAccountLabel`），用户端不露占位邮箱、也不给别人的短 id（后台另写「已注销 #短id」）。notify 的管理员群组提醒与 report 的流量排行各有自己的后台打码，不给用户看。

## 迁入账号的旧口令（V-77，2026-11-04，迁移 00093，迁移专用、限期）
- 从 Xboard 迁来的账号口令是 bcrypt，`user_passwords.phc` 仍只收 Argon2id；迁入的 bcrypt 哈希放 `user_legacy_passwords`（只收 `$2a/b/x/y$`）。`Authenticate` 在账号没有 Argon2id 口令、但有旧哈希时走 `authenticateLegacy`（`service/legacy_password.go`）：用 bcrypt 验（口令超过 72 字节照 PHP 截断），验过先判账号状态（停用回 `ErrAccountInactive`、不换哈希），再在同一个并发名额里算 Argon2id、写 `user_passwords`，触发器 `user_passwords_clear_legacy`（INSERT/UPDATE/DELETE 都触发）同时删旧哈希——所以改密、重置、清除口令之后旧口令不再可用。
- 旧哈希保留 `LegacyPasswordRetentionDays`（730，用户 11-04 定两年）天，`retention:identity` 清理；超期没登录的账号走找回密码。迁入工具经 `ImportLegacyBcrypt` 写入（账号已有 Argon2id 口令时不要写）。迁移结束、旧哈希清空后，这套兼容代码与表整体删除（不留长期双轨）。

## 迁入的邀请码（V-79，2026-11-05）
- `Service.ImportInvites` 把旧站邀请码原样写进 `invite_codes`（所有者、访问量、来源渠道 `xboard`；不限次数、不过期；`ON CONFLICT DO NOTHING`，citext 判重），老链接 `/?invite=旧码` 继续能用。旧码是 8 位大小写字母数字，含 0/1/I/L/O，所以 `RecordInviteVisit` 的字符检查放宽到字母数字（新生成的码仍用 31 字符表）。
- 迁入的码是个人码：设置「邀请码永不失效」关闭时，与别的个人码一样用一次即失效。

## 风控聚类：共用出口排除（V-80，2026-11-05，借鉴订阅网关的查内鬼功能）
- 每个同源 IP 聚类多带 `registered`（在这个来源 IP 上注册 `user.registered` 的账号数，审计保留期内；`audit/repo/ops.go` 的 `Clusters` 在聚合里用相关子查询取，走 `(ip_hash, occurred_at)` 索引）。注册数达到 `auditsvc.SharedEgressRegistrations`（20）的是**共用出口**（CDN、公司、移动网络出口）：`clusterRisk` 一律 low、响应 `shared_egress` 为真、排在列表最后（SQL 的 ORDER BY 第一键），免得它们占满 50 个名额把真正的批量注册（3–19 个）挤出去；前端标「共用出口 · 注册 N 个」，3 个以上标「同 IP 注册 N 个」。
- 风险档新口径：账号数 ≥5 → high；账号数 ≥3 **或机房出口** → mid（以前机房出口直接判 high，机房本身不等于批量注册）；2 个 → low。用户画像里每个 IP 的 Risk 同一口径（`ActivityIP.Registered`）。
- 阈值 20 是订阅网关按它的线上观察定的，上线后用 Pandora 自己的数据再校准（常量，没进设置）。
- 用户画像带注册地（`registered_geo`）与「境外注册」线索（`registered_overseas`：注册 IP 国家不是中国、香港、澳门；查不到归属地不算）。只是观察线索，开 VPN 注册很常见，所以不改风险等级、不自动处置（2026-11-05 定的规则）。
