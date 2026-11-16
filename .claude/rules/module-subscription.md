---
paths:
  - "panel/internal/module/subscription/**"
---

# 订阅模块（状态、交付、拉取、续费）

> 部分小节已拆到 `module-subscription-doh.md`（按路径单独加载）。
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 订阅拉取细则 → `module-subscription-pull.md`（`service/pull*`、`fetch*`、`trace_*`、`handler/subscribe.go`）
> - 订阅域名分组、打分与探测 → `module-subscription-domains.md`（`service/domain_*`、`domains.go`、`link_base.go`、`handler/domains.go`、`probe_frame.go`）
> - 链接、换链、备注 → `module-subscription-links.md`（`service/rotate.go`、`links.go`、`link_*`、`label.go`、`handler/delivery.go`）
> - 后台改订阅（调整、换套餐、长期覆盖、终止）→ `module-subscription-admin.md`（`service/admin*`、`overrides.go`、`terminate.go`、`handler/admin*`）
> - 独立节点授权 → `module-subscription-node-grants.md`（`*node_grant*`）
> - 分销订阅细则 → `module-subscription-reseller.md`（`*reseller*`）
> - 谁能连、能拉哪些线（节点名单、管理员订阅、线路列表缓存、池用户组）→ `module-subscription-serving.md`（`service/serving*`、`admin_nodes*`、`nodes*`、`node_reads*`、`repo/serving*`）
> - 到期与续费窗口、续费、叠加、换套餐、延期、开通、试用、注销 → `module-subscription-lifecycle.md`（`service/expire*`、`renew*`、`stack*`、`extend*`、`plan_change*`、`provision*`、`trial*`、`close*`、`period*`）
> - 送流量、流量重置、配额滚动 → `module-subscription-quota.md`（`service/bonus*`、`reset*`、`resets_used*`、`quota_roll*`、`usage*`、`repo/quota*`）

## 状态口径（全仓库只认这里）
- 库里 `status` 只有 `active` / `expired`（`service/types.go`）；产品上的「能不能续费、叠加、换套餐」用 `StateAt` → `StateLive` / `StateRevivable` / `StateEnded`，关窗只看 `renewal_closed_at`（`service/state.go`）
- `State.AcceptsChange()` 是可续费、可叠加、可变更的唯一判定（`Renew`、`Stack`、`Extend`、`ChangePlan`、order 侧下单前都应对齐）
- 「当前订阅」：`SummariesByUsers` / `ByUser` 里 `currentIndex`（生效优先 → 到期晚 → 创建晚）（`service/read.go`、`service/state.go`）；后台别另写一套
- `status` 转换表只在 `CanTransition`（`active↔expired`）；关窗只写 `renewal_closed_at`、不经 `transition`（`service/state.go` 注释）

## 订阅拉取（`GET /:prefix/:token`）
- 细则在 `module-subscription-pull.md`、订阅域名分组在 `module-subscription-domains.md`。跨文件要守的：除「令牌有效、可救回」外一律 `ErrPullDenied` → handler 伪装 404；拉取与预览只读不改 `DeliverableNodes` 返回的切片；拉取路径上的缓存读不到时回落、不让拉取失败；入口页 CSP 不含任何订阅域名。
- 每个用户手里还算一份的订阅数 `HeldCountsByUser`（`renewal_closed_at IS NULL`，即 `StateLive` 加 `StateRevivable`；能续回的也算一份）给 order 查每人订阅数上限用。别和按套餐计数的 `LiveSubscriptionCounts`（catalog 用）混了。

## 链接、换链、备注
- 细则在 `module-subscription-links.md`。门户换链仅 `StateLive`；换链接 `rotateLocked` 吊销旧凭据立即失效并 `notifyRoster`；换备注名不通知名单。

## 后台改订阅与注销的口径
- 后台改订阅的细则在 `module-subscription-admin.md`。跨路径要守的：**长期覆盖生效只有一处 `Overrides.apply(v, plan)`**（配额滚动、过期续费重建、订单换套餐、`Usage` / `NextUsage` 都调它），新加读写配额上限的路径也要经它；续费不清覆盖；没有物理删除订阅；用户端不显示任何「调整过」字样。
- 后台改订阅（调整、改到期、改上限、加时长、加流量、重置流量、改设备数、改每期流量、改限速、换套餐、换链接、终止）一律经 `lockForAdmin` / `rejectDeletedOwner`：先不加锁读出属主，经 identity 的 `IsDeleted`（给用户行加共享锁）拒已注销账号 409，再锁订阅行（`service/internal.go`）。给 order/giftcard 的写方法（Provision、Renew、Extend 等）不在这里判断：注销时待付订单已在同一事务里取消，order、giftcard 在各自事务开头判断。

