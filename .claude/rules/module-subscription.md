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

## 状态口径（全仓库只认这里）
- 库里 `status` 只有 `active` / `expired`（`service/types.go`）；产品上的「能不能续费、叠加、换套餐」用 `StateAt` → `StateLive` / `StateRevivable` / `StateEnded`，关窗只看 `renewal_closed_at`（`service/state.go`）
- `State.AcceptsChange()` 是可续费、可叠加、可变更的唯一判定（`Renew`、`Stack`、`Extend`、`ChangePlan`、order 侧下单前都应对齐）
- 「当前订阅」：`SummariesByUsers` / `ByUser` 里 `currentIndex`（生效优先 → 到期晚 → 创建晚）（`service/read.go`、`service/state.go`）；后台别另写一套
- `status` 转换表只在 `CanTransition`（`active↔expired`）；关窗只写 `renewal_closed_at`、不经 `transition`（`service/state.go` 注释）

## 谁能连、能拉哪些线（与 node 分工）
- 节点名单：`Service.ServingSubscriptions` + `repo.ServingSubscriptions`（生效且未耗尽流量：本期窗口里没有 `remaining <= 0` 的限额行，remaining 含送的量；一次性套餐流量用完后订阅仍 active 但不进名单；账号、套餐绑池、池用户组不在这里判）（`service/serving.go`）；结果带 `PlanID`，node 按套餐取线路（catalog `PlanPools`）
- 管理员订阅拿全部在线节点（`service/admin_nodes.go`）：管理员名单归 auth，经 `AdminDirectory` 端口（`UseAdmins`，在 `MissingPorts` 里）每次现取，不读 `admins` 表。`ServingSubscriptions` 给每份订阅带 `Admin`，并把管理员的订阅从「流量用尽移出名单」里豁免（状态与到期照常判）；拉取时 `NodeQuery.Admin` 由 `isAdmin(row.UserID)` 填，读名单失败拉取就失败、不降级成普通用户。节点侧口径见 `module-node.md`；授予/取消管理员的名单纪元由 auth 经 identity `NotifyRosterChanged` 推进
- 订阅里的线路列表：`NodeSource.DeliverableNodes` 由 node 实现（`node/service/node_source.go`），`NodeQuery` 带 `PlanID`（线路池按套餐绑定），subscription 经 `UseNodeSource` 注入；没装配拉取/预览回 `ErrDeliveryUnavailable`（503）（`service/nodes.go`、`service/pull.go`）
- `DeliverableNodes` 的结果按（套餐版本, 用户组）在 node 进程内缓存 5 秒、被所有命中者共享：拉取与预览只读不改返回的切片和 `Config`（`node/service/delivery_cache.go`）
- 拉取路径先判主人 `identity` 账号 `active`、再调 `DeliverableNodes`，用户组取自同一次 `Owners.Get`（`identitysvc.User.UserGroupID`），不另读；门户预览 `MyNodes` 还要求 `StateLive` + 有效凭据，只给名称、协议、倍率（节点标签只在后台用，门户不显示，用户 2026-10-14 定）（`service/pull.go`、`service/nodes_preview.go`）
- 池用户组限定：node 侧只有 `poolAdmits`（`node/service/delivery.go`）；默认组（`user_group_id` 为空）进不了限定了组的池
- 没划进池的节点不服务任何人（fail closed）；心跳超时、运行异常不在 SQL 里硬删，线路侧用 `preferFresh` 分层（`node/service/delivery.go`）
- 影响名单的事实变了：写路径里调 `notifyRoster` → 提交后 `RosterNotifier.SubscriptionsChanged`（node 注册）（`service/service.go`、`service/rotate.go`）；换备注名 `SetMyLabel` **不**通知名单

## 订阅拉取（`GET /:prefix/:token`）
- 细则在 `module-subscription-pull.md`、订阅域名分组在 `module-subscription-domains.md`。跨文件要守的：除「令牌有效、可救回」外一律 `ErrPullDenied` → handler 伪装 404；拉取与预览只读不改 `DeliverableNodes` 返回的切片；拉取路径上的缓存读不到时回落、不让拉取失败；入口页 CSP 不含任何订阅域名。
- 每个用户手里还算一份的订阅数 `HeldCountsByUser`（`renewal_closed_at IS NULL`，即 `StateLive` 加 `StateRevivable`；能续回的也算一份）给 order 查每人订阅数上限用。别和按套餐计数的 `LiveSubscriptionCounts`（catalog 用）混了。

## 链接、换链、备注
- 细则在 `module-subscription-links.md`。门户换链仅 `StateLive`；换链接 `rotateLocked` 吊销旧凭据立即失效并 `notifyRoster`；换备注名不通知名单。

