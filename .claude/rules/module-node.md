---
paths:
  - "panel/internal/module/node/**"
---

# 节点模块：编排、下发与会话

> 部分小节已拆到 `module-node-ipintel.md`（按路径单独加载）。
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 通道、多实例接入、会话、心跳、诊断 → `module-node-session.md`（`channel/`、`grpc/`、`wire/`、`service/session*`、`instance*`、`capabilities*`、`repo/beat*`）
> - 节点与服务器的增改：同机端口、绑定、服务状态、SS2022 密钥 → `module-node-inventory.md`（`service/nodes*`、`node_ports*`、`node_status*`、`servers*`、`ss2022*`）
> - 节点补齐 Xboard（标签、流量上限、时段倍率、中转、ECH、批量修改）与订阅伪装域名 → `module-node-xb.md`（`service/node_xb_fields*`、`traffic_*`、`relays*`、`ech*`、`nodes_batch*`、`covers*`）
> - 保留期、分级压缩、订阅流量历史 → `module-node-retention.md`（`service/retention*`、`compact*`、`repo/metrics*`、`task/`）
> - 节点端只换分流不重建入站 → `module-node-pdnd-routing.md`（`pdnd/node/config_*`）

- 独立节点商品（`node_products`、`node_product_prices`）属 catalog（见 `module-catalog.md`「独立节点商品」；门户商品列表、买家资格与取价在 order）。node 只剩两件事：`nodes.allow_standalone_sale`（独立售卖开关，默认 false）；实现 catalog 的 `SaleNodes`（`SaleNodeFacts`、`LockSaleNode`：上架时锁节点行，与改开关、退役互斥）。node 不读 catalog 的表。
- 独立节点授权（`node_grants`）属 subscription（见 `module-subscription.md`「独立节点授权」）。node 的线路（`withGrantedNodes`）与名单（`withGrantedUsers`）经端口 `NodeGrants`（subscription 实现，在 `MissingPorts` 里）读有效授权；只有授权绑的那一份有这个节点；没装配时当没有授权（只少并上，不多放行）；节点不在任何池时授权也进名单。授权并进订阅线路时排在套餐线路**前面**，套餐线路里与授权同一条的不重复。node 实现 subscription 的 `GrantNodes`（`GrantNodeNames` 含已删除的节点、`GrantNode` 只认没删除的、`MarkUsersChanged`、`BumpUsersEpoch`）。守卫 `TestGrantDeliveryPG`。

## 通道与装配、服务器多实例接入
- 细则在 `module-node-session.md`。跨文件要守的：业务都在传输无关的 `wire/`，传输层只做握手、取证书、帧与错误翻译；节点日志的 `server_id` 只由鉴权挂上，不要再 `With` 一次；会话状态在进程内，按单 `serve` 实例设计；往心跳里加东西要加进 `repo.RecordBeat` 那一条语句，不要另发一条；流量仍按服务器记，节点列表、详情、下发判断读服务器合并的那份。
- 三协议能力门（2026-11-15，`service/proto_gate.go`）：hy3/fless/fraw 要服务器全部在线实例报 `proto_*_v1`（`featureSupported`，hy2_hop 也改用它）。新建（绑服务器时）、绑定 / 改绑、PATCH 换协议回 422 `node_type`（`checkProtoServable`），上线与批量启用 409；`serverConfigsWithSkips` 把不支持服务器上的这类节点记为跳过（原因 `nodeProtoUnsupportedMsg`），订阅线路 `loadDeliverableNodes` 同样剔掉。fraw `mode=media` 另要 `fraw_media_v1`（`nodeFeatures` 按配置 JSON 的 mode 算所需能力，下发、订阅、上线都用它）；PATCH 只在多要能力时过门（`needsNewFeatures`：换协议或改成 media），免得服务器暂时离线时无关字段都改不了。实例集合的门禁能力签名 `sessionsGatedFeatures` 翻转时 `markDirty(false, true)` 重算。非对称 Fless 的 scope 在配置文档与线路各由 `applyFlessScope` 写。守卫 `proto_gate_test.go`、`proto_gate_pg_test.go`（撤掉 PATCH 换协议检查即红；PATCH 改回只比协议名时 `TestFrawMediaGateSavePaths` 即红，均 11-15 验证）。