## 锁序
- 给 order/giftcard 的写方法在 `s.tx.Do` 内自己 `lockOwned`（FOR NO KEY UPDATE）；调用方先锁订单再调 subscription（`service/service.go` 包注释）
- 用户行与订阅行同在一个事务里时，一律先用户行、后订阅行：identity 先 `LockUser`（FOR NO KEY UPDATE）再调 `CloseUserSubscriptions`（注销）、`GrantSignupTrial`（注册）；subscription 自己从不显式锁 users 行（后台写入口经 `IsDeleted` 加的共享锁也排在锁订阅行之前），同一用户的多份订阅按 id 升序 `lockOwned`（`close.go`）。

## 数据巡检
- `service/integrity.go` / `repo/integrity.go`：`CheckExpireOverdue`（到期早于 now − `IntegrityGrace`（10 分钟）仍 active，走 `subscriptions_active_end_idx`）与 `CheckCloseOverdue`（expired、`renewal_closed_at` 为空、到期早于 now − `RenewalWindow` − 宽限，走 `subscriptions_expired_open_idx`），由 report:integrity 每 30 分钟调（规则见 `module-report-audit.md`「数据巡检」）。改到期扫描 `subscription:expire` 的节奏或单轮上限时，同步宽限与运维手册第 16 章。

## 批 3 有效订阅线路巡检
- `LiveSubscriptionsByPlan` 只读聚合 active 且没到期的订阅，排除管理员，按套餐返回份数及最多 5 个样例；report 再经 node.ServingNodeCounts 核对。按套餐绑池判断，不把它说成逐用户线路可达性检查（未套用户组过滤/独立授权）。

## 独立节点授权（`node_grants`，表属本模块）
- 细则在 `module-subscription-node-grants.md`。一条授权 = 某个节点单独给某个用户，只绑他的一份订阅：只有那一份的线路与名单里有它，流量记在那一份上；不看池与用户组，仍要那一份生效。绑的那份到期、停用、流量用完，节点暂停，**不自动换**。repo 不 JOIN nodes，节点事实经端口 `GrantNodes`。

## 分销订阅（迁移 00148；产品口径：客户第一次用链接才开始算、不能让客户找到我们网站）
- 第一次使用激活、不露站点、分销专用域名组、分销中心读写的细则在 `module-subscription-reseller.md`。给客户看的任何东西（配置名、导入页、托管链接、过期提示）绝不带站点名、绝不回落主域名。
- 两列：`reseller`（分销中心开的、挂在分销商账号下转卖）与 `activation_pending`（待激活；CHECK `subscriptions_pending_shape`：只许分销且 active）。只有 `Provision.Reseller` 开出分销订阅（order 的分销新购单履约时传），一开就是待激活。
- **待激活**：周期与配额窗口先按开通时刻占位。`StateAt(…, pending, now)` 对待激活且窗口没关恒为 `StateLive`（占位期末过没过都一样）；节点名单（`repo.ServingSubscriptions`）、到期扫描（`LockDueExpiries`）、巡检 `ExpireOverdueRows`、配额滚动（`quotaRollDueWhere`）、看板到期前瞻都 `NOT activation_pending`。续费（`Renew`）与后台加时长（`Extend`）对待激活一律接在占位期末之后、不重开。所有把订阅改成 expired 的写路径（注销、后台终止、分销销毁，`terminateLocked`）同时写 `activation_pending = false`。
- **零售路径看不见**：`loadSub` 带属主（门户、零售订单、礼品卡、送流量、重置）时分销订阅当作不存在（`ErrNotFound`）；分销的写只经 `LockReseller` / `lockReseller`（属主且是分销）、`Renewal.Reseller`、`ResellerDestroy`、`ResellerRotate`；后台入口（`lockForAdmin`）照常可改。`SubscriptionsByUsers`、`SubscriptionsByUserPlan`（ByUser、门户、礼品卡落点、order 同款判断）、`LinksByUser`、`HeldCountsByUser`（份数上限）、到期 / 过期 / 召回 / 流量通知扫描（`notify_reads.go`）都 `NOT reseller`；注销账号用 `AllSubscriptionIDsByUser`（含分销）一起停。

> 历史理由、实现细节与被精简条目的完整原文在 `docs/rules-history/module-subscription.md`（不自动加载，需要背景时再读）。