## 到期与续费窗口
- `RenewalWindow` = 30 天（`service/types.go`）；`ExpireDue`：到期改 `expired`（不动凭据）→ 满窗写 `renewal_closed_at` 并吊销凭据（`service/expire.go`）
- 两类套餐（catalog `Plan.Kind`）加订阅套餐的流量重置方式（`Plan.TrafficReset`，00070）：流量「主行」落在哪一行一律按套餐判断（`trafficPeriod(plan)`：一次性 → total，订阅 + `month` → month，其余订阅 → cycle），开通、换套餐、叠加、续费重建配额前先 `withPlanTraffic` 把版本里跟着套餐走的那条流量定义（cycle、total，以及按月重置套餐的 month）的 period 改对，不信版本里存的 period；非按月重置的套餐上 day / month 是独立滚动窗口，原样保留（都改成 cycle 会折成多条同周期定义、建配额撞唯一键）。按月重置的订阅套餐没有 cycle 流量行：主行是从开通日起算的 month 行，订阅本身仍按价格档（季、年）计费到期（`service/internal.go`）
- 期末 `PeriodEndFor`：订阅按周期；一次性有天数 = 起点 + N 天，永久 = 远期哨兵，同时 `PermanentFor(价格)` 为真（一次性价没有有效天数）时订阅的 `permanent` 列写真（`service/period.go`）。**永久是订阅上的标记，与套餐类型无关**：订阅套餐也可以永久。库约束 `subscriptions_permanent_horizon`：`permanent` 为真时期末必须晚于周期起点 50 年；所以每条把期末改回有期限的写路径要同时清标记——后台改到期（`AdminSetPeriodEnd`）、注销（`CloseUserSubscriptions`）、后台终止（`AdminTerminate`）、换套餐（按新价格重定）、叠加（`StackPermanent`）。新加改期末的写路径要么保持哨兵，要么写 `permanent = false`。守卫 `service/permanent_pg_test.go`
- 续费 `Renew`：只许订阅套餐（一次性回 `ErrRenewOneTime`）；提前续接 `RenewalBase`，版本与配额不动，新周期开始时由配额滚动切到套餐当前版本；过期恢复当场切到当前版本并 `rebuildQuotas`（清已用与送的量）（`service/renew.go`、`service/plan_change.go`）
- 叠加 `Stack`：只许一次性套餐、同一个套餐（版本须属于它）；total 行上限加上新版本的流量（饱和加，新版本不限就置不限），已用与送的量不动、不写重置日志；期末 `StackEnd(原期末, 原是否永久, now, 价格)`（原来永久就不变、新价永久则永久、否则 max(原到期, now) + N 天；叠加后的标记 `StackPermanent`）；版本切到下单时的当前版本；已过期没停用的恢复成 active；事件 `renewed`（payload `mode: stack`）（`service/stack.go`）
- 换套餐 `ChangePlan` 可以跨类型，周期从现在起按新价重开，`rebuildQuotas` 按新版本重建（`service/plan_change.go`）
- 延期 `Extend`：救回折算 cycle 上限、走过到期日重对齐 day/month（`service/extend.go`）；按月重置套餐的主行是 month 行，所以救回不按天数折算流量（每月一份与天数无关），只在订阅走过到期日时随 month 行重新起算、清已用并记重置日志
- 开通 `Provision`：按套餐类型与流量重置方式建 cycle、month 或 total 流量行（`service/provision.go`）；注册试用 `GrantSignupTrial` 与它共用 `provisionAt`（指定起止），不建订单、不计佣，每人终身一次（`subscription_trials` 主键，只追加），套餐不可用时记日志跳过（`service/trial.go`）
- 试用标记：门户 `MySubscriptions` 按本人一次 `repo.TrialSubscriptionIDs` 填 `IsTrial`，DTO `is_trial`；不放进 `summarize`，免得 order、giftcard 的 `ByUser` 每次多一条 SQL。后台用户详情、用户列表经 `AdminSubs` 整页一次 `TrialSubscriptionIDs` 批量填 `is_trial`（列表与详情同一入口）
- 注销账号 `CloseUserSubscriptions`：identity 在注销事务里调，生效中的改 expired（到期截到现在）、关续费窗口、吊销全部凭据，提交后通知名单（`service/close.go`）
- 后台改订阅的细则在 `module-subscription-admin.md`。跨路径要守的：**长期覆盖生效只有一处 `Overrides.apply(v, plan)`**（配额滚动、过期续费重建、订单换套餐、`Usage` / `NextUsage` 都调它），新加读写配额上限的路径也要经它；续费不清覆盖；没有物理删除订阅；用户端不显示任何「调整过」字样。
- 后台改订阅（调整、改到期、改上限、加时长、加流量、重置流量、改设备数、改每期流量、改限速、换套餐、换链接、终止）一律经 `lockForAdmin` / `rejectDeletedOwner`：先不加锁读出属主，经 identity 的 `IsDeleted`（给用户行加共享锁）拒已注销账号 409，再锁订阅行（`service/internal.go`）。给 order/giftcard 的写方法（Provision、Renew、Extend 等）不在这里判断：注销时待付订单已在同一事务里取消，order、giftcard 在各自事务开头判断。

