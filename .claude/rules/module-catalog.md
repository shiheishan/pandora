---
paths:
  - "panel/internal/module/catalog/**"
---

# 套餐与目录模块

- 两类套餐（`plans.kind`，建好后不可改，价格经复合外键 `(plan_id, plan_kind)` 钉住）：
  - 订阅套餐 `subscription`：只有 (month,1) (month,3) (month,6) (year,1) 四档价；版本的流量配额 period 由 `plans.traffic_reset` 定：`cycle`（默认，每计费周期一份、随续费清零）或 `month`（按开通日起算每个自然月一份，买季付、年付也每月给一份）。
  - 一次性套餐 `one_time`：只有一个在售价 (one_time,1) + `validity_days`（空 = 永久）；流量配额 period = `total`；`allow_renewal` 恒 false（库里 CHECK）。
  - `plans.traffic_reset`（`cycle` | `month`，迁移 00070）：建套餐时选，之后不可改（触发器 `plans_traffic_reset_guard` 抛 `restrict_violation`，因为已发的订阅按它落了配额行）；一次性套餐只能是 `cycle`（CHECK `plans_traffic_reset_kind`）。`validateTrafficReset`：请求缺省或空串按 `cycle`，一次性选 `month`、或值不认识都回字段错 `traffic_reset`。后台套餐行与用户端 `portalPlan` 都回 `traffic_reset`。
  - 配额 period 由 `trafficQuotas(kind, reset, bytes)` 按类型与 `traffic_reset` 落（一次性 → total，订阅 + month → month，其余 → cycle），不让人选版本里的 period；不限流量就没有配额行。改用量（`UpdateUsage`）沿用套餐当前的 `traffic_reset`。
