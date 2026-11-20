---
paths:
  - "panel/internal/module/notify/**"
---

# 通知、公告与 Telegram
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - Telegram bot、管理员群组提醒、工单提醒回写 → `module-notify-telegram.md`（`notify/service/telegram*`、`repo/telegram*`、`handler/telegram*`）
> - 后台对用户的操作通知、数据巡检与节点防御告警、告警中心 → `module-notify-alerts.md`（`notify/service/alerts*`、`admin_*`、`notice_admin_ops*`、`registry_admin_ops*`、`repo/alerts*`、`handler/alerts*`）

- 「决定要发」与「实际送出」分两步，中间隔着投递表：业务事务里只写一行 queued 投递（`SendToAddress`、`NotifyUser`），提交后入队 `notify:dispatch`；派发失败按退避重试（1、2、4…分钟，封顶 32 分钟）。业务路径不要直接调 SMTP 或 Telegram，发信故障不能让业务回滚。
- 补派（`kick`）用 `asynq.Unique(DispatchTimeout)` 去重，载荷固定（`kickPayload`，不带 req_id）：已有排队或在跑的补派就不再入队，另有每 30 秒的周期派发兜底；入队失败只记日志。**不要给补派用固定 TaskID**：任务超时失败进 asynq 归档后会永久占着这个 TaskID，之后每次 kick 都撞 `ErrTaskIDConflict` 被悄悄丢掉（线上 11-04 15:31 起六天没有一次补派生效，验证码也要等周期任务，多等 15 到 60 秒）；去重锁只占 `DispatchTimeout`，到期自动放开。守卫 `kick_redis_test.go`（用 miniredis 复现「归档过旧补派任务」的状态）。
- 派发认领 `ClaimDeliveries`（`panel/internal/module/notify/repo/deliveries.go`）用 `FOR UPDATE SKIP LOCKED` 把 `next_retry_at` 推到租约之后、`attempts` 加 1：认领即算一次尝试，处理中途崩溃的行也会走到上限，由 `FailExhausted` 收尾。
  - 认领分三档（2026-11-10，线上 11-09 群发 3293 封发了 2.4 小时，同期流量预警最长等 141 分钟）：transactional 模板先、marketing（群发）最后、其余居中，同档按 created_at；档位由 service 的 `claimTiers(渠道)` 按 `templateDefs` 的类别算好传进去，repo 不认模板。新加模板只要类别写对就自动归档。守卫 `dispatch_order_pg_test.go` 的 `TestClaimDeliveriesTiers`、`TestClaimTiersByCategory`。
  - 回写状态（sent / retry / 终态）一律经 `writeBackCtx(ctx)`：不跟随任务取消、期限 `dispatchWriteTimeout`（5 秒）**从回写那一刻起算**，必须在发送之后再取。11-10 前在发送前就起算，SMTP 一慢 `MarkSent` 必超时，行留在租约里到期重发（线上 4.5 小时 63 次「标记已发送失败」，7 天里群发 527 封、召回 99 封是第 2 次尝试才记上）。守卫 `TestDispatchWriteBackDeadlineStartsAfterSend`。
  - 离任务期限不足 `dispatchSendReserve`（30 秒，单条最长约 20 秒）就不再开始发下一条（`hasSendBudget`）：发到一半被掐断的那条对方可能已收下、状态却记不上。已认领没发的行留在租约里，最多晚 10 分钟，不会重发。守卫 `TestDispatchStopsNearDeadline`、`TestHasSendBudget`。
- `notify.email` 降级开关关闭时派发不认领邮件，记录留在队列里，恢复后按原顺序发。
  - 发信入口也看这个开关（报告 2.1-8，各模块经 `settings.SwitchEnabled(SwitchNotifyEmail)` 读，3 秒缓存）：关闭时要验证邮箱的注册第 1 步、找回密码第 1 步、邮件链接登录第 1 步直接回 503（「邮件发送暂停，暂时无法注册 / 找回密码 / 用邮件登录，请稍后再试」，只看设置、不看邮箱存不存在，不写码不发信）；site-config 的 `password_reset`、signup-config 的 `mail_link_login` 为 false，门户不给这两个入口。找回密码第 2 步不看开关，暂停前发出的验证码照常可用。