## 下发纪元（Redis）
- 会影响名单的写：事务里 `MarkUsersChanged`；会影响节点配置文档的写：`MarkConfigChanged`（`service/epoch.go`）。提交后 `INCR node:users_epoch` / `node:config_epoch` 并 `PUBLISH node:changed`；丢通知时 `EpochPoll`（缺省 5s）与 `FullResync`（缺省 15s）兜底（`service/session.go`）。
- 订阅侧影响名单的事实经 `SubscriptionsChanged` 直接 bump，不经过 `MarkUsersChanged` 登记（`epoch.go`）。
- 改协议/端口/路由/退役等具体入口以代码里是否调 `MarkConfigChanged` / `MarkUsersChanged` 为准；`PatchNode`（事务内主体是 `patchNodeTx`，批量修改复用它）只在 `protocolChanged` 时推配置纪元、换池推名单纪元、超限标记变了两个都推，每次都 `MarkLinesChanged`（`service/nodes.go`）。
- 只影响订阅线路、不影响节点端配置与名单的写（中转、标签、倍率）用 `MarkLinesChanged`：提交后只清本进程的线路缓存，不推纪元（`epoch.go`）。

## 名单与线路资格
- 名单 `Rosters`、订阅线路 `node_source.go` 共用 `poolAdmits`（`service/delivery.go`）；池限组时空名单 = 不限，默认组用户进不了限组池。
- 后台节点列表 `state=cert` 与仪表盘 `CertAttentionNodes` 共用 `repo.CertAttentionBaseCond` / `CertFailingCond` / `CertExpiringCond`（`repo/report_reads.go`，两个占位符依次是 IP 证书、域名证书的门槛，service 按 `CertExpiringIP` / `CertExpiringDomain` 算好传入）；别在别处另写一份证书门槛。
- 后台节点列表 `QueryNodes` 一页固定 11 条 SQL（11-18 配置文档读入口链式成员加 1 条），与行数无关；守卫 `service/node_list_stmt_pg_test.go`。加列先看能不能并进已有的批量读。
- 「节点自己能不能下发」只有 `repo.DeliverableNodeCond`；「服务器上该跑哪些节点」只有 `repo.ServedOnServerCond`（`repo/repo.go`）。订阅拉取、后台列表「是否下发」都引用前者，不另写 SQL 变体。
- 心跳超时不写进 `DeliverableNodeCond`；从没心跳过的服务器不满足条件。运行异常只降级：`repo.NodeDegradedCond`，`preferFresh` 先摘降级节点，全是降级时仍下发（`repo/delivery.go`、`service/delivery.go` 的 `HeartbeatFreshWindow`）。
- 名单版本 `rosterVersion` 前缀 `u1-`（`service/delivery.go`）；同池节点共用一份 `Users` 切片，不要改切片。
- 账号须 `identity` 的 `ActiveUserGroups`（封禁即断）；可服务订阅来自 `subscription.ServingSubscriptions`。
- 订阅上的限速覆盖（2026-11-11，subscription 迁移 00135）：`ServingSubscription.ThrottleOverride` 非空时 `poolRosters` 用它压过版本的限速（0 = 不限速）；管理员订阅照旧不套限速。守卫 `TestRosterThrottleOverridePG`。
- 管理员订阅拿全部在线节点：`ServingSubscription.Admin` 为真时 `poolRosters` 把它放进每一个池（不看套餐绑池、池的用户组限定，限速不套用套餐版本、设备数只认订阅上的覆盖），线路侧 `NodeQuery.Admin` 取全部池里满足 `DeliverableNodeCond` 的节点；账号仍要 active、订阅仍要生效且未到期，只有「流量用尽移出名单」对管理员豁免。管理员身份归 auth，node 不碰 auth。守卫 `service/admin_delivery_pg_test.go`。

## 订阅线路缓存
- `DeliverableNodes` 的结果按（套餐版本, 用户组）在进程内缓存 5 秒（`service/delivery_cache.go`，出错不缓存）。订阅 id、用户 id 不进键，现算也不能依赖它们；要加新输入就得同时改键。管理员那份全节点线路单独一个键 `adminDeliveryKey`；缺了它管理员的全节点列表会被缓存给同版本的普通用户（`TestAdminDeliveryCacheDoesNotLeakPG` 守着）。
- 失效：本进程推进下发纪元时整份清空；别的变化最多晚 5 秒进订阅。不是安全边界：能不能连看节点名单（纪元推送），订阅与账号资格由拉取路径每次现查。
- 返回的切片与 `render.Node.Config` 被所有命中者共享：调用方只读不改；不要在事务里调（事务内的读会经缓存给到别人）。测分层、过滤逻辑用不经缓存的 `loadDeliverableNodes` / `deliverableFromRows`（`service/node_source.go`）。

