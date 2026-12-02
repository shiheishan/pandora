---
paths:
  - "panel/internal/module/subscription/service/serving*"
  - "panel/internal/module/subscription/service/admin_nodes*"
  - "panel/internal/module/subscription/service/nodes*"
  - "panel/internal/module/subscription/service/node_reads*"
  - "panel/internal/module/subscription/repo/serving*"
  - "panel/internal/module/subscription/repo/node_reads*"
---

# 订阅模块：谁能连、能拉哪些线

## 谁能连、能拉哪些线（与 node 分工）
- 节点名单：`Service.ServingSubscriptions` + `repo.ServingSubscriptions`（生效且未耗尽流量：本期窗口里没有 `remaining <= 0` 的限额行，remaining 含送的量；一次性套餐流量用完后订阅仍 active 但不进名单；账号、套餐绑池、池用户组不在这里判）（`service/serving.go`）；独立节点计量授权还有本月余量时，这份即使流量用完或过期也带 `GrantOnly` 进名单（细则见 module-subscription-node-grants.md）；结果带 `PlanID`，node 按套餐取线路（catalog `PlanPools`）
- 管理员订阅拿全部在线节点（`service/admin_nodes.go`）：管理员名单归 auth，经 `AdminDirectory` 端口（`UseAdmins`，在 `MissingPorts` 里）每次现取，不读 `admins` 表。`ServingSubscriptions` 给每份订阅带 `Admin`，并把管理员的订阅从「流量用尽移出名单」里豁免（状态与到期照常判）；拉取时 `NodeQuery.Admin` 由 `isAdmin(row.UserID)` 填，读名单失败拉取就失败、不降级成普通用户。节点侧口径见 `module-node.md`；授予/取消管理员的名单纪元由 auth 经 identity `NotifyRosterChanged` 推进
- 订阅里的线路列表：`NodeSource.DeliverableNodes` 由 node 实现（`node/service/node_source.go`），`NodeQuery` 带 `PlanID`（线路池按套餐绑定），subscription 经 `UseNodeSource` 注入；没装配拉取/预览回 `ErrDeliveryUnavailable`（503）（`service/nodes.go`、`service/pull.go`）
- `DeliverableNodes` 的结果按（套餐版本, 用户组）在 node 进程内缓存 5 秒、被所有命中者共享：拉取与预览只读不改返回的切片和 `Config`（`node/service/delivery_cache.go`）
- 拉取路径先判主人 `identity` 账号 `active`、再调 `DeliverableNodes`，用户组取自同一次 `Owners.Get`（`identitysvc.User.UserGroupID`），不另读；门户预览 `MyNodes` 还要求 `StateLive` + 有效凭据，只给名称、协议、倍率（节点标签只在后台用，门户不显示，用户 2026-10-14 定）（`service/pull.go`、`service/nodes_preview.go`）
- 池用户组限定：node 侧只有 `poolAdmits`（`node/service/delivery.go`）；默认组（`user_group_id` 为空）进不了限定了组的池
- 没划进池的节点不服务任何人（fail closed）；心跳超时、运行异常不在 SQL 里硬删，线路侧用 `preferFresh` 分层（`node/service/delivery.go`）
- 影响名单的事实变了：写路径里调 `notifyRoster` → 提交后 `RosterNotifier.SubscriptionsChanged`（node 注册）（`service/service.go`、`service/rotate.go`）；换备注名 `SetMyLabel` **不**通知名单

> 从 `module-subscription.md` 拆出，按路径单独加载，文字未改。
