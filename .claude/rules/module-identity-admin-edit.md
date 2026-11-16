---
paths:
  - "panel/internal/module/identity/service/admin_edit*"
  - "panel/internal/module/identity/service/account*"
  - "panel/internal/module/identity/service/purge*"
  - "panel/internal/module/identity/service/groups*"
  - "panel/internal/module/identity/service/ops_ban*"
  - "panel/internal/module/identity/service/ops_bulk*"
  - "panel/internal/module/identity/service/ops_generate*"
  - "panel/internal/module/identity/repo/admin_edit*"
  - "panel/internal/module/identity/repo/purge*"
  - "panel/internal/module/identity/repo/groups*"
  - "panel/internal/module/identity/repo/generation*"
  - "panel/internal/module/identity/handler/admin_edit*"
  - "panel/internal/module/identity/handler/purge*"
  - "panel/internal/module/identity/handler/ops_bulk*"
---

# 身份（identity）：后台改用户、注销、用户组、批量

- 删用户组先锁组、数组内用户（有就 409），再按引用统计拦权限组名单、套餐可见名单、优惠券（409，`ensureGroupUnused`），再删（`DeleteGroup`）。套餐可见名单里引用着这个组的套餐都算（套餐没有归档了，2026-11-05），要先在套餐里解除。组内人数（删组判断与后台列表的 `users`）不算已注销账号：它们改不了组（`AssignGroup` 409），删组时在同一事务里经 `DetachDeletedFromGroup` 把它们的 `user_group_id` 清空（外键是 RESTRICT，不清删不掉；11-02 修，之前组里只要有过一个注销账号就永远删不掉，守卫 `TestPGDeleteGroupWithDeletedMember`）。用户组专属价已删（10-16，00056 删 `prices.user_group_id`），组的引用统计只剩套餐可见、优惠券、权限组。组的 code 建后不可改。
- 用户组停用（用户 10-14 定 B，`user_groups.status` active / disabled，`SetGroupStatus`，`POST /v1/user-groups/:id/status`，幂等、写审计 `user_group.status_changed`，可再启用）：只挡新成员——`AssignGroup` 对不在该组的用户回 409（本来就在组里再提交同组不拦），批量生成入队回 422 `fields.group_id`「分组已停用」、执行时复查（`errGenerationGroupDisabled`，任务失败）；读组状态用 `repo.GroupStatus`（FOR SHARE，与停用、删组互斥）。已有成员完全不受影响：门户、订阅拉取、节点名单、订阅域名都不看 status。后台各处的分配下拉隐藏停用组（前端，见 screens-admin-users）。
- 批量生成账号是 asynq 任务 `identity:generate_users`：请求只登记任务、写审计、提交后入队；任务 ID 带认领代数 `attempts`，`reconcile:user_generation` 每分钟补排卡住的任务并清过期结果。结果含明文初始口令，只存密文（`generationResultAAD`），只有提交人能下载、要近期重认证、每次下载记审计，24 小时后清密文。
- 用户导出、按条件预览、群发收件人、批量封禁与用户列表共用同一套筛选（`UserFilter`，见下面「后台用户列表的筛选」）；导出审计写不进去就整单失败，不交出名单（`ExportUsers`）。CSV 单元格过 `CSVCell`。