## 送流量
- `GrantBonus`（`service/bonus.go`）：礼品卡、后台「加流量」（`AdminGrantTraffic`，同一事务、审计 `traffic_granted`）、盲盒奖品共用，加到流量配额行的 `bonus_value`（饱和加）：订阅套餐加在本周期 cycle 行（按月重置的套餐是本月 month 行；滚动时清零，当期有效），一次性加在 total 行（一直有效）；主行的周期末已过但还没滚时回 `ErrBonusPeriodSwitching`（加上去会被紧接着的滚动清掉）；只许 `StateLive`（否则 `ErrNotActive`），没有限额流量行回 `ErrUnlimited`；不写事件与审计（调用方写），提交后通知名单
- `remaining`（生成列）= `limit_value + bonus_value − consumed`：扣量、名单、拉取总量、流量提醒都按它；换套餐与过期恢复重建配额时清零

## 流量重置
- 付费重置次数 `ResetsUsed`（`service/resets_used.go`）：数 `traffic_reset_logs` 里 reason = order 的不同订单号，订阅套餐从本周期 cycle 行起点（按月重置的套餐从本月 month 行起点，所以次数上限是每月；`resetSince(plan, sub, qs)`）、一次性从 total 行起点起数；order 建重置单时与 `Plan.ResetLimit` 比，摘要里也带 `ResetsUsed`、`ResetLimit`、`ResetPrice`
- 后台手动、礼品卡、用户购买（xb-order #32）共用 `ResetTraffic`（`service/reset.go`）：只清生效中订阅全部流量配额行的已用量，每行一条 `traffic_reset_logs`，提交后通知名单；原因 `manual`（ActorID 必填）、`gift_card`、`order`（`ResetOrder`，UserID 必填校验归属，备注写订单号，由 order 履约流量重置单时调）。`TrafficReset.At` 非零时按它判生效（order 结算传结算时刻），零值用自己的时钟
- 后台订阅模板接口与流量重置记录接口已删，`subscription_templates` 表一起删掉（迁移 00068），订阅一律用内置模板。重置日志 `traffic_reset_logs` 照写，`ResetsUsed` 照读；它只剩 `traffic_reset_logs_sub_idx` 一个索引（`PaidResetCounts` 用），以后加按别的列读的 SQL 要连索引一起加

## 配额滚动
- `RollQuotas`：第一遍后 `QuotaRollsRemain`，有则隔 `rollQuotaRetryDelay` 再滚一遍（`service/quota_roll.go`）
- 滚动清零 `consumed` 与 `bonus_value`；订阅套餐的 cycle 行滚进新周期时把订阅的 `plan_version_id` 切到套餐当前版本（`SwitchPlanVersions`，只改仍是旧版本的行），上限按新版本写；版本里没有这一行的定义就不动上限（一次性套餐遗留的 cycle 行照滚、不切版本）
- 按月重置的订阅套餐（`plans.traffic_reset = month`）的流量 month 行与 cycle 行同样跟版本走：滚进新月时上限按套餐当前版本的 month 定义写、并带动订阅切版本，日志原因记 `cycle_roll`。判断在 `rollTargets` 返回的 `follow` map（按配额行 id：行是 cycle，或是流量 month 行且所属套餐是按月重置的订阅套餐）；别的套餐上的 day / month 行仍是独立窗口，不刷新上限、不带动切版本（`TestMonthRowOnCyclePlanDoesNotFollowVersionPG`）。守卫：`service/month_reset_pg_test.go`
- 周期起止只在 `period.go` 算，repo 只筛到期行
- 门户要看得出「下期会变」（P4，用户 10-21 定）：`summaryOf` 给每份算 `Usage`（锁定版本的流量定义、生效设备上限、限速，`usageOf`）与 `NextUsage`（`nextUsageOf`：只有订阅套餐、没停用、`plan.CurrentVersionID` 非空且不是锁定版本、三项里至少一项不同才有，口径同上面滚动切版本；一次性恒为 nil）；目标版本与锁定版本在 `summarize` 里同一次 `VersionsByIDs` 读，不加 SQL。门户 DTO `usage` / `next_usage`（`service/read.go`、`handler/dto.go`）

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
