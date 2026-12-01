---
paths:
  - "panel/internal/module/notify/service/telegram*"
  - "panel/internal/module/notify/repo/telegram*"
  - "panel/internal/module/notify/handler/telegram*"
---

# 通知：Telegram bot 与管理员群组提醒

- Telegram bot（`telegram.go`、`telegram_bot.go`）只认私聊、管理员群组里的回复、用户群的入群申请三种更新，其余一律忽略、不回话：
  - 私聊命令：`/start`（不带参数回后台欢迎文案，空则内置 `tgDefaultStart`；带参数走绑定）、`/traffic`、`/sub`（开关 `telegram.sub_command_enabled`，缺省关：订阅链接等同账号凭据）、`/unbind`（与门户解绑同一个 `unbindTelegram`，审计记本人、via=telegram；本人此刻是管理员时 audience 记 admin）。`/traffic`、`/sub` 要求账号 active（`Directory.ActiveUserGroups`），停用的回「账号已停用」。命令菜单（setMyCommands）在保存 Telegram 设置或扩展设置、webhook 已注册时同步。 webhook 地址 = settings 的 `SiteURL`（主域名）+ `/v1/webhooks/telegram`，不是 https 不注册；后台改了主域名，notify 作为 settings 的 `SiteURLChangeListener` 在提交后用现有 secret 重新 setWebhook（`drop_pending_updates=false`）并同步命令菜单，失败只记日志、不回滚设置（`telegram_settings.go` 的 `SiteURLChanged`）。
  - 入群审核（`telegram.join_review_enabled`，缺省关）：只处理 `telegram.user_group_chat_id` 那个群；已绑定、账号 active 且有生效订阅（`LivePlanIDs`）批准，否则拒绝；读库出错不批也不拒。开关一变就用现有 secret 重设 webhook 的 `allowed_updates`（加或去 `chat_join_request`），这时 `drop_pending_updates=false`，不丢 Telegram 那边排队的更新；只有换 token、换 secret 时才丢。
  - 管理员群组里回复工单提醒：chat.id 必须是管理员群组、发消息的人经 `telegram_bindings.chat_id`（私聊 chat id 就是 TG 用户 id）对到用户、`Admins.IsActiveAdmin` 为真、被回复的消息在 `telegram_ticket_messages` 里找得到工单，任何一步不过都静默忽略；然后经 `TicketReplier`（app 适配器，以该管理员的后台主体调 `support.AgentReply`，后台只读时拒绝）回复。回复与去重键 `tg-admin-reply:<chat_id>:<message_id>`（`notification_events`）在同一事务里：Telegram 重推同一条消息时撞键直接成功，回复失败去重键一起回滚。管理员的绑定与门户同表同流程（后台 `/v1/me/telegram`，发码要重认证）。管理员通知也可以配成管理员和机器人的私聊（admin_chat_id 是正数的 TG 用户 id）：私聊里回复工单提醒走同一套核对；对不上工单的回复仍按普通私聊（绑定码/命令）处理；私聊里回复的是工单提醒、但这个 TG 没绑账号或绑的不是在职管理员时，不静默、不回绑定码，直接回 `tgAdminReplyNotBound` / `tgAdminReplyNotAdmin` 说明原因（`rejectAdminReply`，2026-12-01 用户定：TG 绑在测试号上时回工单被提示「请发送绑定码」误导过）；群组里仍静默。
  - 管理员吊销会话、改密码都不影响已绑定的 Telegram：TG 回复只看绑定与 `IsActiveAdmin`（在名单里且账号 active），要让某个 TG 账号失效，得解绑、取消管理员或停用账号。
  - 用户群的 chat id 必须是负数（群组与超级群都是负数），后台与 settings 两层校验。管理员提醒的 `telegram.admin_chat_id`（2026-11-26 用户定，旧 Xboard 就是 bot 直接私聊管理员）可填负数（群组）或正数（管理员与 bot 的私聊），只拒 0；私聊里不是回复工单提醒的文字仍按绑定码处理。