## 生效路由与配置文档
- 合并只有 `mergeRouting`（`service/routing.go`）：层序节点私有 → 各路由组（`sort_order, id`）→ 全局；规则按层拼接，出站从低到高同 tag 覆盖且保留首次位置。读层用 `nodeRoutingLayers`（`service/routing_layers.go`）。下发配置用 `ServerConfigs`（`service/config_docs.go`），不要另写合并。
- 内置出站 `direct` / `block` 保存时经 `canonicalRouteTag` 规范成小写；自定义 tag 大小写敏感。
- 写路由用 `refuseNewDangling`：只拒本次新造成的悬空引用（`service/routing_write.go`）。
- 单个节点的文档生成失败只跳过该节点，同批其余服务器与节点照发；不要改回整批失败。ERROR 只在下发路径记（`ServerConfigs`）；只读路径（节点列表、`ConfigLaggingCount`）调 `serverConfigsWithSkips` 不记日志：列表把这些节点显示为 failed，落后计数算上它们。
- 链式组路由按落地选（迁移 00181，2026-12-01 用户定「给什么地区就用什么解锁出口，不在地区的默认不开路由」）：路由组在 `chain_members.route_group_id`（删路由组置空），组上只留总开关 `route_enabled`（从关到开要至少一个落地选了路由组）。`applyChainRouteGroups`（`service/chain_config.go`）按成员编号首次出现的顺序逐个注入，各路由组规则的 chain_code 只含选了它的落地；出站前缀第一个注入成功的 `cr-`，之后 `cr2-`、`cr3-`（`chainRoutePrefix`）；某个路由组出错或过不了能力门只跳过它，原因并进组的 `route_note`。各落地可关掉所选路由组里的个别规则（迁移 00182 `chain_members.route_rules_off`，用户定「组内规则可勾选」）：规则键只有 `RouteRuleKey`（出站名 + 规范化 matcher 的 sha256 前 16 位，路由组整体重存不变），路由组 GET 每条规则带只读 `key`；成员 PATCH 的键须属所选组当前启用规则（`normalizeRulesOff`，否则 422），换组清空；注入时每条规则只带没关它的落地，全关的规则不注入，一条不剩的路由组整个不注入。守卫 `TestChainRouteGroupPG`。
- 链式组路由的解锁出口兜底（`service/route_exit_health.go`、`route_exit_probe.go`，2026-12-01 用户定「按出口切」）：任务 `node:route_exit_probe` 每分钟经 shadowsocks 出口取 generate_204（只连公网），连续 3 次失败判故障、2 次成功恢复，状态在 Redis `node:route_exit_health`（读不到当全部正常），翻转时推配置纪元；`chainRouteSections` 跳过故障出口及指向它的规则、出站组剔除故障成员。非 shadowsocks 出口不探测。守卫 `route_exit_health_test.go`、`TestRouteExitFallbackPG`。
- 2022 节点的 iPSK 不存库，派生只有 `service/ss2022.go` 的 `applySS2022ServerPSK`；配置文档与订阅线路都在 `protocol.KernelConfig` 之后调它（细则见 `module-node-inventory.md`）。

## 节点的增改、端口、绑定、服务状态
- 细则在 `module-node-inventory.md` 与 `module-node-xb.md`。跨文件要守的：只有 `serving_status` 四态，边表在 `nodeServingTransitions`；超限只写 `traffic_exceeded_at`、不改 `serving_status`，改上限不要只改上限不改标记；退役节点没有运行状态（写路径清四列、心跳跳过退役节点，两处缺一不可）；锁序 节点行 → 服务器行；绑定、改绑、解绑都经 `repo.SetNodeServer`；中转继承父节点的 Config，被缓存共享，只能浅拷贝后改。

## 节点补齐 Xboard（迁移 00045）
- 标签、每周期流量上限与清零、时段倍率、中转、只出中转线、ECH、批量修改的细则在 `module-node-xb.md`。标签只在后台用，订阅线路不取标签；订阅线路的中转与 ECH 都在 `repo.DeliveryNodes` 那一条 SQL 里取，不加往返。

