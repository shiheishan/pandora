---
paths:
  - "panel/internal/module/support/**"
---

# 工单（support）

- 客服消息编辑/撤回（00140）：只允许后台主体改 `author_kind=agent` 的回复，用户消息与系统消息不可改。原消息只追加，当前展示正文、撤回终态、版本单独存 `ticket_message_revisions`；同工单行锁串行化，版本不符回 409，撤回后不可再编辑或恢复。详情一次 LEFT JOIN 读取状态，撤回正文与附件为空，图片下载 SQL 同样拒绝撤回消息；变更推用户详情刷新，不重发新回复通知、不改工单状态/SLA/自动关闭计时。审计只记消息 id、版本与撤回标记，不记正文。

- 内部备注与指派已删（2026-11-20 第 3 步，无迁移）：Go 字段、写入、DTO、路由、审计动作 `ticket.assign` / `ticket.internal_note` 都没了，请求带 `internal_note` 或 `assigned_to` 因 DisallowUnknownFields 回 400，`/assign`、`/assignees` 404（守卫 `TestAssignAndInternalNoteGone`）。库里 `tickets.assigned_to`、`ticket_messages.internal_note` 两列暂留（线上 0 行），等用户确认再 DROP；读路径 SQL 仍带 `internal_note = false` 作防御，新代码不要写这两列。门户里客服的作者名一律为 null，只给用户自己的显示名。
- 状态只有两种（2026-11-20 简化第 2 步，迁移 00162）：`StatusOpen` 未解决、`StatusResolved` 已解决；关闭就是已解决，旧 pending_user / pending_agent / escalated 并入 open，旧 closed 并入 resolved。转换走 `panel/internal/module/support/service/rules.go` 的转换表 `CanTransition`，写库带 `WHERE status = 旧状态`；库里 CHECK 与转换表由 `*StatusCheck*MatchesGo` 守卫钉住。
  - 「待处理」不再是状态，是 `awaiting_agent = 1`（最后一条公开消息是用户的、且未解决）；队列筛选与徽标都按它。守卫 `TestQueueAwaitingAgent`。
  - 客服能直接设的状态见 `agentSettable`（open / resolved / escalated 入口）；升级只写 `escalated_at`，状态仍是 open。
  - 解决原因不是状态，是 `closed_reason`（`ClosedByUser`、`ClosedWithdrawn`、`ClosedByAgent`、`ClosedAuto`），门户展示与解决率统计都靠它；转回 open 时清空。改状态时各列怎么写统一在 `agentStatusCols`，新增改状态的路径照它写，不要各写一份。
  - 已解决后用户再回复 → 重开成 open（`resolved_at` 清空）；对已解决的单撤回或再关回「已解决」错误；「须等客服回复」对已解决的单同样生效。
  - 后台详情带提单 IP `created_ip`（取该工单 `ticket.create` 审计的 `ip_enc`，没有审计就空串，只读不写审计）。守卫 `TestAdminTicketCreatedIP`。