- 后台详情一次保存（2026-11-29 用户选 B，照 GVBoard 一张表单，`service/plan_save.go` 的 `SavePlan`）：`PUT v1/plans/:id`（幂等 `catalog_plan_save`），请求体是整张表单（基本、销售、`reset`〔null = 关〕、用量、订阅六档 `prices`〔null = 不卖这一档〕或一次性 `unit_amount` + `validity_days`、`pool_ids`、`boosts`、`publish`、`update_existing`），回 `{plan, synced_subscriptions}`。先全部校验再进事务；事务内 `lockEditablePlan`（FOR UPDATE、row_version 对上，旧值回 409），各块与现值比、只写变了的块（顺序 基本、销售、重置、加油包、价格、权限组），每写一块套餐 `row_version` 加一并记原来那块的审计动作，空操作不加不记。列表行内的新购 / 续费开关仍走 `PUT v1/plans/:id/sales`；原来的 basic / reset / boosts / prices / pools / usage 分块接口与 `POST .../versions/:vid/publish` 已删。
- 新建（`CreatePlan`）一个事务建成：套餐 → 草稿版本 1（用量）→ 线路 → 价格 → 可选发布（`publishTx`）。code 由名称自动生成（`code.go`，与设计稿 autoCode 同一套词表与规则，重名加 `-2`、`-3`），之后不改。
- 用量（流量、设备、连接数上限、限速）变了写进草稿版本（没有就新建），套餐已有当前版本就在同一事务里直接发布（不再有「待发布」）；还没上架的套餐只在 `publish: true` 时发布并上架。新购用新版本；订阅老用户默认下个周期切换（subscription 的周期滚动做）。`update_existing: true`（只收订阅套餐，一次性回 422 `fields.update_existing`；没上架回 422「套餐还没上架，没有老用户可同步」）经注入的 `SubscriptionSync`（subscription 的 `SyncPlanVersion`，加入本事务）把在用订阅当场切到当前版本：设备、限速跟版本，流量主行上限按新版本（订阅自己的流量覆盖优先），已用量与本期送的量保留；审计 `plan.sync_subscribers`。已知限制：原来不限流量、没有主行的订阅切到限量版本时不补建配额行。一次性老用户不受影响。发布要求至少一档在售价；只有首个版本（套餐还没有当前版本）才经 node 的 `PublishGate.CheckPublishable(planID)` 确认线路里有可服务节点，已上架套餐发新版本只改用量、不过这道检查（2026-11-16 用户定；改线路仍过检查，守卫 `TestPublishVersionGateOnlyForFirstVersion`）。首个版本发布即上架（draft → active）。
- 价格只追加：改价 = 归档旧价、建新价（`UpdatePrices`，先归档再插，唯一索引保证同档只有一个在售）；在售套餐至少保留一档。价格行不可删（守卫 `catalog_guard_price`）。
- 流量加油包（2026-11-08，迁移 00119）挂在订阅套餐上：表 `plan_boosts`（`plan_id`、`traffic_bytes`、`price`，同套餐流量不重复，至多 6 档，流量 1 GiB–10 TiB，价格 > 0），随详情一次保存整体替换（套餐 `row_version` 乐观锁，审计 `plan.boosts_update`），空数组 = 全部关掉；一次性套餐不能配（422 `fields.boosts`）。档位由 `plansWithGroups` 批量挂到 `Plan.Boosts`（按流量从小到大），订单模块经 `PlansByIDs` 读。订单行快照流量与金额，所以档位随时可改、不随版本冻结。
- 流量重置挂在套餐上：`plans.reset_price`（空 = 不卖，> 0）与 `reset_limit`（空 = 不限，1–1000；订阅按每周期（`traffic_reset=month` 的套餐按每月）、一次性按有效期内，计数在 subscription）。订单行快照了金额，所以直接可改、不随版本冻结。
- 线路按套餐绑定（`plan_node_pools(plan_id, pool_id)`），**改动立即生效**：绑池前由 node 的 `PoolGuard.LockAssignablePools` 在同一事务内按 id 升序锁池（存在且未停用），改完调 `PoolGuard.MarkUsersChanged` 由 node 在提交后推进名单纪元。节点下发与名单经 `PlanPools(planIDs)` 取线路（订阅按版本找到套餐）。`PoolUsage` 按套餐统计：`Plans` / `PlanNames` 算全部套餐（草稿与在售，挡删池、后台权限组列表「被 N 个套餐使用」都用它），`Bindings` 含全部绑定（带套餐全部版本 id，供 node 判断有没有人在用）。套餐没有归档（用户 2026-11-05 定，迁移 00113；不显示、不卖、不续费由 `visibility`、`allow_new_purchase`、`allow_renewal` 三个开关控制，对齐 Xboard 的 show / sell / renew；状态只有 draft / active，库里 CHECK 只留这两个；`ArchivePlan`、`PlanArchived`、`PlanStatuses`、`ReleaseArchived*` 已删）：套餐绑着的池、可见的用户组都算引用，挡删池、删组，要先在套餐里解除。`GroupRefCounts` 算全部套餐的可见名单。改绑的写接口只有 catalog 的 `PUT /plans/:id`（详情一次保存）；node 只注册绑池选择器 `GET /plans/:id/pools`。order 结算与发起付款查订单行套餐是否归档用 `PlanStatuses(ids)`（一条 SQL 只取 id 与 status）。
- 删除套餐（用户 2026-11-28 要求，迁移 00175）：`DELETE /v1/plans/:id`（幂等 scope `catalog_plan_delete`，审计 `plan.delete` 记删前的 code / name / kind / row_version），service `DeletePlan` 在事务里锁套餐行后调库函数 `purge_plan(uuid)`（SECURITY DEFINER，已登记 `configure-app-role.sql` 白名单）。只有从没用过的能删：函数按 pg_constraint 把子表（版本、价格、额度、权益、绑池、可见组、加油包档位）以外所有指向套餐 / 版本 / 价格的外键逐条核对，有一行引用就拒（PL001 → 409 `ErrPlanInUse`），新加引用表自动纳入；注册试用套餐（`signup.trial_plan_id`，无外键）单独拒（PL002 → 409 `ErrPlanIsTrial`）。物理删除、不可恢复；用过的套餐仍只能停售并隐藏。守卫 `plan_delete_pg_test.go`（含另建引用表的红绿用例）。
- 下单快照（`Offer` / `PlanOffers` / `ListOffers`）：
  - `UseNew`：在售、可见、接受新购；`UseStack`：在售、接受新购、必须是一次性套餐，**不看可见性**（与续费同理：叠加的人已持有这份，套餐隐藏只挡新人；门户卡片的 `Stackable` 也不看可见性，两边口径一致。2026-11-09 用户定，之前隐藏套餐的持有人点「叠加」报价 404）；`UseChange`：在售、可见、允许变更（可跨类型）；`UseRenewal`：只许订阅套餐（一次性回 `ErrChangeNotAllowed`），关了续费回 `ErrRenewalNotAllowed`。后台开单（Manual）跳过可见性。
  - 没有上架时间窗、价格时间窗、用户组专属价、库存、限购、卖点。排序是手动的：`plans.sort_order`（迁移 00125，整表 10、20、30…），后台列表按它升序，门户目录与换套餐目标是推荐在前、再按它；后台 `PUT /v1/plans/order` 一次提交全部套餐 id 的新顺序（必须恰好是现有全部套餐，对不上 409），整表重写并写 `plan.order` 审计，不动 row_version；新建套餐排在最后。