- 管理员群组提醒（模板 `admin.order_paid`、`admin.ticket_opened`、`admin.ticket_replied`，开关 `telegram.admin_paid_notify` / `telegram.admin_ticket_notify`，缺省关）同样走投递表：`writeAdminNotice` 写一行 `user_id` 为空、收件地址为群 chat id 的投递（为空才不会被用户解绑时的 `SuppressQueuedTelegram` 压掉），去重键 `admin-paid:<订单>` / `admin-ticket:<消息>`，`notification_events.user_id` 记事件涉及的用户。
  - 收款提醒随 `scan_paid.go` 的支付成功通知在同一事务里写（游标保证不漏不重）；金额 `paidAmount` 是订单总额两位小数加「 元」（order 的 `PaidNotice.Total`，如 `29.90 元`）。
  - 收款提醒详细版（2026-11-26，迁移 00173，`paid_detail.go`）：一块，含类型·周期、渠道（渠道名 · 方式）与渠道单号、支付时间、金额明细（原价 / 优惠 / 余额抵扣 / 渠道实付，零的项不写）、完整邮箱（管理员群组看全，同工单提醒）、到期、流量、余额、注册时间；订单侧由 `PaidForNotify` 多取这些列（周期取第一个订单行、收款取最近一笔），用户上下文按用户批量读，读失败写「—」不拦提醒。充值单（没有订阅，`PaidForNotify` 用 `kind = topup` 放行、订阅 id 为零值）也发，套餐一栏写「余额充值」，只给管理员、不给用户写通知（`adminOnlyKind`）。
  - 流量重置单（用户 10-14 定）：不给用户写支付成功通知（没有专门模板，门户下单页当场显示结果），收款提醒照发，「套餐」一栏写 `流量重置 · <套餐名>`（只改传进去的 plan 值，模板正文不动）。实现是只写管理员提醒的扫描条目（`scanItem.Code` 为空、`Key` 用 `admin-paid:<订单>`，`writeScanItems` 只调 `writeAdminNotice`）；收款提醒关着时跳过、游标照样推进。
  - 工单提醒由 support 在建单、用户回复的事务里经 `AdminTicketNotifier` → `NotifyAdminsTicket` 写，附提单人的套餐、剩余流量、到期、余额（经 `SubscriptionSummaries`、`Balances` 批量读这一个人），邮箱打码，正文截到 `adminTicketBodyMax`。这些上下文读失败只记 Warn、写「—」，不拖垮建单与回复；只有写去重键与投递失败才随调用方事务回滚。
  - Bot API 回包最多读 64 KiB（`tgResponseMax`：sendMessage 成功时整条消息按 `\uXXXX` 转义回来，4096 字的中文约 24 KB）；2xx 却解析不了或缺 message_id 记永久失败，不重发，免得群里重复。
  - 派发把工单提醒发出去后，按 Telegram 回的 message_id 写 `telegram_ticket_messages`（payload 里的 `ticket_id`）；映射保留 `TicketMessageRetentionDays`，由 `retention:notify` 清理。

> 从 `module-notify.md` 拆出，按路径单独加载，文字未改。

## 话题、日报与会话规范（2026-11-29，迁移 00176）
- 管理员群组话题（用户定四类）：收款（`admin.order_paid`、`admin.late_applied`）、工单（`admin.ticket_*`）、告警（`admin.integrity_alert`、`admin.defense_alert`）、日报（`admin.daily_report`），话题 id 存 `telegram.admin_topic_paid|ticket|alert|daily`（0 = 群主线，上限 2^31-1）。派发经 `dispatch_topics.go` 的 `sendTelegramRouted`：只有 chat id 为负（群组）且模板以 `admin.` 开头才带 `message_thread_id`；Telegram 回「thread not found / topic_deleted / topic closed」时去掉话题重发到群主线并 Warn，读扩展设置失败也发主线。私聊（正数 chat id）不带话题。
- 每日日报（`admin_daily.go`，开关 `telegram.admin_daily_report`，缺省关）：report 的 `report:daily_report`（每小时第 5 分）在站点时间 ≥9 点时算昨日与前日，经 `NotifyAdminsDaily` 写一条无用户的管理员投递，去重键 `daily-report:<昨日>`，同一天只发一次；开关关着或没配管理员 chat 时 report 不算统计。数字：订单收入 = `SalesBreakdown` 各类型之和，充值 = `TopupTotals`，新购 / 续费 = kind new / renewal 的单数，新注册由 `ReportUserCounts` 两次相减，新工单 = `TicketsCreated`；待处理工单与节点在线是发送时快照。金额带「↑/↓ 差额」，总收入另带百分比（前一天为 0 不带）。模板在 `writeAdminNotice` 的无用户白名单里。
- 会话规范（`telegram_bot.go` 常量块注释）：机器人每条回复以一个表意 emoji 开头，一件事一句话；多行按「图标 标签：值」逐行列出，块之间空一行。Telegram 渠道模板标题都带图标（站内信、邮件标题不带）；00176 只改仍是旧默认值的行，后台改过的模板不覆盖。改默认文案必须同改迁移种子（`TestSeedTemplatesMatchRegistry`）。