## 后台改用户与注销（2026-10-14）
- 后台写操作的原因 2026-11-10 起一律选填（用户定「到处填原因是功能缺陷」，后台重做第三批）：`SetStatus`、`AdminSetEmail`、`AdminSetReferrer`、`DeleteUser`、`PurgeUser`、`BulkBan`、`DisableIPClusterAccounts`、批量生成的 `reason` 都经 `util.go` 的 `optionalReason`（去首尾空白，只拦 >500 字与 NUL，422 `fields.reason`「原因最多 500 个字」）；没填就不写进审计 `data.reason`，审计动作照写。迁移 00123 把 `referral_changes` / `user_generation_jobs` / `purged_identities` 的 reason CHECK 从 5–500 放宽到 ≤500（Down 以 NOT VALID 加回）。`PurgeUser` 同时去掉 `confirm_email`。
- 改邮箱（原因选填、撞号 409、改后未验证；同一事务里作废发往旧邮箱的找回码、吊销全部会话并推进纪元，邮件登录链接随之失效；找回第 2 步另核码对应的邮箱仍是用户现在的邮箱）、改显示名与备注（备注只在后台详情出现，审计只记字段与长度）、改邀请人、注销都在 `admin_edit.go` / `referrer.go`，各写一条审计。审计不记明文邮箱：改邮箱只记打码值（`MaskEmail`）与 `auditEmailHMAC`（`InfoHMACIdentity`，前缀 `audit-email:`）。
- 占位邮箱的域名 `deleted.invalid`（任何大小写）在注册、命令行建号、批量生成、后台改邮箱一律拒（`reservedEmail`），否则有人抢注 `DeletedEmail(某人)` 会让那个人注销时撞唯一约束。
- 注销 `DeleteUser` 不可撤销：同一事务里锁用户 → `CommissionVoider.LockForDeletion`（拿 commission 的用户咨询锁）→ `OrderCanceller` 取消全部待付订单（order 释放资源、作废在途支付意图，原因 `account_deleted`；之后到的付款回调走迟到付款挂账，不开订阅、不计佣金）→ `AccountCloser` 停订阅 → `CommissionVoider.VoidForDeletedUser` 作废名下未打款的佣金（用户 10-14 定：冻结中、待复核的条目逐条作废；有已批准待打款的提现就拒绝注销（409），申请中的驳回；驳回后剩下的可提现佣金作废；原因都是 `account_deleted`；已打款、已转余额的不动，口径与锁序见 module-order）→ 解绑 Telegram → 吊销会话 → 作废找回码 → 匿名化（占位邮箱 `DeletedEmail`、清显示名与备注、`status='deleted'`、`deleted_at`）→ 删口令 → 停用他的邀请码 → 插件事件 `user.deleted`（只带 `user_id` 与 `deleted_at`）；审计 `user.deleted` 另记作废条目数 `voided_commission_entries`、条目金额 `voided_commission_pending`、作废的可提现 `forfeited_commission`、驳回提现数 `rejected_withdrawals` 与金额 `rejected_withdrawal_amount`（金额都是 "0.00" 形式的字符串）；订单、账本、佣金与提现记录、审计、邀请关系保留（作废只追加冲回分录、改状态）。不能注销自己与管理员。锁序与别处一致：先用户行（FOR NO KEY UPDATE），再佣金咨询锁（取消待付单会锁他的余额科目，转余额是拿着这把锁再锁余额，所以要先拿），再订单行（与付款结算「先订单、后订阅」同序），再按 id 升序锁订阅行；作废佣金要锁平台收入，放在停完订阅之后（结算先锁库存、券、订阅再锁平台收入）、改占位邮箱之前（那时用户行只是 NO KEY UPDATE，与计提插条目时外键的 KEY SHARE 相容）；改占位邮箱（唯一列）的 UPDATE 放在订阅都停完之后，此时锁才升到 FOR UPDATE，用户自己操作订阅（先锁订阅、再插 actor 指向他的事件行）不会与之互等。界面显示「已注销 #<id 前 8 位>」（`DeletedShortID`，与前端 `shortId` 同口径）。
- 已注销账号：`SetStatus`、`AdminResetPassword`、`AssignGroup`、改邮箱、改备注、改邀请人一律 409「账号已注销」；别的模块对用户的写入口（order 下单与后台开单、ledger 后台加钱、giftcard 兑换、subscription 后台改订阅）在各自 service 里经 `IsDeleted` 判断、同码同文案 409；ledger 后台扣减不拒（注销账号只能扣减，用于线下退款后冲账）。`IsDeleted` 读时给用户行加共享锁（FOR SHARE）并持有到调用方提交，与注销互斥；调用方必须在事务里第一个调（先于锁自己的行），锁序才与注销一致。commission 对已注销账号：门户转余额、提现申请，自动转余额，后台批准提现、标记已打款、通过待复核条目一律 409「账号已注销」（无锁的 `AccountDeleted`，各自先锁住会与注销作废冲突的行再读）；后台驳回提现、作废条目照常。计提时已注销的邀请人等同比例 0（跳过、仍占那一级），读的是无锁的 `AccountDeleted`：结算事务那时已持有库存、券等行锁，不能再等用户行锁（理由见 module-order）；批量筛选不带状态时排除已注销，IP 聚类停用跳过已注销。
- 彻底删除 `PurgeUser`（2026-11-08，`service/purge.go`、`repo/purge.go`、`handler/purge.go`，迁移 00118）：只对已注销账号（没注销的先走 `DeleteUser` 再清）、管理员与自己不可；路由 `GET /users/:id/purge-preview`（条数与拦截原因）、`POST /users/:id/purge`（body `{reason}`，原因选填；11-10 起不再要 `confirm_email`）。真正的删除在一个 `SECURITY DEFINER` 函数 `purge_user_data(uuid)` 里（这是「每张表单一属主」的唯一例外：要同时清十几张别的模块的表，其中有 deny_delete 触发器的追加表，只能在库里关触发器做；app 角色只有 EXECUTE，已登记 `configure-app-role.sql`）：物理删流量、用量、拉取日志、订阅事件、凭据、试用、节点授权、工单与消息、通知、Telegram 绑定、验证码、风控记录；被订单引用的订阅保留并清掉备注名，订单的订阅备注名清空，提现的收款封存字段置空；订单、账本、佣金、提现金额保留；users 行留成「只剩 id 的空壳」。函数在 replica 模式下跑（外键触发器不生效），所以自带残留引用检查，有就整体回滚。同一事务里写 `purged_identities`（邮箱的 HMAC 指纹，标签 `purged-email:`，不可逆）；之后同邮箱再注册（注册、后台建号与导入）经 `markReregistered` 写审计 `user.reregistered`，用户详情的 `purged_before` 给出曾于何时、因何被彻底删除。审计 `user.purged` 记各类条数。守卫 `service/purge_pg_test.go`。
- 批量封禁 `BulkBan` 复用用户列表的筛选（`UserFilter`）：至少一个条件（`userFilterDigest(f)` 非空，只有空白的文字不算）；命中人数必须等于预览时的 `expected_total`；一次最多 `BulkBanMax`（500）人，同步执行；自己、管理员、已封禁、已注销跳过并计数；路由要 reauth 与幂等键 `user_bulk_ban`。

> 从 `module-identity.md` 拆出，按路径单独加载，文字未改。
