---
paths:
  - "panel/internal/module/subscription/service/rotate*"
  - "panel/internal/module/subscription/service/links*"
  - "panel/internal/module/subscription/service/link_*"
  - "panel/internal/module/subscription/service/label*"
  - "panel/internal/module/subscription/service/plan_names*"
  - "panel/internal/module/subscription/handler/delivery*"
  - "panel/internal/module/subscription/handler/public*"
  - "panel/internal/module/subscription/render/profile*"
---

# 订阅模块：链接、换链、备注

- 门户链接列表：`MyLinks` 列续费窗口没关的订阅（过期可救回仍列，`Expired` 只读）（`service/links.go`）
- 门户换链：仅 `StateLive`；过期回 `ErrRotateWhileExpired`（`service/rotate.go`）
- `rotateLocked`：吊销凭据、签新凭据、`RotateProxyUUID`、事件 `link_rotated`、审计、`notifyRoster`（`service/rotate.go`）
- 门户限频：`handler/delivery.go` 的 `rotateRules`（间隔 10 分钟、每份 24h 5 次、账号 24h 20 次）；后台 `AdminRotate` 不限频、原因选填（≤200 字）；后台改订阅的原因一律选填（`cleanText` 的 `minReasonRunes = 0`，没填审计里没有 reason）
- 后台换链接通知属主：`AdminRotate` 在同一事务里调 `LinkNotifier.LinkRotatedByAdmin`（`service/link_notify.go`，app 适配到 notify 的 `NotifyLinkRotated`，模板 `subscription.link_rotated`），返回错误时换链接一起回滚；门户 `MyRotate` 不通知。加时长、加流量、重置流量不通知。`LinkNotifier` 在 `MissingPorts` 里
- 备注名：`NormalizeLabel`（`service/label.go`），配置名 `render.ProfileName(site, label, plan)`（`render/profile.go`，有备注名只显示备注名，没起备注名是「站点名 · 套餐名」，站点名取站点设置不写死）；拉取路径的套餐名经 `planNameCache`（`service/plan_names.go`，30 秒进程内缓存，读不到回落只有站点名，不让拉取失败）；路由 `sub_rename` 每分钟 10 次（`handler/handler.go`）
- 复制订阅链接的审计：门户复制按钮成功后调 `POST v1/me/subscriptions/:id/link-copied`（`handler/public.go` 的 `linkCopied`，204，按账号每分钟 20 次 `sub_link_copied`），`Service.NoteLinkCopied` 只认本人的份（别人的、不存在的都回 404）并写审计 `subscription.link_copied`（`ActionLinkCopied`，不带链接与令牌，来源 IP 与 UA 由审计层统一附带）。前端 `common/subscriptions.ts` 的 `useReportLinkCopied`，复制的四处（我的套餐、LinkBox、导入页两处）成功后上报，失败不打扰用户；主题（skin）不做这件事。守卫：`service/link_copied_pg_test.go`（本人上报记一条且不含令牌、别人的份与不存在的回 404 不写审计、未登录 401）。
- 分销订阅的配置名与链接另有口径，见 `module-subscription-reseller.md`。

> 从 `module-subscription.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-subscription.md`。