- 分类按用户遇到的问题分五类（用户 2026-11-12 定「五类，必选」，迁移 00145）：`connect` 连不上 / `slow` 速度慢 / `billing` 支付 / `traffic` 流量 / `other` 其他，封闭枚举，库里 CHECK `tickets_category_check` 同一份。门户建单必选：`normalizeCreate` 不补默认，空回 422 `fields.category`「请选择问题类型」，不认识的「无效的分类」。存量映射 technical→connect、billing 不变、其余→other；Down 有损（other 回 general）。
- 优先级由分类推导（`priorityFor`：只有 billing 是 high，其余 normal），用户不能自选；工单上已存的优先级不随分类改动重算。SLA 截止时间建单时按优先级算好（`slaDue`，首次响应时限必须小于解决时限）。
- SLA 升级是 asynq 定时任务 `support:escalate_sla`（每 5 分钟），只做「首次响应已超时且未响应 → escalated」这一件幂等的事，审计记 system；后台手动触发走同一个 `escalateOverdue`。
- 客服公开回复经 `ReplyNotifier`（notify 实现）在同一事务里给提单人排一条通知，去重键 `ticket-replied:<消息 id>`；通知写失败回复一起回滚。
- 写接口的幂等在业务同一事务里完成（service 里的 `completeIdem`，handler 传 `ReplyFunc`）；`Withdraw` 没有幂等。
- 工单正文可能含用户隐私：审计只记 id、状态、计数，不记正文、标题、撤回说明、改状态原因。
- 文本校验统一在 `rules.go`（`normalizeBody` 等）：去空白、按字符数限长、拒 NUL（PG 的 text 不收 NUL，放进库会变 500）。
- 后台队列排序与搜索：缺省升级优先、优先级、建单时间；`sort=recent`（handler 只认空或 `recent`，其余 422 `fields.sort`）按最后一条消息时间倒序（含系统消息，同 `last_reply_at`）。搜索 `q` 匹配工单号、标题、提单人邮箱，以及未撤回消息的正文（取修订表当前正文，`EXISTS` 子查询；量级按线上 ~2000 条消息，工单与消息再涨两个数量级前不加索引）。守卫 `TestQueueRecentAndBodySearch`（做过红绿：关掉 recent 排序后变红；撤回过滤是防御，撤回后修订表正文为空，去掉它用例仍过）。
- 后台队列的在用套餐名经 `PlanNames` 端口从 subscription 取，不直接读订阅表。
- 工单规则在 settings（`SupportRules`，经 `Settings` 端口读，缺省都关）：
  - 须等客服回复（`support.wait_for_reply`，Xboard 的 ticket_must_wait_reply）：最后一条公开消息（不算系统消息，`LastPublicAuthorKind`）是用户自己的时，`UserReply` 回 `ErrWaitForAgent`（409），门户详情 `reply_blocked` 为真。
  - 每人同时打开的工单上限（`support.max_open_tickets`，缺省 `DefaultSupportMaxOpenTickets` = 5、1–50；替换了原来的 `MaxOpenTickets` 常量）：门户建单在 `LockUserTickets` 之后现读规则再数，到了回 409「您有 N 个进行中的工单…」（`errTooManyOpen` 按实际张数拼文案，不写死 5）；规则读出小于 1 时按缺省。
  - 自动解决（固定 3 天，不进后台设置；旧 `support.auto_close_*` 行留库不读）：asynq 定时任务 `support:auto_close`（每 10 分钟，`2-59/10`）把所有 open 且 `updated_at` 早于 3 天的工单转成 resolved、原因 `auto_closed`，一轮最多 `AutoCloseBatch` 张（`FOR UPDATE SKIP LOCKED`，走 `tickets_auto_close_idx`），每张加一条系统消息、审计 `ticket.auto_closed` 记 system。计时用 `updated_at`，任何更新都会重置。
