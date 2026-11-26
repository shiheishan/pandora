---
paths:
  - "panel/internal/module/notify/service/alerts*"
  - "panel/internal/module/notify/service/admin_*"
  - "panel/internal/module/notify/service/notice_admin_ops*"
  - "panel/internal/module/notify/service/registry_admin_ops*"
  - "panel/internal/module/notify/repo/alerts*"
  - "panel/internal/module/notify/handler/alerts*"
---

# 通知：后台对用户的操作通知、巡检与防御告警、告警中心

- 后台对用户的操作通知（用户 10-21 定，`registry_admin_ops.go`、`notice_admin_ops.go`，种子迁移 00063）：只有后台换链接 `subscription.link_rotated`（subscription 的 `AdminRotate` 经 `LinkNotifier` 调 `NotifyLinkRotated`，去重键 `link-rotated:<订阅>:<换的时刻微秒>`）与后台开待付单 `order.pending_created`（order 的人工开单 pending 经 `PendingNotifier` 调 `NotifyOrderPending`，去重键 `order-pending:<订单>`）；加时长、加流量、重置流量、门户自己换链接、赠送与线下开单都不通知。
  - 两个都是 transactional、邮件 / 站内信 / Telegram 三渠道：别人替用户做的、改变能不能用或要不要付钱的事，关掉了用户会连不上或错过付款期限，不让退订（与 `order.paid` 同类）。
  - 都在调用方事务里经 `NotifyUser` 写，写失败业务回滚；app 适配器在 `internal/app/adapters.go`（`subLinkNotifier`、`orderPendingNotifier`），subscription / order 不 import notify。
  - 套餐名经 `Plans` 读，换链接带备注名（`备注名 · 套餐名`，与门户卡片一致）；付款期限按站点时区到分钟（`noticeTime`），金额两位小数加「 元」；链接只经 settings 的 `SiteURL` 拼（`portalURL`：`<主域名>/#/subs`、`/#/orders`（门户订单详情按订单 id 定位，不认订单号，所以链到订单页，待付卡在页顶））。文案按门户叫法（套餐、一份、链接、App），不出现门户禁用词。

- 数据巡检告警（模板 `admin.integrity_alert`，迁移 00059 种子与 `registry.go` 逐字一致）：report 的 `RunIntegrity` 在自己的事务里调 `NotifyAdminsIntegrity`，变量只有 `check`（中文名）、`code`、`count`，不带样例与业务数据；没有后台开关，`adminChat` 不可发时只记告警中心（见下）、不写投递、回 false（report 据此不记告警时的数）。去重键 `integrity:<code>:<这一段违例起点的秒>:<count>`，撞键也回 true。这条去重键不关某个用户：`notification_events.user_id` 自 00059 起可空（`model.Event.UserID` 是指针，`adminNotice.AboutID` 为 `uuid.Nil` 时写空）。

- 节点防御告警（模板 `admin.defense_alert`，迁移 00079 种子与 `registry.go` 逐字一致）：node 的 `node:defense_alerts` 每分钟调 `NotifyAdminsDefense`，变量 `title` / `server` / `detail` / `advice`（各自按字数截断后再进模板），去重键 `defense:<Key>`；与数据巡检告警一样不关某个用户。2026-11-26 起有降级开关 `notify.defense_telegram`（`SwitchNotifyDefenseTelegram`，迁移 00171，默认开、缺行按开）：关着时 `NotifyAdminsDefense` 只写告警中心、不写投递、回 false（节点防御与订阅防御共用这一条出口）；去重键断路器 / 拒收 / 熄火按「类别:UTC 日」合并（见 module-security-defense-core.md）。新增管理员群组模板时两处都要改：`registry.go` 的 `templateDefs` 与迁移种子（`TestSeedTemplatesMatchRegistry` 守着），并在 `writeAdminNotice` 的无用户白名单里显式放行。

- 告警中心（2026-11-10，迁移 00126 `admin_alerts`，`service/alerts.go`、`repo/alerts.go`、`handler/alerts.go`）：节点防御、订阅防御（guard 经 `guardAlerts` 适配）、访问记录健康（access）、数据巡检四类告警进 `NotifyAdminsDefense` / `NotifyAdminsIntegrity` 时，先在调用方事务里 `raiseAlert` 落一行（来源 `source`、级别 `severity` 都有 CHECK；`DefenseAlert` 的 `Source` / `Severity` 空串按 `node_defense` / `warn`），再照旧在群组可发时写 Telegram 投递；没配管理员群组也落库。去重键 `defense:<Key>` / `integrity:<code>:<起点秒>`（UNIQUE）：同一键再触发只 `hits+1`、刷新 `last_at` 与正文和级别，已确认的不重新打开（同一件事 Telegram 也只发一次）；情况变了由调用方换键（节点防御键按节点启动 id〔同一次启动一条，不随累计数换键〕、订阅防御按天 / 按小时）。提交后推实时 topic `alerts.changed`（只发管理端）。
  - 后台接口 `GET v1/alerts`（`state=open` 缺省 / `all`，其余 422；分页 `pagination.Parse` 缺省 20、上限 100；回 `{alerts,total,open}`，`open` 恒为全部未确认数，给徽标用）、`POST v1/alerts/:id/ack`（不存在 404，已确认的照样 200、不再写审计）、`POST v1/alerts/ack-all`（回 `{acked}`，0 条不写审计）；只要登录，不挂幂等。审计 `alert.acked` / `alert.acked_all`，对象类型 `admin_alert`。
  - 保留期：`retention:notify` 按 `last_at` 删 180 天前的（`AlertRetentionDays`）。
  - 第五类来源 `system`（迁移 00133 改 CHECK）：report 的系统状态评估经 `RaiseSystemAlert`（`service/admin_system.go`）写，只进告警中心、不写 Telegram 投递，去重键 `system:<组件>:<UTC 日 yyyymmdd>`。组件恢复后 `ResolveSystemAlerts` 自动收口（见 module-report-audit.md）。前端 `security/alerts.ts` 的 `ALERT_SOURCES` 同步。
  - 溯源链接（迁移 00151 `admin_alerts.trace`，≤80 字，缺省空串）：`DefenseAlert.Trace` 经 `traceOf` 只留 `account=<用户 id>` / `ip=<地址>` 两种形状，其余写空；只进告警中心不进 Telegram。DTO `trace`，后台告警卡有值就画「溯源这个账号 / IP →」（`security/alerts.ts` 的 `alertTraceQuery` 再认一遍形状），链到 `#/security/todo/trace?…`。现在只有拦截报告带它（见 panel-http.md「拦截报告」）。守卫 `service/alerts_trace_test.go`。
  - guard 的告警（`security/service/alerts.go`）带级别：疑似泄露 warn、命中突增 warn（键 `guard-surge:<小时>`；同一小时只在第一次过线、或命中数翻倍时再报，翻倍那次只刷新告警中心的次数与正文，Telegram 撞去重键不重发；免得每 10 秒刷一次）、「有来源在猜订阅链接」info（`scanTally` 按 UTC 日数猜链接的来源，最多 5000 个，来源数变多才重发，键 `guard-scan:<日>`）。

> 从 `module-notify.md` 拆出，按路径单独加载，文字未改。