- 已发布版本及其权益、配额冻结不可变（触发器兜底，撞上转 `ErrSnapshotFrozen`）。
- 改线路（`SetPlanPools`）：只对新加的池检查存在、未停用，原来就绑着、后来停用的池照样保留；已发布过的套餐（`current_version_id` 非空）改完在同一事务里过 `PublishGate.CheckPublishable`，不能一步改成没有可服务节点（审查 1016-A1）。
- 审计对象可读名：`service/audit_labels.go` 的 `PlanLabels`（plan → 套餐名）与 `PlanVersionLabels`（plan_version → 「套餐名 · v版本号」，版本号是 `plan_versions.version`），各一条 SQL（`repo/audit_labels.go`），在 `wire.go` 经 audit 的 `UseResourceLabeler` 登记；查不到的 id 不放进返回值。守卫 `service/audit_labels_pg_test.go` 的 `TestAuditLabelsPG`。

## 批 3 套餐名额度巡检
- `CheckPlanNameTraffic` 只报警，读取已发布套餐当前版本的 traffic.bytes。名字中恰好一个去重后的数字+G/T 与额度对比；不限量也算不符。单位推断可能误报（如 4G），不能当作改产品数据的依据；报告/运维手册须说明。

## 独立节点商品（2026-11-12 从 node 迁来，表 `node_products`、`node_product_prices` 属 catalog）
- 一个商品 = 一个节点（V-84 二期，迁移 00108；`plan_id` 可空：2026-11-21 起新建可不挂套餐，买家有任意生效套餐即可买〔一次性也算，2026-12-02〕，挂了套餐的仍要正好有那个套餐）。每月流量 `traffic_bytes`（00183，用户 2026-12-02 定）：不传或 null 按 `DefaultNodeTraffic` 100G，0 = 不限（NULL），其余 1G–100T（`nodeTrafficValue`，422 键 `traffic_bytes`）；改了只影响之后的新购与续费。代码：`service/node_products.go`（上架、改、下架）、`service/node_product_reads.go`（视图与给别的模块的读）、`repo/node_products.go`、`handler/node_products.go`。接口路径 `/v1/node-products`、JSON、幂等作用域 `node_product_create|update|archive`、审计代号 `node.product_*`（资源类型 `node_product`）都沿用迁移前的，已落库、前端在用，不改。
- 价格只许月 / 季 / 半年 / 年 / 2 年 / 3 年六档，只追加：改价 = 归档旧档再新建（`replaceNodePrices`），订单行指向下单时那一档。商品自身 `row_version` 管编辑冲突；套餐归属创建后不可改；只能挂订阅套餐（一次性 422 `plan_id`）。active 唯一键分 `(plan_id,node_id)` 与旧商品 `plan_id IS NULL` 的 `node_id`，旧商品不迁、不停卖。
- 节点事实属 node：不连 nodes 表，经端口 `SaleNodes`（`UseSaleNodes`，node 实现，在 `MissingPorts` 里）批量取展示名、退役或删除、售卖开关；上架时 `LockSaleNode` 锁节点行核对没退役、开了 `allow_standalone_sale`。`NodeLive` = 节点没退役没删除，且（旧商品，或节点开着独立售卖）——与迁移前连表的 SQL 同口径（`nodeLive`）。
- 给 order：`ListNodeProducts`、`NodeProduct`（门户列表、报价）、`NodeProductOffer`（按价格档取，商品下架 / 价格归档 / 节点不能卖回 409 `fields.reason = price_gone`，`lock` 时锁商品行）、`NodeProductArchived`（付款时判，不存在当下架）。买家资格（只认生效的订阅套餐、挂了套餐的要正好是那个）、持有情况与新购 / 续费开关在 order 的 `node_shop.go`。给 subscription：`NodeBindPlans`（节点挂过的商品所属套餐，含已下架；没有商品或有旧商品时 open = 不限）。
- 守卫：order 的 `TestNodeOrderLifecyclePG`、`TestNodeShopNeedsTimedPlanPG`，subscription 的 `TestNodeGrantBindPG`，`handler/node_products_test.go`。