- 建单与用户回复在同一事务里经 `AdminTicketNotifier`（notify 实现）往管理员 Telegram 群组排提醒，写失败一起回滚；notify 那边没开开关时什么都不写。在 Telegram 里回复的客服回复与后台同走 `AgentReply`，`AgentReplyInput.Source = SourceTelegram`，审计 data 带 `via`。
- 图片附件（2026-11-11，迁移 00136，`service/attachments.go`、`attachments_sweep.go`、`repo/attachments.go`、`internal/pkg/imagesafe`）：
  - 存 PG：元数据 `ticket_attachments`，字节 `ticket_attachment_blobs`（bytea，STORAGE EXTERNAL，外键级联删）；单张重新编码后 ≤3 MB、缩略图 ≤512 KB 写在 CHECK 里。除了下载接口（`AttachmentBlob`），列表与详情的读一律不碰字节表。备份不排除这两张表。
  - 只收 JPEG、PNG、WebP（按魔数判，不看扩展名与 Content-Type）；GIF、HEIC、SVG、PDF 拒。先 `DecodeConfig` 按文件头读尺寸，单边 >20000 或 >40 MP 直接拒（不分配像素，解压炸弹在这一步挡住）；按 EXIF 方向摆正后重新编码，只存新字节（EXIF、PNG 文本块、文件尾夹带的内容都不会留下）。缩到短边 ≤2000、长边 ≤10000；不透明出 JPEG q80（超 3 MB 依次退到 70、60），带透明出 PNG（超了铺白底改 JPEG）；缩略图恒为 JPEG。解码同时最多 2 张，排队超过 10 秒回 503。拒收的只记字节数与原因，不记内容、不记用户给的文件名。
  - 上限：每张工单「最后一条客服公开回复之后」本人最多 `RoundImageLimit`（10）张（含已上传未发出的；系统消息不清零），累计 `TicketImageLimit`（50）张；建单前暂存每人 `StagedImageLimit`（10）张；按账号每小时 `UploadsPerHour`（30）张（handler 的 `limitUpload`，FixedWindow）。图片在事务外处理，事务里先锁工单行（暂存锁 `LockUserTickets`）再数再插，并发上传数得准。上传受「须等客服回复」规则约束（与 `UserReply` 同口径）。
  - 挂到消息：建单与用户回复带 `attachment_ids`（一条最多 10 张，去重），必须是本人、还没发出、建单只认暂存的 / 回复只认传在这张工单上的；有一张对不上整笔 422 `fields.attachment_ids`。有图时回复正文可以为空（库里 CHECK 对 author_kind 为 user 与 agent 放开空正文，迁移 00138）；管理员提醒正文补「[图片 N 张]」。
  - 客服发图（2026-11-11，迁移 00138：`ticket_attachments` 加 `admin_id`，`user_id` 改可空，CHECK 两者恰有一个）：`POST /v1/tickets/:id/attachments`（后台，multipart 同门户，`limitUpload` 按账号每小时 30 张同一条规则）→ `AdminUploadAttachment`：锁工单行，关闭的回 `ErrReplyClosed`，只受累计 `TicketImageLimit`（客服的图不算进用户每轮的 `RoundImageLimit`，round 只数 `user_id` 非空的）；不受「须等客服回复」约束。`AgentReply` 收 `attachment_ids`（同口径：本人传在这张工单上、还没发出的，`repo.Uploader{Admin: true}`），回复能带图，审计 data 带 `images`。详情 `TicketAttachments(…, public=true)` 与下载 `AttachmentBlob` 在 SQL 里联 `ticket_messages` 仍过滤 `internal_note = false`（防御）。客服的图跟着工单走同一套删除（关单、已解决 7 天、对账）。守卫 `TestPGAttachmentAgentImages`（做过红绿：去掉下载的 internal_note 过滤后该用例失败）、`TestAdminUploadAndReplyIDs`。
  - 删除（2026-11-20 起统一）：关单当时不再删图，所有已解决的单一律由对账任务在已解决满 7 天后删（原先 closed 立刻删的出口取消）；已解决满 `ResolvedAttachmentTTL`（7 天，用户 11-11 定，配置常量、不进后台设置）仍没被重开，由对账任务删这张单的全部图片；用户回复重开时 `resolved_at` 清空、再解决时重写，所以重开即取消、再解决重新计时（不另记状态）。`purge_user_data` 一并删附件并做残留检查。
  - 对账任务 `support:attachments_sweep`（每 10 分钟，`7-59/10`）：删已关闭工单上漏删的、上传超过 1 小时没发出的、已注销用户的（经 identity `DeletedUserIDs`）、已解决满 7 天的，每类一轮最多 500 张，幂等（只按当前状态挑，删过的不会再挑中）；任务不重试（`MaxRetry(0)`），失败的下一轮（10 分钟后）接着做；看字节表体积（`pg_total_relation_size`），超 500 MB 记 Warn 并经 `AttachmentAlerts`（notify 的 `RaiseStorageAlert`，告警中心每天一条）告警。
  - 下载：门户 `GET /v1/support/tickets/:id/attachments/:aid[?thumb=1]`（只给本人工单里已发出的）、后台 `GET /v1/tickets/:id/attachments/:aid`；不存在、别人的、未发出、已删一律 404。响应头固定：Content-Type 只会是 image/jpeg 或 image/png、`nosniff`、`Content-Security-Policy: default-src 'none'; sandbox`、`Content-Disposition: inline; filename="<id>.<扩展名>"`、`Cache-Control: private, no-store`（写在 `handler/image.go`，forbidigo 按文件放行）。上传 `POST /v1/support/attachments`（暂存）与 `POST /v1/support/tickets/:id/attachments`：multipart 只认名为 file 的部分，请求体上限 10 MB + 64 KB（nginx 这两个路径 12m）。
  - 审计 `ticket.attachment_added` 只记尺寸、字节数、mime 与工单 id。守卫：`service/attachments_pg_test.go`（上传与挂接、拒挂、下载鉴权、上限、炸弹与伪装、四条关单路径、对账、已解决 7 天（第 6 天不删、第 7 天删、重开不删、再解决重新计时）、purge、20 路并发恰好 10 张）、`handler/attachments_test.go`（multipart、413、响应头、第 31 张 429）、`imagesafe` 单测。