## 流量上报
- 留档、扣量、小时汇总与在线来源都属 usage 模块（`module-usage.md`），node 只编排：入口 `IngestTraffic` 事务外 `usagesvc.PrepareTraffic`，事务里读节点倍率 → `usage.RecordTraffic` → `repo.AddNodeUsage`。`report_id` 必填，`UNIQUE(server_id, report_id)` 去重；同 id 不同摘要不入账并回 `usagesvc.ErrTrafficReportConflict`（仍 ack，防死循环）。
- 入口链式成员用量（2026-11-19，`service/chain_usage.go`）：落地链路节点的服务账号条目（uid ≤ 0，usage 里算不合规只留档）经 `PreparedTraffic.ServiceBytes` 取出，按 `chain_members.link_node_id` 找到组与编号，同事务累加进 `chain_member_usage_hourly`；没有 uid ≤ 0 条目的上报不多读库，有则多 1 条查链路节点的 SQL。不扣量、不改节点用量。守卫 `chain_usage_pg_test.go`、`ingest_stmt_pg_test.go`。
- 只扣当前名单成员（`RosterMembership`，实现 `usagesvc.Membership`）；名单外与不合规条目留档、计 `Invalid`/`Unlisted`，不拒整份。遇 `40P01`/`40001` 整笔重试最多 `trafficRetryAttempts`（3）次。
- 在线 `IngestOnline` 只按服务器、名单过滤后交 `usage.RecordOnline`，再把留下的条目的地址经 `Defense` 端口交给 security 记认证来源；在线与流量、设备计数等读都经 `Usage` 端口（`UseUsage`，进 `MissingPorts`），窗口由 node 按设备策略算好传过去。

## 设备窗口与 strict 名单
- 改设备策略（`SetDevicePolicy`）只在 settings 报告值真的变了时 `MarkUsersChanged`；在线设备总览 `OnlineDevices` 只统计 active 订阅。
- 在线统计窗口只读 `settings` 的 `DevicePolicy` / `ValidDeviceWindow`（`service/devices.go`）；strict 超限集合只由任务 `RecheckStrictDevices` 写 Redis `node:devices_strict_set`，`poolRosters` 只读，不在会话里按在线表现算。

## 在线升级、节点 CA、节点端发布包
- 属 fleet（`node_ca`、`server_upgrades`、`/pdnd/…` 与 `POST /v1/servers/upgrade`），规则见 `module-fleet.md`。node 实现 fleet 的 `Servers` 端口（`service/fleet_port.go`），经 `Fleet` 端口（`UseFleet`，在 `MissingPorts` 里）调升级视图、回报、Hello 对账与超时巡检；任务 `node:upgrade_watch` 仍在 `task/task.go`。

## 保留期、分级压缩
- 细则在 `module-node-retention.md`。保留期不变，越旧压得越狠；清空 `entries` 的流量留档行不提前删（防重放扣费的去重记录，缩短去重期要用户定）。

## 删权限组
- `DeletePool`（`service/pools.go`）：锁池行 → 没有未删节点 → catalog `PoolUsage` 的 `Plans`为 0（套餐没有归档，有套餐绑着就删不了，先在套餐的线路里去掉）→ 删池；不推纪元（能删的池已没有在役节点）。node 只经 `Catalog` 端口调，不碰 `plan_node_pools`。

## 发布检查的提示
- `CheckPublishable`（`service/plan_pools.go`）三种拒绝分开写：没绑池 `poolNoteUnbound`、绑的池都停用 `poolNoteAllDisabled`、池里没有可服务节点；后台据此排查（用户 2026-10-14 定）。门户侧不暴露原因。池状态只管能不能再绑，不影响已有绑定的下发。

## 节点防御（2026-11-12 批 4.5b 起在 security）
- `node_defense_*` 13 张表与规则、豁免、策略、分组设置、总览、画像、告警、灰名单、决策、规则包编译签发、5 个定时任务都在 security，规则见 `module-security.md`。node 留：会话层的协商与下发（`FeatureDefenseV1`、`session_defense.go` 的 `DefenseBackend` / `DefenseSettingsBackend` / `DefenseSettingsForBackend` / `DefenseRulesBackend`，由 `*Service` 转给 security）、IP 情报与前缀名单的拉取、灰名单公开名单的拉取（`UseGreyLists`）。
- 两个端口在 `service/defense_port.go`：node 定义 `Defense`（`UseDefense`，进 `MissingPorts`）由 security 实现；node 的 `*Service` 实现 security 的 `DefenseNodes`。守卫 `defense_port_pg_test.go`、`defense_stmt_pg_test.go`（各路径 SQL 条数）。

## 订阅伪装域名（`node_cover_hosts`）
- 表属 node 模块，细则在 `module-node-xb.md`。读口 `Service.CoverHosts` 给 subscription 的 `NodeSource`，不经线路缓存、也不推纪元。

> 历史理由、实现细节与被精简条目的完整原文在 `docs/rules-history/module-node.md`（不自动加载，需要背景时再读）。
