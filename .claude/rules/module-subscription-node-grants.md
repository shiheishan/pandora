---
paths:
  - "panel/internal/module/subscription/service/node_grant*"
  - "panel/internal/module/subscription/repo/node_grants*"
  - "panel/internal/module/subscription/handler/node_grants*"
  - "panel/internal/module/subscription/model/node_grant*"
  - "panel/internal/module/subscription/service/grant_traffic*"
  - "panel/internal/module/subscription/repo/grant_traffic*"
---

# 订阅模块：独立节点授权（`node_grants`，2026-11-12 由 node 迁来，表属本模块）

- 一条授权 = 某个节点单独给某个用户，只绑他的一份订阅（`subscription_id`，可空 = 还没绑、不服务；迁移 00143 复合外键 (subscription_id,user_id)）：只有那一份的线路与名单里有它，流量记在那一份上。不看池与用户组；仍要那一份生效。同一节点不限人数。代码：`model/node_grant.go`、`repo/node_grants.go`、`service/node_grants.go`（后台增改收回、到期、给 node 的两个读口）、`node_grant_bind.go`（门户我的独立节点、改绑、下单落点）、`node_grant_purchase.go`（购买的持有情况与履约）、`handler/node_grants.go`、`task` 的 `node:grant_expire`。
- 节点事实经端口 `GrantNodes`（`UseGrantNodes`，node 实现，在 `MissingPorts` 里）：展示名（列表含已删除节点）、节点在不在、提交后推名单纪元（`MarkUsersChanged`）、到期任务立即推纪元（`BumpUsersEpoch`）。能绑哪些套餐读 catalog 的 `NodeBindPlans`（商品表属 catalog，经本模块的 `Catalog` 端口，2026-11-12 4.2b 起）。repo 不 JOIN nodes。node 的名单与线路经它自己的 `NodeGrants` 端口调本模块的 `ActiveGrantNodeIDs` / `ActiveGrantsByNodes`（SQL 与迁来前逐字相同）。
- **迁移时刻意不变**：路径（`GET/POST /users/:id/node-grants`、`GET /nodes/:id/grants`、`PATCH/DELETE /node-grants/:id`、门户 `GET /me/node-grants`、`POST /me/node-grants/:id/bind`）、JSON 形状、幂等作用域 `node_grant_create` / `node_grant_revoke`、审计代号 `node.grant_create|update|rebind|revoke|purchase|renew`（资源类型 `user`）、错误文案、定时任务类型名 `node:grant_expire` 与调度（每分钟、low、Unique 50 秒）。
- 能绑哪份（`grantBindable`）：生效中的任一套餐（一次性也算，用户 2026-12-02 定，取代 11-11「一次性不算」），且套餐是节点挂过的商品所属套餐之一；节点没有商品或有没挂套餐的旧商品时不限套餐。新买落点 `NodeBindTarget`（order 下单调；不给取到期最晚的合格那份，没有回 `ErrNodeNeedsTimedPlan`）；续费沿用原来那份。后台建授权可指定（只要属于这个用户、没彻底停用），不指定放合格的那份，一份都没有先不放。
- 绑的那份流量用完：节点暂停（`MyNodeGrants` 的 `paused`），**不自动换**（用户 11-11 定）。**绑的那份订阅到期或停用不再影响节点**（用户 2026-11-21 定）：授权有效期内，`repo.ServingSubscriptions` 仍带这份订阅（`GrantOnly`，不看流量窗口），node 名单只把它并进授权节点、不进套餐池（`poolRosters` 对 GrantOnly 只写 entries）；拉取 `authenticate` 在非 `StateLive`（含续费窗口已关）且凭据可用、非分销、有有效授权时判 `pullGrantOnly`：照常渲染，只下发授权节点（`NodeQuery.GrantOnly` → `withGrantedNodes`，不下发套餐线路、不走管理员全节点），私有 DoH 也放行。授权到期后这份订阅回到原判定（过期提示或 404）；两者都过期的处理未定。守卫 `TestGrantOnlyServingPG`。改绑都写审计 `node.grant_rebind`（from/to）并推名单纪元；门户改绑不挂幂等键（放到已在的那份不改）。
- 节点自己的流量（00183，用户 2026-12-02 定）：授权列 `traffic_limit`（NULL = 不限，流量记在绑的那份上，后台送的与旧授权按此）、`traffic_used`、`traffic_anchor`（购买时刻）、`traffic_period_end`（锚点加整月，`nextGrantTrafficEnd`；季付年付同样每月一份）。购买与续费照商品的 `traffic_bytes` 写限额（续费只改限额，本期已用与清零日不动）；迁移把现有订单来源的有效授权按 100G、锚 `created_at` 起算。`node:grant_expire` 顺带 `RollGrantTraffic` 滚到期的月份（已用清零）。
  - 记账（`charge.go`）：一批流量落在有余量的计量授权的节点上时整批记到授权（只扣节点自己的，不扣套餐），余下的才进套餐；锁序 授权 → 配额 → 用量。
  - 下发（`repo.ServingSubscriptions`）：计量授权还有余量时，即使那份套餐流量用完或已过期也带 `GrantOnly`（只放行授权节点）；用完只停这个节点，月底清零后恢复。不限额授权只在那份不生效时走 GrantOnly（11-21 口径），套餐生效但流量用完照旧暂停。已知边界：一份同时绑着计量与不限额授权、因计量授权进 GrantOnly 时，不限额那个节点也跟着放行（流量记不到套餐上），暂不处理。
  - 读口：后台授权与门户我的独立节点都带 `traffic: {limit_bytes, used_bytes, reset_at} | null`；门户 `paused` 对计量授权表示本月用完。守卫 `service/grant_traffic_pg_test.go`。
- 购买（V-84 二期）：商品与价格在 catalog，买家能不能买、取价在 order（`node_shop.go`）；`NodeGrantHolding`（加行锁，到期未翻状态的当没有）给下单取价，`HeldNodeGrants` 给门户商品列表，`ApplyNodePurchase` 加入 order 履约事务：没有有效授权新建（来源 order，到期 = 付款时间 + 一个周期，备注「节点购买 订单号」），已有顺延一个周期，长期有效的不动，过期未翻状态的先收口再新开并接着用旧的那份。
- 守卫：`service/node_grants_pg_test.go`（`TestNodeGrantAdminPG` 的有效集合去掉到期条件会变红，2026-11-12 验证过；`TestNodeGrantBindPG`、`TestNodePurchaseGrantPG`、`TestGrantBindable`）、`task/task_test.go`（类型名与调度）、node 的 `TestGrantDeliveryPG`、order 的 `node_order_pg_test.go`。

> 从 `module-subscription.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-subscription.md`。