- 投递表只存收件地址的 HMAC（`recipientHash`）；地址与变量封存在 `payload_enc`，AAD 绑定投递 id（`deliveryAAD`），防止密文被挪到别的行。日志不带收件地址。
- 每件事的通知都要带去重键（`NotifyUser` 的 `dedupeKey` 必填、不超过 200 字）：先插去重键，撞了就什么都不写。定时扫描每轮都会扫到同一批订阅，靠它保证只通知一次。
  - 到期类的键带周期末 Unix 秒（`expiring:`、`expired:`、`recall:`），流量预警带档位与配额当期起点（`quota:<订阅>:<档>:<起点>`）；不带周期的话续费后的下一期再也发不出。
- 内置模板登记在 `registry.go`，后台只能改内容不能新建；默认内容与迁移 `00007_notify.sql`、`00026_notify_inbox.sql` 的种子逐字一致，「恢复默认」回到代码里的值，改一处必须同改另一处（PG 测试对照）。模板变量走白名单，主题去换行防邮件头注入（`headerSafe`）。后台保存、恢复默认、测试发送模板都挂 `RecentReauth`（模板就是找回密码、验证码邮件的正文，用户 10-21 定），预览不挂；`TestAdminRoutesRequireAuth` 的 reauth 一列逐条钉住。
- 模板类别：transactional 不可退订；service 用户可按渠道关；marketing 是营销与群发，只有 `admin.broadcast` 邮件一个模板。
  - 偏好目录固定 5 项（`inbox.go` 的 `preferenceCatalog`）：marketing 没有 Telegram 一格（10-21 删，没有消费方），读不到、写回 422；库里 CHECK `notification_preferences_marketing_email_only`（迁移 00065）兜底。以后真给营销类加 Telegram 模板，同一提交里放开目录、迁移改 CHECK、门户 `PREF_ROWS` 加回渠道。
- 迟到付款转入余额通知（用户 2026-11-10 定，`registry_late.go`、`scan_late.go`，种子迁移 00129）：`order.late_applied`（站内信 / 邮件 / Telegram，transactional）给用户，`admin.late_applied`（Telegram）给管理员群组，管理员那条没有后台开关、配了管理员群组就发。不是结算事务里的钩子，而是 `Scan` 里 `scanLate` 按游标 `late_applied`（`notify_scan_cursors`，迁移放开 CHECK）经 `Payments` 端口 `LateAppliedForNotify` 读 `late_payment_cases` 里已转入余额的 `released_order` 案，去重键 `late-applied:<案 id>` / `admin-late-applied:<案 id>`；后台人工把挂账的 `released_order` 案转入余额也会触发同样的通知。
  - 自动重买成功的案（`repurchase_order_id` 非空，见 module-payment.md）不进 `LateAppliedForNotify`，不发「已转入余额」；新单照常经 `PaidForNotify` 发开通通知。

- 扫描 `notify:scan` 约每 5 分钟：先按游标写支付成功通知（`scan_paid.go`，停机多久都不漏，第一次只回看 `paidLookback`），再扫到期提醒、过期召回与流量预警。每轮最多写 `scanBatch` 件，余下的下一轮接着写（一轮写完会超任务时限）。时刻按站点时区显示到分钟；永久的一次性套餐（`subsvc.IsPermanent`）的到期写「永久」（`paidExpiry`）。
  支付成功只有 `order.paid` 一套模板（新购、续费、叠加、换套餐共用）；剩余流量取配额行的 `Remaining`，已含本期赠送（`bonus_value`），TG `/traffic` 的「共」按已用 + 剩余算。
- 单独给一个用户发邮件（2026-11-20，`service/user_mail.go`、`handler/user_mail.go`，`POST /v1/users/:id/mail`，幂等 scope `user_mail`）：借 `admin.broadcast` 的外壳模板（主题、正文由管理员填、不做变量替换），写一行 queued 投递并提交后 kick；**不看营销邮件偏好**（这是对这个人说的一件具体的事，如「分销申请已通过」），审计 `user.mail_sent` 只记投递 id 与主题长度，不记正文与邮箱；用户没有邮箱回 404。后台入口是用户行菜单与详情「更多操作」的「发邮件」（`rowActions.ts` 的 `mail`）。守卫 `TestSendUserMailPG`、`TestSendUserMail`。
- `SaveMailSettings` 在一个事务里先写 SMTP 设置再写注册设置：开启邮箱验证的校验要读到新的 SMTP 值。
- 公告：已撤回不可再编辑，已发布只能保持发布（`canSaveAs`）；定时公告由 `PublishDueAnnouncements` 每分钟转为已发布。
