---
paths:
  - "panel/internal/module/node/**"
---

# 节点模块：编排、下发与会话

- 独立节点商品（`node_products`、`node_product_prices`）2026-11-12 迁到 catalog（表、后台上架改价下架、`node.product_*` 审计都在那边，见 `module-catalog.md`「独立节点商品」；门户商品列表、买家资格与取价在 order）。node 只剩两件事：`nodes.allow_standalone_sale`（独立售卖开关，默认 false，迁移 00114）；给 catalog 提供节点事实（实现它的 `SaleNodes`，`service/sale_nodes.go`）：`SaleNodeFacts`（一条 SQL，展示名、是否退役或删除、售卖开关，含已删除的节点，`repo.SaleNodeFacts`）、`LockSaleNode`（上架时锁节点行，与改开关、退役互斥）。node 不读 catalog 的表。
- 独立节点授权（`node_grants`）2026-11-12 迁到 subscription（表、授权的增改收回、门户「我的独立节点」与改放、购买履约、到期任务都在那边，见 `module-subscription.md`「独立节点授权」）。node 这边只剩：
  - 线路（`withGrantedNodes` 按 `q.SubscriptionID`）与名单（`Rosters` → `withGrantedUsers` 按订阅 id）经端口 `NodeGrants`（`UseNodeGrants`，subscription 实现，在 `MissingPorts` 里）读有效授权；只有授权绑的那一份有这个节点。没装配时当没有授权（只少并上，不多放行；`service/grant_nodes.go`）。节点不在任何池时授权也进名单（`poolRosters` 的 `withEntries`）。守卫 `TestGrantDeliveryPG`（名单不并授权会变红，2026-11-12 验证过）。
  - 给 subscription 提供节点事实（实现它的 `GrantNodes`）：`GrantNodeNames`（含已删除的节点，`repo.NodeDisplayNames`）、`GrantNode`（只认没删除的）、`MarkUsersChanged`、`BumpUsersEpoch`。

## 通道与装配
- 三协议能力门（2026-11-15，`service/proto_gate.go`）：hy3/fless/fraw 要服务器全部在线实例报 `proto_*_v1`（`featureSupported`，hy2_hop 也改用它）。新建（绑服务器时）、绑定 / 改绑、PATCH 换协议回 422 `node_type`（`checkProtoServable`），上线与批量启用 409；`serverConfigsWithSkips` 把不支持服务器上的这类节点记为跳过（原因 `nodeProtoUnsupportedMsg`），订阅线路 `loadDeliverableNodes` 同样剔掉。fraw `mode=media` 另要 `fraw_media_v1`（`nodeFeatures` 按配置 JSON 的 mode 算所需能力，下发、订阅、上线都用它）；PATCH 只在多要能力时过门（`needsNewFeatures`：换协议或改成 media），免得服务器暂时离线时无关字段都改不了。实例集合的门禁能力签名 `sessionsGatedFeatures` 翻转时 `markDirty(false, true)` 重算。非对称 Fless 的 scope 在配置文档与线路各由 `applyFlessScope` 写。守卫 `proto_gate_test.go`、`proto_gate_pg_test.go`（撤掉 PATCH 换协议检查即红；PATCH 改回只比协议名时 `TestFrawMediaGateSavePaths` 即红，均 11-15 验证）。
- Hysteria2 跳跃能力 `hy2_hop` 要求服务器所有在线实例均声明；混合新旧实例时禁止保存跳跃配置。共同文档路径 `serverConfigsWithSkips` 在能力不足时去掉 `hop_ports` / `hop_interval` 并重算摘要，配置下发、服务器落后计数与实例汇总共用该期望，存储配置不变。实例登记、替换或退出导致能力集合翻转时，经现有 `markDirty(false, true)` 安排重算，不依赖 Redis 纪元变化；守卫 `session_hy2_hop_test.go`、`hy2_hop_config_pg_test.go`。
- 签安装令牌（`IssueBootstrapToken`）带幂等认领时在业务事务里 `CompleteUnreplayable(201)`：响应含令牌明文，不许落进幂等表；端口经 `UseIdempotency` 装配，没装配时带认领的签发失败关闭。
- 节点通道三条传输互备（2026-11-09）：gRPC（`grpc/`，:9443）、WebSocket 与 HTTPS 长轮询（`channel/`，`grpc.node.channel_addr` 缺省 :9444，同一监听按路径分）。业务都在传输无关的 `wire/`（`Driver.Run` 收 Hello → `Sessions.OpenInstanceVerified` → 收发循环；`Enroll`；`CertSource` / `ServerTLS` / `AuthorizeTLS`），传输层只做握手、取证书、帧（`nodeapi/framing`：1 字节种类 + 4 字节长度 + protobuf，结束一帧状态码，码表 `wire.Code`）与错误翻译（gRPC status / HTTP 状态 + 状态帧）。WebSocket 会话在帧内再跑一层 TLS 1.3 + 客户端证书（内层 mTLS），外层可由 CDN 终结；HTTPS 长轮询直连外层 mTLS（open / send / recv / close，头 `X-Pandora-Session`，闲置 60 秒按断开）。Hello.transport 记进 `service.Hello.Transport`（`TransportGRPC` 等），会话层存在 `Session.transport`，`SessionControl.Transports(serverID)` 给后台（服务器 DTO `transport`、机器列表每台的 `transport`）。`Hello.configured_transports` 只报节点已配置的通道种类（含 gRPC、不含地址），经 `SessionControl.TransportFacts` 给服务器 `configured_transports` 与机器同名 DTO；这是当前在途会话事实，离线为空，不持久化历史猜测。备用「已配置」不等于已验收；当前 `transport=websocket/https` 才说明备用通道真实接管过一次。传输优先序存在 settings `node.transport_order`（`UseTransportPolicy` 端口，建流时读一次放进 `Welcome.TransportOrder` → proto `Welcome.transport_policy`），改了下一次建流生效。安装命令末尾 `--channel 'ws=<host:9444>,https=<host:9444>'`（`InstallTarget.ChannelPort`）。实现见 `panel/internal/module/node/{wire,grpc,channel}/`；业务在 `service/session*.go`、`session_store.go`、`session_inbound.go`。不再有 UniProxy HTTP、Ed25519 签名心跳、节点 SSE。
- 会话管理器在启动时装配：`NewSessions` → `UseSessions`；`serve` 里 `go m.Run(ctx)`，gRPC `GracefulStop` 前先 `Sessions.Shutdown`（`service/session.go` 文件头注释）。
- 节点日志的 `server_id` 只由鉴权（`wire.AuthorizeTLS`，gRPC 拦截器与 channel 的握手都调它）挂到流 ctx 的 logger 上；`wire.WithStreamLogger` 只管 req_id，会话层只加 `session_id`，不要再 `With` 一次 server_id。

## 服务器多实例接入（V2bX 式，2026-11-07，迁移 00116）
- 一个服务器可有多台真实机器（实例）用同一份配置同时接入；面板只认「这台服务器下有 N 台」。用几台由 DNS 决定，转发目标在转发面板设，Pandora 不做 DNS、转发与负载均衡算法。
- 表 `server_instances`（主实例 id 等于服务器 id，存量与重新接入的那台；加进来的机器各有新 uuid）；`server_identities.instance_id`，active / pending 唯一索引按（server_id, instance_id）；`bootstrap_tokens.join_instance` 为真是「加机器」令牌（`IssueBootstrapToken(ctx, serverID, ttl, join)`，接口体 `join: true`）：接入后新建实例、不动已有身份；为假仍是重新接入，只取代**主实例**的旧身份（`SupersedeIdentity` 带实例号）。续期沿用同一实例（按持有的证书序列号找实例），转正只取代这台实例的旧证书。
- 会话登记表按实例（`Sessions` 的 `sessionsOf`、`primary`）：同一实例的新流踢旧流，不同实例并存；纪元推送与防御下发给该服务器全部实例；在线升级、按服务器的 `Tombstone` 仍对应主实例 / 全部实例（吊销服务器身份全部断开，`TombstoneInstance` 只断一台）。实例号经 ctx（`withInstance`）传，`SessionBackend` 签名不变；鉴权拦截器用 `AuthorizeInstance` 取实例号。
- 后台：`GET /v1/servers/:id/instances` 列机器（在线按最近心跳 `NodeStaleAfter`）、`POST /v1/servers/:id/instances/:instance_id/revoke` 单台吊销（重认证，审计 `server.instance.revoke`，只作废这台并只断它的流；没有有效身份 409）。
- 审查后补（11-07）：`RecordHello` 里服务器行的版本、摘要与在线升级对账只认主实例（实例号等于服务器 id 或 ctx 里没有实例），加进来的机器只写自己的实例行与心跳；重新接入（非 join）只取代主实例，怀疑泄露要逐台吊销，前端「机器」段的说明已写明。已知遗留：防御状态一行按服务器、两台交替上报可能让告警重发；库里没有「身份的实例属于同一服务器」的复合外键；实例数无上限。
- **每台机器自己的节点状态**（2026-11-10，迁移 00131 `server_instance_nodes`，主键（实例, 节点），两个外键都 CASCADE）：带实例号的心跳（`RecordHeartbeat`）与配置回执（`RecordConfigAck`）在写服务器合并的那份之前，先写这台机器自己那行（心跳的那份在 `repo.RecordBeat` 的 `inst_nodes` 一段：只取这台服务器名下的节点，状态与原因没变不写；`MarkInstanceConfigApplied` / `MarkInstanceConfigFailed`，口径同服务器级）。`repo.SetNodeServer`（绑定、改绑、解绑）同一处删掉这个节点的全部实例行（上一台报的不算数）。后台机器列表每台带 `nodes`（`InstanceNodeSummary`：期望 = 下发文档里的节点 + 生成失败被跳过的，期望摘要与 `ConfigLaggingCount` 同一来源 `serverConfigsWithSkips`；装不上只数失败的正是期望那一版的；纯函数 `summarizeInstanceNodes`）。守卫：`instance_nodes_test.go`、`instance_nodes_pg_test.go`（删掉解绑清理会变红，2026-11-10 验证过）。
- **每台机器的可选能力说明**（2026-11-13 批 5.3，`service/capabilities.go`）：机器列表每台在线机器带 `capabilities`（`[{code,label,supported,reason}]`，离线为空数组、不猜）：`nodeCapabilities` 一张表列防御层、在线升级、端口跳跃、名单增量、访问留证，再加 DNS 托管商清单（`dns_providers`，看 `SessionTransportFacts.DNSKnown`，即 Hello 带没带 `dns_providers_v1`）；不支持的写原因与影响，访问留证在面板没开时原因写面板。能力名、中文名与原因只在这张表；协商口径不变（`newSession`）。新增 `panelFeatures` 里的能力要同时登记，守卫 `TestCapabilitiesCoverPanelFeatures`；另有 `TestCapabilitiesOf`、`TestTransportFactsCarryCapabilities`（2026-11-13 四处变异都变红）。
- **刻意没动**：流量仍按服务器记；节点列表、详情、下发判断仍读服务器合并的那份（`nodes` 上的运行状态与回执，多台同时上报时最后写的为准）；指标曲线、实例级告警、按实例升级都是后续批次。守卫：`server_instances_pg_test.go`、`session_instances_test.go`。

## 下发纪元（Redis）
- 会影响名单的写：事务里 `MarkUsersChanged`；会影响节点配置文档的写：`MarkConfigChanged`（`service/epoch.go`）。提交后 `INCR node:users_epoch` / `node:config_epoch` 并 `PUBLISH node:changed`；丢通知时 `EpochPoll`（缺省 5s）与 `FullResync`（缺省 15s）兜底（`service/session.go`）。
- 订阅侧影响名单的事实经 `SubscriptionsChanged` 直接 bump，不经过 `MarkUsersChanged` 登记（`epoch.go`）。
- 改协议/端口/路由/退役等具体入口以代码里是否调 `MarkConfigChanged` / `MarkUsersChanged` 为准；`PatchNode`（事务内主体是 `patchNodeTx`，批量修改复用它）只在 `protocolChanged` 时推配置纪元、换池推名单纪元、超限标记变了两个都推，每次都 `MarkLinesChanged`（`service/nodes.go`）。
- 只影响订阅线路、不影响节点端配置与名单的写（中转、标签、倍率）用 `MarkLinesChanged`：提交后只清本进程的线路缓存，不推纪元（`epoch.go`）。

## 名单与线路资格
- 名单 `Rosters`、订阅线路 `node_source.go` 共用 `poolAdmits`（`service/delivery.go`）；池限组时空名单 = 不限，默认组用户进不了限组池。
- 后台节点列表 `state=cert` 与仪表盘 `CertAttentionNodes` 共用 `repo.CertAttentionBaseCond` / `CertFailingCond` / `CertExpiringCond`（`repo/report_reads.go`，两个占位符依次是 IP 证书、域名证书的门槛，service 按 `CertExpiringIP` / `CertExpiringDomain` 算好传入）；别在别处另写一份证书门槛。
- 后台节点列表 `QueryNodes` 一页固定 10 条 SQL（一页 + 在线、指标、身份、套餐用量等批量读），与行数无关；守卫 `service/node_list_stmt_pg_test.go`（2 台与 6 台服务器条数相同，并钉住条数；逐行查会变红，2026-11-13 批 6.2 验证过）。加列先看能不能并进已有的批量读。
- 「节点自己能不能下发」只有 `repo.DeliverableNodeCond`；「服务器上该跑哪些节点」只有 `repo.ServedOnServerCond`（`repo/repo.go`）。订阅拉取、后台列表「是否下发」都引用前者，不另写 SQL 变体。
- 心跳超时不写进 `DeliverableNodeCond`；从没心跳过的服务器不满足条件。运行异常只降级：`repo.NodeDegradedCond`，`preferFresh` 先摘降级节点，全是降级时仍下发（`repo/delivery.go`、`service/delivery.go` 的 `HeartbeatFreshWindow`）。
- 名单版本 `rosterVersion` 前缀 `u1-`（`service/delivery.go`）；同池节点共用一份 `Users` 切片，不要改切片。
- 账号须 `identity` 的 `ActiveUserGroups`（封禁即断）；可服务订阅来自 `subscription.ServingSubscriptions`。
- 订阅上的限速覆盖（2026-11-11，subscription 迁移 00135）：`ServingSubscription.ThrottleOverride` 非空时 `poolRosters` 用它压过版本的限速（0 = 不限速）；管理员订阅照旧不套限速。守卫 `TestRosterThrottleOverridePG`。
- 管理员订阅拿全部在线节点（2026-10-29，DEV-LEDGER 目标 2）：`ServingSubscription.Admin` 为真时 `poolRosters` 把它放进每一个池（不看套餐绑池、池的用户组限定，限速不套用套餐版本、设备数只认订阅上的覆盖，`adminDeviceLimit`），线路侧 `NodeQuery.Admin` 取全部池里满足 `DeliverableNodeCond` 的节点（`loadAdminDeliverableNodes`，池的用户组限定清空）；账号仍要 active、订阅仍要生效且未到期，只有「流量用尽移出名单」对管理员豁免（SQL 在 subscription 的 `repo.ServingSubscriptions`）。管理员身份归 auth：subscription 经 `AdminDirectory` 端口（`UseAdmins`，auth 的 `AdminIDs` 实现）每次现取，node 不碰 auth；`GrantAdmin`/`RevokeAdmin` 在事务里经 identity 的 `NotifyRosterChanged` 登记提交后推进名单纪元。测试在 `service/admin_delivery_pg_test.go`（名单含所有池、普通用户不变、缓存不串、撤销立即回收）。

## 订阅线路缓存
- `DeliverableNodes` 的结果按（套餐版本, 用户组）在进程内缓存 5 秒（`service/delivery_cache.go`：expirable LRU 1024 个键 + singleflight 合并同键并发未命中，出错不缓存）。订阅 id、用户 id 不进键，现算也不能依赖它们；要加新输入就得同时改键。管理员那份全节点线路单独一个键 `adminDeliveryKey`（所有管理员共用），与「<版本>/<组>」的键不会相撞；缺了它管理员的全节点列表会被缓存给同版本的普通用户（`TestAdminDeliveryCacheDoesNotLeakPG` 守着）。
- 失效：本进程推进下发纪元时（`epoch.go` 的 `bumpErr`）整份清空，后台改了线路下一次拉取就是新的；心跳失联等别的变化最多晚 5 秒进订阅。缓存第一次用到时才建（库的清理 goroutine 停不掉）。不是安全边界：能不能连看节点名单（纪元推送），订阅与账号资格由拉取路径每次现查。
- 返回的切片与 `render.Node.Config` 被所有命中者共享：调用方只读不改；不要在事务里调（事务内的读会经缓存给到别人）。测分层、过滤逻辑用不经缓存的 `loadDeliverableNodes` / `deliverableFromRows`（`service/node_source.go`）。

- 独立节点授权（`node_grants`）并进订阅线路时排在套餐线路**前面**（`withGrantedNodes`，用户 2026-11-11 定：独立节点排最前），套餐线路里与授权同一条的不重复；守卫 `TestGrantDeliveryPG` 里不排序的顺序断言（原 `TestNodeGrantsPG`，改回把授权追加在后面会变红，2026-11-11 验证过）。

## 生效路由与配置文档
- 合并只有 `mergeRouting`（`service/routing.go`）：层序节点私有 → 各路由组（`sort_order, id`）→ 全局；规则按层拼接，出站从低到高同 tag 覆盖且保留首次位置。读层用 `nodeRoutingLayers`（`service/routing_layers.go`）。下发配置用 `ServerConfigs`（`service/config_docs.go`），不要另写合并。
- 内置出站 `direct` / `block` 保存时经 `canonicalRouteTag` 规范成小写；自定义 tag 大小写敏感。
- 写路由用 `refuseNewDangling`：只拒本次新造成的悬空引用（`service/routing_write.go`）。
- 单个节点的文档生成失败只跳过该节点（`assembleServerConfigs` 返回跳过集合），同批其余服务器与节点照发；不要改回整批失败。被跳过的节点不在下发的文档里，节点端会停掉它的入站直到配置修好。ERROR 只在下发路径记（`ServerConfigs`，供配置纪元与建流对齐）；只读路径（节点列表、`ConfigLaggingCount`）调 `serverConfigsWithSkips` 不记日志：列表把这些节点显示为 failed（「面板生成配置失败：…」），落后计数算上它们。

## 节点补齐 Xboard（迁移 00045）
- 标签 `nodes.tags`（jsonb 字符串数组）：规范化只有 `NormalizeNodeTags`（去首尾空白、非空、无控制字符、≤`NodeTagMaxRunes` 字、不分大小写去重留首次、≤`NodeTagsMax` 个，`service/node_xb_fields.go`）；库里 `nodes_tags_shape` 钉数组、≤10 个、元素都是字符串；后台列表 `?tag=` 按 `n.tags @> jsonb_build_array(?)` 精确筛；标签只在后台用（筛选、批量修改），订阅线路（`repo.DeliveryNodes`、`render.Node`）不取标签，门户与订阅文件都不出（用户 2026-10-14 定）；中转没有自己的标签。
- 每周期流量上限：`traffic_used_bytes` 是实际字节（不乘倍率），在 `IngestTraffic` 同一事务由 `repo.AddNodeUsage` 累加（一条语句，CTE 按 id 升序 `FOR NO KEY UPDATE`，PG18 `RETURNING old/new` 判新超限），新超限推配置与名单纪元。超限只写 `traffic_exceeded_at`，不改 `serving_status`；它已并入 `DeliverableNodeCond` 与 `ServedOnServerCond`，库里 `nodes_traffic_exceeded_shape` 钉住它与「有上限且已用 >= 上限」同真同假：改上限的写（`patchNodeTx`）按锁住的行用 `nodeExceededAt` 重算，不要只改上限不改标记。
- 清零：任务 `node:traffic_reset`（每 5 分钟，`task/task.go`）按站点时区 `trafficPeriodStart`（短月取月末）清到期节点；后台手动重置 `ResetNodeTraffic` 要重认证、幂等、审计 `node.traffic_reset`。原来超限的清零后推两个纪元恢复下发。设或改重置日不清零已用（用户 2026-10-14 定）：`patchNodeTx` 在同一事务里把 `traffic_reset_at` 推到 max(原值, 按新重置日算的本周期起点)（`UpdateNodeSpec` 写 `GREATEST`，只推后不前拨），定时任务只在下一个重置日清零；重置日没变不推；批量修改走同一段；超限标记按锁住的行照常重算。例：9-01 上线、10-14 已用 600 GB 时设上限 1 TB、重置日 20 → 600 GB 照算，10-20 清零（`traffic_reset_day_pg_test.go`，含短月）。
- 时段倍率 `traffic_rate_schedule`：站点时区半开区间 `[start, end)`，不跨零点、不重叠、≤`NodeRateScheduleMax` 段（`ParseRateSchedule`）。扣量按面板收到上报的时刻取 `effectiveRate`（proto 的流量上报没有时间戳，收到时刻即窗口结束时刻），没命中用 `traffic_rate`；规则坏了记 Warn 按基础倍率。节点端断线后补报的流量按面板收到补报（重连后）那一刻的倍率计，是已定口径不是缺陷。站点时区只在本份上报（或本次装载的候选节点）里有节点配了时段时才读（`rateScheduleSet`），没配的不多一次读库。订阅与门户显示的倍率是线路装载时刻的生效倍率。
- 中转节点 `node_relays`（Xboard `parent_id` 的等价物）：独立表，只出现在订阅里，紧跟父节点、继承父节点的协议配置、倍率、ECH、池与资格、分层事实，只换名称/地址/端口，可选 SNI / Host 覆盖（`relayRenderNode`，`service/node_source_relay.go`；父节点的 Config 被缓存共享，只能浅拷贝后改）。中转不占端口、不进配置文档与名单、没有状态机；父节点只能是 nodes 里的节点，天然不能挂中转；每个父节点最多 `relaysPerNodeMax`（20）条。REALITY 父节点的中转 SNI 只能填父节点 `server_names` 之一（否则握手必败，新建与修改回 422 `sni`，`relayCheckSNI`）；父节点地址是 IP、开了 TLS 又没配 server_name 时，列表接口的 `sni_hint` 提示给中转填 SNI（`relaySNIHint`，`service/relays_sni.go`）。改父节点的 server_names 不回头校验已有中转。与「自定义出站链式转发」（`node_outbounds`，节点出口再经别的代理）是两回事：那个改节点的出站，这个改用户的入口。订阅线路的中转与 ECH 都在 `repo.DeliveryNodes` 那一条 SQL 里用标量子查询取，不加往返。
- 只出中转线开关 `nodes.relay_only`（2026-11-08，迁移 00117，默认 false）：入口转发在别的面板做，Pandora 只配订阅参数；为真且节点有至少一条启用的中转时，`deliverableFromRows` 不出父节点自己的线（落地地址不进订阅），只出中转线；没有启用的中转时照常出父节点，免得节点整条消失。PATCH `relay_only`（`NodePatch.RelayOnly`，审计 `node.update` 带 `relay_only`），列表与详情响应都带；创建不设置、缺省 false。守卫：`TestDeliverableFromRowsRelayOnly`、`TestDeliverableNodesRelayOnlyPG`（改回无条件出父节点会变红）。
- ECH `node_ech_keys`：密钥由 `protocol.GenerateECHKey` 生成（与 Xboard 同格式），私钥经 Sealer 封存（AAD `node_ech_key:<节点 id>`），审计、日志、错误里不出现私钥。每节点至多一把当前钥；轮换后旧钥再下发 `ECHRetiredKeyGrace`（7 天）供拿着旧订阅的客户端解密；满期只由任务 `node:ech_purge`（每小时）判定，它删行并推配置纪元，读路径（`ECHKeysByNodes`、`GetNodeECH`）不按时间过滤，库里还有的旧钥照常下发与计数（文档最多 `echDocKeysMax` 把），期望文档与节点端手里的才不会错开；停用 `DisableNodeECH` 立即删光。配置文档键 `ech_keys`（当前钥在前、`send_as_retry` 只有当前钥为 true），只在 `protocol.ECHCapable`（按翻译后的内核配置判）时写；订阅只用当前钥。不支持 REALITY 与 QUIC 类协议；开了 ECH 的节点只收 TLS 1.3。
- 批量修改 `BatchEditNodes`（`service/nodes_batch.go`）：白名单字段（池、倍率、标签、服务状态、流量上限与重置日、时段倍率），一个事务，按 id 升序锁全部节点，状态先走 `BatchNodeStatus`，其余逐个走 `patchNodeTx`；任一失败整批回滚，错误带 `node_id`；上限 `NodeBatchEditMax`；接口要重认证与幂等，审计 `node.batch_update`。

## Shadowsocks 2022 服务端身份密钥（共用约定 2026-10-14）
- 每个 2022 节点一把 iPSK，不存库：`HKDF-SHA256(主密钥, info = crypto.InfoSS2022ServerPSK || 0x00 || 方法名 || 0x00 || 节点 id 的 16 字节)`（带方法名：同一节点 128 与 256 两把彼此独立，不是前缀关系），长度按方法（`protocol.SS2022KeyLen`）；派生只有 `service/ss2022.go` 的 `applySS2022ServerPSK`（端口 `PSKDeriver` = `*crypto.Keys`，`UsePSKDeriver` 装配，进 `MissingPorts`）。向量钉在 `service/ss2022_test.go`。
- 配置文档（`buildNodeConfigDoc`）与订阅线路（`deliverableFromRows`）都在 `protocol.KernelConfig` 之后调它：2022 方法写 `password` = base64(iPSK)，其它 shadowsocks 删掉 `password`；没装配派生器时文档只跳过该节点、线路装载回错误。中转经 `relayRenderNode` 浅拷贝父节点 Config，自然用父节点那把。
- 换主密钥会让全部 2022 节点的 iPSK 一起变（节点与订阅同时变，客户端重新拉订阅），是接受的代价；iPSK 只取决于节点 id，线路缓存键不用改。

## 同机端口（先到先得）
- L4 唯一口径：`protocol.ListenL4` = 写入 `nodes.listen_l4` = pdnd `kernel/port_claims.go`（`protocol/port_l4.go`、`protocol/port_l4_test.go`）。
- L4 三种取值 `tcp` / `udp` / `tcp+udp`；shadowsocks 无条件 `tcp+udp`（同端口 TCP、UDP 都听，用户 2026-10-14 定）。冲突口径 `protocol.L4Conflicts`：相等，或一方是 `tcp+udp`；`tcp` 与 `udp` 同端口可共存。门禁按 `protocol.ConflictingL4s` 查占用者（`repo.NodePortHolder`），提示标签 `443/TCP+UDP`。
- 库里兜底是两条部分唯一索引 `nodes_listen_tcp_claim_key`（`listen_l4 IN ('tcp','tcp+udp')`）与 `nodes_listen_udp_claim_key`（`IN ('udp','tcp+udp')`），都译成 `repo.ErrListenClaimTaken`（00038）。改 L4 规则时两条索引、`repo.inventoryErrs` 映射、pdnd 用例表一起改。
- 「是不是面板机」的判断地址由 `portCheckAddrs` 给（节点对外地址加服务器的公网、私网 IP 与主机名）：服务器主机名是 localhost 或 localhost.localdomain（廉价机的默认名）时不参与，否则 443 这类面板端口会把任何这样的机器误判成面板机而被拒（2026-11-08 香港hkt独立1 的 325、757 就是这样被拒的）；节点自己的对外地址写 localhost 仍判为面板机。守卫：`TestPortCheckAddrsIgnoresLocalHostname`。
- 建（绑了服务器时）、改、绑定 / 改绑都在服务器行锁内 `claimNodePort`；冲突 409。锁序：节点行 → 服务器行（`PatchNode`、`BindNode`）。没绑服务器的节点不占端口：端口唯一索引带 `server_id IS NOT NULL`，端口值只是配置。

## 节点与服务器的绑定（用户 2026-10-20 定）
- 节点是配置，可以不绑服务器（`nodes.server_id` 可空，不用迁移）：新建时 `NodeInput.ServerID` 为 nil 即「暂不绑定」，不锁服务器、不查端口，端口与地址都可以先空着；绑了服务器时端口必填。地址只在在役时必填（`nodeValidateProtocol` 的 `nodeEndpointNeed`：在役要地址，绑了服务器要端口；端口留空时丢掉 protocol 包的端口范围错误）。PATCH 不能把端口清成 0。
- 复制节点 `CopyNode`（`service/nodes_copy.go`，`POST /nodes/:id/copy`，幂等键 `node_copy`，请求体只有 `name`）：从库里原样取源节点的协议类型与协议配置（含密钥，不经 `Redact` 的响应形态；`TestCopyNodeCarriesConfigAndDropsBinding` 逐字节比对），连同池、展示名、国家、倍率与时段倍率、标签、流量上限与重置日、排序，走 `createNode`（与 `CreateNode` 同一条校验与写入路径，审计 `node.create` 多一个 `copied_from` / `copied_from_name`）建一份草稿。不带：服务器、地址、端口（端口按服务器占用、地址要对得上具体机器，带过去只会指向原节点；所以没有 `listen_l4` 占位，也不占端口）、中转、ECH 密钥、本周期用量与超限标记。`name` 留空时依次试「原名 副本」「原名 副本 2」……（`nodeCopyName`，超过 64 字截短原名），每个候选先 `repo.NodeNameTaken` 查再建，两个人同时抢同一个名字时输的一方由 409 `fields.name` 判断接着试，最多 50 次；给了名字就原样用，重名 409 标 `name`。源节点还没配协议（`node_type` 空，迁移前的存量草稿）409。已退役的源节点也能复制。
- 绑定 / 改绑 `BindNode`、解绑 `UnbindNode`（`service/nodes_binding.go`，接口 `POST /nodes/:id/bind`、`/unbind`，取代旧的 `/move`）：只许草稿或已停用（`nodeMovableState`，列表的 `movable` 也用它），在役 409「节点在役，先停用再改绑 / 解绑」，退役 409。绑定要有端口（请求可带 `server_port`），换服务器走 `lockServerForNodes`（容量、退役），同一台只锁行；都过 `claimNodePort`。解绑只把 `server_id` 置空（端口释放，端口值留着）。两者都经 `repo.SetNodeServer` 一并清掉运行状态与配置回执（上一台报的不算数），推进配置与名单纪元，审计 `node.server_bind` / `node.server_unbind`。
- 上线与批量启用：没绑服务器回 409 `fields.server_id`（`nodeUnboundActivateMsg`），先于协议就绪的检查；库里 `nodes_active_shape` 兜底。
- 后台「是否下发」第一项就是绑没绑（`nodeDeliveryFacts.Bound` → `nodeNoteUnbound`）。下发、名单、配置文档天然排除未绑节点（只取在役节点、INNER JOIN servers），不改那些 SQL。
- 删服务器（`DeleteServer` → `repo.DetachServerNodes`）：名下在役节点退役；草稿与已停用的只解绑、留作配置（同 `SetNodeServer` 清运行状态与配置回执，端口值留着），能再绑到别的服务器（用户 2026-10-20 定）；已退役的只清 `server_id`。审计 `server.delete` 带 `silenced_nodes`（退役数）与 `unbound_nodes`（解绑数）。退役且没服务器的节点「是否下发」照「未在役」说，不引导去绑定。

## 服务状态与运行态
- 只有 `serving_status`（`draft` / `active` / `disabled` / `retired`），边表在 `nodeServingTransitions`（`service/node_status.go`）；无旧版 17 态生命周期触发器。
- 退役节点没有运行状态（2026-11-12 二次升级批 2，迁移 00144 `nodes_retired_runtime_shape`：retired ⇒ `runtime_status` 为空）：退役的两条写路径（`repo.SetNodeServing` 转 retired、删服务器的 `DetachServerNodes`）同一条 UPDATE 清掉运行状态四列；心跳 `repo.RecordBeat` 的 `changed` 与 `inst_nodes` 两段都跳过退役节点。两处缺一不可：只有 CHECK 没有心跳过滤时，旧节点端再报一拍会让整拍心跳违反约束失败。守卫 `repo/retired_runtime_pg_test.go`（两处各撤掉都会变红，11-12 验证过）。
- 给后台看的 409 文案不出英文状态码，用 `statusLabel(nodeStatusLabels / serverStatusLabels, …)` 换成中文状态名（与前端 `infra.ts` 的 `SERVER_STATUS` 同一组说法），并写明下一步；`fields` 里的 `"<from> -> <to>"` 与错误码照旧给前端判断（uxfix-node 10-21）。服务器进 ready 没有在役节点用 `serverNoActiveNodeMsg`（`fields.nodes: requires_valid_active_node` 不变）。
- 上线结果的 `warnings`（`activationWarnings`，`service/nodes_lifecycle.go`）：无池 `nodeNoPoolWarning`；池没绑在用套餐 `nodePoolUnboundWarning`（与列表下发说明同一口径：`poolLivePlans` / `livePlansFromUsage`，`service/pool_live_plans.go`，列表的 `nodeListExtrasFor` 也调它）；读 catalog 出错只记警告、不挡上线。前端 `logic.activationHint` 按这两句原文匹配，改文案两边一起改。
- 服务器 DTO 的 `enrolled`：有没有有效接入身份（`HasActiveIdentity` 口径；列表一次 `ActiveIdentitySeqs` 批量读，详情 `HasActiveIdentity`）。后台据此区分「还没接入」与「已接入」，不要按心跳猜。`heartbeat_online` 只对 ready 为真，草稿的心跳新鲜与否前端按 `last_heartbeat_at` 自己判。
- 上线时服务器没接入回 409 `serverNotEnrolledMsg`（「先到「服务器」页签发安装令牌，在机器上用 root 执行安装命令」；叫法与后台一致，假后端 `nodes.ts` 有逐字副本）。
- 接入时按 gRPC 对端地址回填空的 `servers.public_ipv4` / `public_ipv6`（`enrollPublicIP`：只认公网地址，内网、回环、链路本地、CGNAT 不填；按族各填各的列；管理员填过的不覆盖，`repo.FillServerPublicIPIfEmpty`，推进 row_version）。只在接入时填，之后换 IP 不跟（Hello 不改），重新接入也不覆盖已填的值。对端地址是节点连面板的出口地址，可能与用户该连的入口不同（WARP、NAT64、负载均衡、IPv6 临时地址），回填的值只当预填，管理员上线前核对节点地址。双栈机器多半只填到 IPv6，前端预填用 `infra.serverPublicIp`（v4 优先，没有用 v6）。后台「添加服务器」不让填 IP、新建节点地址框按服务器 IP 预填都依赖它（10-22 实装验收发现原先只填地区）。
- 接入时按公网 IP 回填空的 `servers.region`：`regionText`（`service/geo.go`）拼国家、省 / 州、城市，去首尾空白，相邻两段相同（忽略大小写）只留一段（「Austria Vienna Vienna」→「Austria Vienna」）；存量数据不回头修。
- 服务器心跳在 `servers.last_heartbeat_at`；后台失联 `NodeStaleAfter`（90s，`service/node_types.go`）。`RecordHeartbeat` 每拍写服务器心跳（离线→在线翻转与下发判定靠它），机器（实例）心跳只在库里的值旧过 `instanceBeatGrain`（45 秒）时写（只给机器列表判在线，最旧约 75 秒仍在 90 秒内），节点 `runtime_status` 只在变化时写（`service/session_store.go`）。
- **一拍心跳一条语句**（2026-11-10）：`RecordHeartbeat(ctx, serverID, nodes, metrics, at)` 把服务器心跳、实例心跳、这台机器自己的节点状态、`nodes` 上合并的状态、机器指标点交给 `repo.RecordBeat`（`repo/beat.go`），各是同一条语句里的一个写 CTE，一次往返、一次提交；原来是 5 条各自提交的语句。写 CTE 看同一份快照、互不依赖；任何一项失败整拍都不落，下一拍再写。守卫 `service/heartbeat_stmt_pg_test.go` 用 `reqstats` 钉住每拍 1 条 SQL，往心跳里加东西要加进这条语句，不要另发一条。起因是线上慢 SQL 一半来自心跳；线上慢的主因是主机 CPU 被同机其他服务占满，各类语句耗时分布一样，合并只减少暴露次数。
- 配置回执 `RecordConfigAck`：`switched`/`health_passed` 写 `applied_config_*` 并清 `apply_failed_*`；`failed` 只写失败台账，已应用版本不动。

## 流量上报
- 2026-11-12（批 4.3）起留档、扣量、小时汇总与在线来源都属 usage 模块（`module-usage.md`），node 只编排：入口 `IngestTraffic`（`service/traffic_ingest.go`）事务外 `usagesvc.PrepareTraffic`，事务里读节点倍率 → `usage.RecordTraffic` → `repo.AddNodeUsage` 累加节点本周期用量、新超限推纪元。`report_id` 必填，`UNIQUE(server_id, report_id)` 去重；同 id 不同摘要不入账并回 `usagesvc.ErrTrafficReportConflict`（仍 ack，防死循环）。
- 只扣当前名单成员（`RosterMembership`，实现 `usagesvc.Membership`）；名单外与不合规条目留档、计 `Invalid`/`Unlisted`，不拒整份。遇 `40P01`/`40001` 整笔重试最多 `trafficRetryAttempts`（3）次。
- 在线 `IngestOnline` 只按服务器、名单过滤后交 `usage.RecordOnline`，再把留下的条目的地址经 `Defense` 端口交给 security 记认证来源（`RecordAuthSources`）；节点列表在线与流量、设备计数、看板在线数、按节点流量都经 `Usage` 端口（`service/usage_port.go`，`UseUsage`，进 `MissingPorts`）读，窗口由 node 按设备策略算好传过去。node 的测试环境经 `withUsage`（`traffic_helpers_pg_test.go`）装真的 usage service。

## 设备窗口与 strict 名单
- 改设备策略（`SetDevicePolicy`）只在 settings 报告值真的变了时 `MarkUsersChanged`；在线设备总览 `OnlineDevices` 只统计 active 订阅。
- 在线统计窗口只读 `settings` 的 `DevicePolicy` / `ValidDeviceWindow`（`service/devices.go`）；strict 超限集合只由任务 `RecheckStrictDevices` 写 Redis `node:devices_strict_set`，`poolRosters` 只读，不在会话里按在线表现算。

## 并发与单进程假设
- `Sessions` 的纪元轮次、`MinRoundGap`（缺省 1s）合并推送；发送队列满则 `ErrSessionOverflow` 断流重连。一拍心跳的写已合成一条语句（见上文「一拍心跳一条语句」）；跨服务器的心跳合批写、PG LISTEN 纪元、多实例分流尚未做：会话状态在进程内，按单 `serve` 实例设计。
- 全量名单按 `UsersChunkSize`（500 人，一块编码后不到 32 KB）分块，发送循环逐块现转现发（`grpc/control_convert.go` 的 `usersFullChunks`），不要改回先转整份再发：gRPC 发送缓冲 32 KB 以上直接占 1 MB 一档，合批对齐后几百条流同时发全量，块大或整份先转就是几百 MB 的瞬时内存（10-14 闸门量到，守卫 `TestUsersFullChunkFitsSendBuffer`）。增量上限是另一个常量 `UsersDeltaMax`（5000），增量不分块。
- 建流对齐合批（`service/session_align.go`）：同一时段到达的建流共用一次 `ServerConfigs` + `Rosters`，批串行（同时只有一批读库）、一批一对序号（先配置后名单）；批的 ctx 用 `context.WithoutCancel` 派生，单条流断开不连累同批。`AlignTimeout`（缺省 10s）既是等待者的总时限（到期 `ErrAlignBusy`）也是一批读库的时限；没有并发数参数，不要再加逐流的对齐读。

## 在线升级、节点 CA、节点端发布包
- 2026-11-12（批 4.4）拆到 fleet（`node_ca`、`server_upgrades`、`/pdnd/…` 与 `POST /v1/servers/upgrade`），规则见 `module-fleet.md`。node 这边：实现 fleet 的 `Servers` 端口（`service/fleet_port.go`：服务器事实、会话升级事实与下发、`nodes.changed`、下载地址），经 `Fleet` 端口（`UseFleet`，在 `MissingPorts` 里）调升级视图、回报（先规整原因码与 detail 再交 fleet）、Hello 对账与超时巡检；任务 `node:upgrade_watch` 仍在 `task/task.go`。

## 保留期
- 任务 `retention:node`（`task/task.go`）按 `service/retention.go` 的 `RetentionTables` 逐表分批清：流量上报、指标、在线设备 31 天，小时汇总 400 天，安装令牌 30 天（用量五张表从 4.3 起由 `PurgeRetention` 委托 usage 清，表顺序与任务名不变；`node:compact` 先降采样指标再调 `usage.CompactTraffic`）；防御小时汇总 365 天、批次号水位 3 天、认证来源回放 30 天（这三张表 4.5b 起由 `PurgeRetention` 委托 security 的 `PurgeDefenseRetention` 清，表顺序不变），防御按天汇总与规则历史永久保留（见 `module-security.md`）。
- 安装令牌（`bootstrap_tokens`）只删没用过、且过期或作废满 30 天的（`repo/bootstrap_retention.go`，也排除被身份引用的）；用过的跟身份走，永远不删（`server_identities.enroll_token_id` 以 RESTRICT 引用）。
- 库里 `bootstrap_tokens_guard`（迁移 00037）对 DELETE 只放行同一类行，30 天写死在函数体里：改保留期要同时改 `BootstrapTokenRetentionDays` 并另写迁移改函数。
- 截止时刻在库里按 `now()` 算（`make_interval`），不用进程时钟，免得面板时钟快于库时被 guard 拒掉整批。

## 分级压缩（11-10，迁移 00142，用户定：保留期不变，越旧压得越狠，不漏关键信息）
- 任务 `node:compact`（每天 04:14，排在保留期清理之后）调 `service/compact.go` 的 `CompactHistory`，三步都可重复执行，每天把保留期内够年龄的时间段全走一遍（漏跑的天自动补上）；出错或超时停在当前位置，已做的不回退。守卫 `service/compact_pg_test.go`。
- 指标 `node_metrics`：2 天内原样（产品只读最近 24 小时）；2～7 天按 5 分钟一桶、7 天以上按 1 小时一桶，每桶留第一个点（锚点）和「与锚点相比超出容差」的点里变化最大的 3 / 6 个，其余删掉——一小时都一样就只剩锚点。规则与两层的年龄下限在库函数 `thin_node_metrics(from, to, tier)` 里（SECURITY DEFINER，已登记白名单），Go 传得更早也会被收回；改 `MetricsRawDays` / `MetricsFineDays` 要同时改函数。量度是和锚点比而不是和前一个点比，所以重复执行结果不变；每桶有上限是因为多实例服务器的两台机器交替上报，点与点之间一直在跳。
- `node_metrics_recorded_at_idx` 已删：按时间段取数靠主键 `(server_id, recorded_at)` 的跳扫（PG 18），`purge_node_metrics` 不再排序。不要加回来，也不要换成 BRIN（降采样后旧页被新行复用，BRIN 会失效）。
- 流量留档 `node_traffic_reports`：3 天后没有问题的上报（`invalid_count = 0 AND unlisted_count = 0`）把 `entries` 清成 `[]`（库函数 `trim_node_traffic_reports`），行、合计、条数、摘要都在，`(server_id, report_id)` 去重与质量统计不受影响；有问题的上报原文留到保留期满。所以 `entry_count > 0` 而 `entries = []` 表示原文已清，不是数据坏了。清空后的行不再提前删：它是防重放扣费的去重记录，缩短去重期是钱上的决定，要用户定。`id` 列已删，主键就是 `(server_id, report_id)`（约束名仍是 `node_traffic_reports_server_report_key`）。
- 节点 × 订阅小时汇总 `node_user_traffic_hourly`：63 天以前的按北京时间并成每天一行，落在当天零点（UTC 16:00）那一行（`repo/compact.go` 的 `RollupUserTrafficDay`，一条语句）。63 天 = 按小时读它的最远距离（流量排行 30 天区间 + 快照最早 31 天前）再留余量；更早的只有按北京时间分天的读取，合并后结果不变。新加按小时读这张表、且回看超过 63 天的功能，要先改 `UserHourlyDetailDays`。
- 实测（11-10，线上导出到本机）：指标每天 17.5 万点 → 2～7 天层每天 2.56 万点；留档 3 天前的行均 842 → 171 字节；小时汇总按日合并 24.8 万行 → 5.4 万行。压缩只是不再长那么快：已有文件不会自己缩小，删掉的空间由新数据复用。
- 删掉之后再拿这枚令牌来登记，拒绝原因从 `token_expired` 变成 `token_unknown`（行已不在）；面板与节点端都不该依赖这两个原因的区别。

## 删权限组
- `DeletePool`（`service/pools.go`）：锁池行 → 没有未删节点 → catalog `PoolUsage` 的 `Plans`为 0（套餐没有归档，有套餐绑着就删不了，先在套餐的线路里去掉）→ 删池；不推纪元（能删的池已没有在役节点）。node 只经 `Catalog` 端口调，不碰 `plan_node_pools`。

## IP 情报（ASN 表与来源归类，迁移 00073；防御体系 DEF-301/302）
- 纯计算在 `internal/pkg/ipintel`（不碰网络与库）：`ParseIP2ASN` 解析 iptoasn 的 `ip2asn-combined`（五列制表符；AS0 丢弃；坏行比例上限 0.1%；区间重叠、超行数、空数据整份拒绝），`Table.Lookup` 二分查询（不可变、无锁），`CheckReplace` 骤降守卫（新表低于绝对下限，或相对旧表行数 / v4 覆盖地址数缩水超过 30% 就拒绝），`Classify` 把 ASN 表与 ip2region 合成 `Class`（kind、confidence、evidence 短码、是否国内）。
- 拉取与存取在 node service（`service/ip_intel.go`，repo `repo/ip_intel.go`）：定时任务 `node:ipintel_refresh` 每小时条件请求（ETag / Last-Modified，源没变回 304；内容 sha256 没变也不换）；下载 ≤ 64 MB、解压后 ≤ 256 MB；走 `safehttp` 的防 SSRF 拨号，只把总超时放宽到 3 分钟。合格才在事务里存成生效版，库里每个来源只留「生效 + 上一版」（`ip_intel_datasets`，gzip 原文 + sha256 + 规模），失败只写 `ip_intel_status`（失败次数、原因）与告警日志，**旧数据继续用**。
- 加载：`IPIntelTable` 每 5 分钟比对一次库里的生效版 sha256，别的进程换了就跟着换（web 与 worker 各自一份，共用库）；生效版读不出来（损坏、校验和不符、低于下限）依次退回上一版并在状态里标 `fell_back`；两版都坏就没有表，所有来源归 unknown，不报错。超过 48 小时没成功算 `stale`。
- 归类规则的底线：**宁可 unknown 也不乱猜**。只有 datacenter（国内起点 L4、海外起点 L2）和 scanner（L3）会被策略处置，所以云厂商清单与扫描器清单只收名字就是那家机构的 AS（按「词」匹配，短厂商词只认整词）；运营商骨干永远只判 isp / mobile / education，不判机房；名字带 IDC / 数据中心的运营商子网只给中等把握。enforce 级别的策略应只认高把握，并先过 DEF-305 的误判回放。
- 总览接口 `GET /v1/node-defense/overview` 的来源排行每行带 `class`，另有 `ip_intel`（数据集状态，读不到为 null）；页面「节点防御 › 总览」来源排行加了「网络」列和底栏状态。
- 测试与变异：`ipintel` 包表驱动 + 真实数据冒烟（设 `IPINTEL_REAL_FILE` 指向下载的 `ip2asn-combined.tsv.gz` 才跑）；service PG 测试用本地 httptest 数据源（拉取、条件请求、骤降、坏源、网络错误、大小上限、两版保留、跟随其它进程、回滚、校验和）；`docs/node-defense/mutate-intel.sh` 36 个变异体全杀死。

## 发布检查的提示
- `CheckPublishable`（`service/plan_pools.go`）三种拒绝分开写：没绑池 `poolNoteUnbound`、绑的池都停用 `poolNoteAllDisabled`、池里没有可服务节点；后台据此排查（用户 2026-10-14 定）。门户侧不暴露原因。池状态只管能不能再绑，不影响已有绑定的下发。

## 节点防御（2026-11-12 批 4.5b 起在 security）
- `node_defense_*` 13 张表与规则、豁免、策略、分组设置、总览、画像、告警、灰名单、决策、规则包编译签发、5 个定时任务都在 security，规则见 `module-security.md`。node 留：会话层的协商与下发（`FeatureDefenseV1`、`session_defense.go` 的 `DefenseBackend` / `DefenseSettingsBackend` / `DefenseSettingsForBackend` / `DefenseRulesBackend`，由 `*Service` 转给 security）、IP 情报与前缀名单的拉取、灰名单公开名单的拉取（`UseGreyLists`）。
- 两个端口在 `service/defense_port.go`：node 定义 `Defense`（`UseDefense`，进 `MissingPorts`）由 security 实现；node 的 `*Service` 实现 security 的 `DefenseNodes`（服务器、节点、权限组事实走 `repo/defense_facts.go` 的批量读，各一条 SQL；ASN 表与名单状态；自家地址；`MarkConfigChanged`）。测试：`defense_port_pg_test.go`（端口实现、DDNS、灰名单拉取守卫、在线入账交出的地址），`defense_stmt_pg_test.go`（装真的 security 量各路径 SQL 条数，与搬家前对比）；流量环境里的 `fakeDefense` 是给不测防御的用例的空实现。

## 前缀名单（Tor 出口、云厂商地址段，防御体系 DEF-307）
- 纯计算在 `internal/pkg/ipintel/lists.go`（`ParsePrefixList` / `ParseAWSRanges` / `ParseGCPRanges`、`PrefixSet`、`CheckListReplace`），拉取与存取在 `service/ip_lists.go`。**不是 ASN 表**：只回答「这个地址在不在名单里」，用来补 AS 名看不出来的机房和标出 Tor 出口，结果只进 `Classify` 的 `Input.Tor` / `Input.CloudList`，不直接生成封禁规则。
- 存取复用 `ip_intel_datasets / ip_intel_status`（`source` 为 `list_tor_exit / list_aws / list_gcp`，≤32 字符），没有新迁移；存的是规范化文本（`PrefixSet.Encode` 的 gzip），校验和是规范化明文的 SHA-256。`fetchConditional` 是 ASN 表与名单共用的条件请求。
- 守卫：严格解析（一行坏数据整份拒绝）、前缀不宽于 IPv4 /8、IPv6 /16、条目上限、合并后区间数有下限（`defaultIPLists` 里 Tor 300、AWS 1000、GCP 60，改了要同步 `TestDefaultIPListSources` 与 RESEARCH 的实测数字）、相对旧版缩水云名单 30% / Tor 60%；每个名单独立，一个失败不影响别的，旧数据保持不动；只留生效版与上一版，读不出来退回上一版。新增名单只要往 `defaultIPLists` 加一项并给解析器。
- 分类优先级：内网 → 扫描器 → **Tor 出口（`KindTor`，高把握，不自动处置）** → 厂商机房 → ip2region 机房 → **云名单命中（机房，中等把握，证据 `list:aws`）** → 教育 → 通用机房词 …。任务 `node:iplists_refresh` 每 6 小时；总览接口 `ip_lists`（没有数据为 `[]`）。变异检查 `docs/node-defense/mutate-lists.sh`（61 个），改这条链路前后都要重跑，不得有 SURVIVED。

## 订阅伪装域名（`node_cover_hosts`，迁移 00084，2026-11-03）
- 表属 node 模块：`address`（IPv4 或 IPv6 字面量，主键，写入取规范小写、IPv4 映射写法按 IPv4）→ `cover_host`（小写点分域名；迁移 00094 起在每个地址族里唯一，同一域名可各挂一个 IPv4 与一个 IPv6，部分唯一索引 `node_cover_hosts_cover_v4_key` / `_v6_key`），库里 CHECK 与 `service/covers.go` 的校验同口径（改一边改另一边）。伪装域名挂在入口地址上，节点与中转线路按各自 `server_host` 共用，不动 `nodes`、`node_relays` 的写路径。IPv6 行只给私有 DoH 的 AAAA 用：订阅线路按 `Node.Host`（IPv4）匹配，v6 行不会改写任何节点的 server。
- 后台接口：`GET /v1/node-cover-hosts`、`PUT|DELETE /v1/node-cover-hosts/:address`（改与删要重认证；审计 `node.cover_host_put` / `node.cover_host_delete`）。前端在「节点与服务器 › 订阅下发」页的「伪装域名」卡（见 `screens-admin-nodes-routing.md`）。
- 读：`Service.CoverHosts` 给 subscription 的 `NodeSource`；不经线路缓存、也不推纪元，订阅侧自己快照 30 秒。订阅怎么用见 `subscription-render.md`「伪装域名与私有 DoH」。
- 单元的写在同一个事务里时，唯一冲突会让事务作废（测试共用事务时把冲突用例放最后，见 `service/covers_pg_test.go`）。

## 节点端：只换分流不重建入站（2026-11-03）
- `pdnd/node/config_apply.go` 的 `applyConfigOnce`：节点已在服务、节点类型没变、新旧配置去掉分流键（`outbounds`、`routes`、`final`）后规范序列化相同（`routingOnlyChange`）→ 只调内核 `SetRouting` 热换分流，不重建入站（在线连接不断、用户表不动、不重装名单）。`Core` 接口新增 `SetRouting`（`ScopedCore` 加前缀转给内核；内核原来就有，整份 `Build` 校验通过才换，被拒时旧分流原样保留）。其余任何键变了（端口、协议参数、证书、限速等）仍整代重建。
- 分流被拒走原有的坏版本台账（旧配置继续服务、按退避重试，重试不会重建入站）。动机：2026-11-03 实测在后台改一条路由，节点日志出现「入站已就绪」（入站被重建），在线用户会瞬间重连。守卫：`node/config_routing_hot_test.go`。

## 节点侧使用与扫描关联（V-73，迁移 00090，2026-11-04）
- 2026-11-12 起表与读接口（`DeviceHolders`、`AccountUsage`、`RuleFacts`）都在 usage 模块（`usage/service/profile.go`）；`ScannerSources`（从防御小时汇总挑扫描类来源，守卫 `TestScannerSourcesPG`）4.5b 起在 security（`service/defense_scanner_sources.go`），app 的 `guardNode` 把它传给 `usage.RuleFacts`，节点名经 `NodeLabels` 补。下面是口径，文件位置以 usage 为准。
- `node_usage_daily`（日、节点、订阅、设备键 HMAC 摘要；首次/最近在线、刷新次数）给 `node_alive_ips` 补上历史，保留 90 天（`UsageRetentionDays`，`RetentionTables` 末尾；表不是追加写，清理走普通分批 DELETE）。`IngestOnline` 在写完 alive 之后顺带写它，节奏同 `aliveRefresh`（2 分钟内不重写），失败只记警告不挡上报。一天按北京时间（`usageLoc`，和 guard 的每日拉取同口径）。
- 读接口在 `service/usage.go`，给防御中心用：`DeviceHolders(ip, days)`（现算该来源的设备键摘要去反查订阅，**只有 IP → 订阅这个方向**，摘要不能还原成 IP）、`AccountUsage(subIDs, days)`（每日设备数、节点数、流量〔`node_user_traffic_hourly`，北京时间分天〕，各节点分布）、`RuleFacts`（近 7 天：每订阅「一天 ≥10 个不同设备键」的天数、设备键被 ≥3 个订阅共用、扫描关联）。扫描关联 = 防御小时汇总里近 7 天出现过场景 9/11/12（多端口、内核端口扫描、扫描工具指纹）且 ≥3 条事件的来源，现算摘要去在线历史里找哪些订阅用过；握手失败、认证失败这类场景真用户也会触发，不用来关联账号（`TestAccountUsageAndRuleFactsPG` 钉住，做过变异：把场景 3 加进去会变红）。
- 设备键就是来源地址（IPv4 按地址、IPv6 按 /64），手机换网会增加，公司出口会被多个账号共用，所以这些信号都只是弱信号，规则分低且不算强证据。
- 服务器 DDNS 域名（11-05，迁移 00104，用户定家宽一律用域名）：`servers.ddns_host`（后台录入，节点通道不碰；库里 CHECK 小写域名至少两段）。自家基础设施防御豁免（security 的 `loadExemptions`、`ExemptionOverview`）经 node 的 `DefenseInfraAddrs`（`service/ddns.go` 的 `infraAddrs`，守卫 `defense_port_pg_test.go` 的 `TestInfraAddrsFollowDDNSPG`）：填了域名的按域名现解析（系统解析器、3 秒超时、进程内缓存 5 分钟，失败也缓存），解析不出来才退回库里记的 IP；没填的照旧。接入时回填的 `public_ipv4` 对家宽会过期，所以不再当家宽的依据。后台服务器编辑框多「动态域名」，详情侧栏显示。

- 节点可同时属于多个权限组（2026-11-05，用户定，对齐 Xboard 的 `server.group_ids`；迁移 00112）：表 `node_pool_members(node_id, pool_id)` 取代 `nodes.pool_id`（已删列与索引），`model.Node.PoolIDs`（`[]uuid.UUID`，gorm `serializer:json`，读库经 `repo.nodePoolIDsCol` 聚合、只读）；写走 `repo.SetNodePools`（先清后写，调用方在事务里）。`CreateNode` 的 `NodeInput.PoolIDs`、`PatchNode` 的 `NodePatch.PoolIDs`（`*[]uuid.UUID`：nil 不改，给了整体替换，空 = 清空）、批量修改的 `NodeBatchFields.PoolIDs` 都经 `nodeLockPools`（去重、按 id 升序、≤64 个、`LockAssignablePools` 全部要存在且未停用，否则 422 `pool_ids`）；在役节点不许清空（422 `pool_ids`）。接口一律 `pool_ids`（请求数组、`AdminNode.pool_ids`），列表行是 `pools:[{id,name,status}]`（按名称排序）。
  - 下发：`DeliveryNodes(poolIDs)` 用 `node_pool_members` 子查询，一个节点在多个所取的池里也只出一行；池的「仅限用户组」只看「节点所属 ∩ 套餐所取」的那些池——其中有不限组的池就对所有组开放，否则取各池名单并集（`deliveryNodesWhere` 的 `groupsExpr`）。名单 `Rosters`：节点的名单是它所属各池名单按 UID 去重的并集（`nodePoolRoster`，同一组池共用一份结果；单池仍共用池名单切片，只读）。防御开关的池覆盖按「这台服务器上各节点所属的池」合并（`effectiveDefenseQuery`）。`activationWarnings`、列表的 `Pooled/PoolActive/PoolBound/GrantedPlans` 都按「任一所属池」判。
  - 权限组就是 Xboard 的 server_group（低级、企业、试用、高级、软路由、boos 等基础组），不再拼「A + B + C」组合池；套餐绑的是这些基础组。boos 是管理员专用的权限组（管理员订阅本来就拿全部在线节点，见上一条）。「客户端」不做权限组：对应 Xboard 的节点标签 `tags`，极速系列节点打「客户端」标签，客户端订阅用 `?filter=客户端` 取（节点名子串或标签整串相等，见 `module-subscription.md`）。
  - 守卫：`delivery_multipool_pg_test.go`（线路只出一次、限组口径、名单并集）、`node_list_pg_test.go` 的 `TestNodeMultiPoolPG`。

## 订阅流量历史（2026-11-10，后台用户详情「流量」页签）
- 2026-11-12 起路由、handler 与 service 都移到 usage 模块（`usage/handler/traffic_history.go`、`usage/service/history.go`，路径与 JSON 不变）；下面的口径照旧。
- `GET /v1/subscriptions/:id/traffic`（usage handler `traffic_history.go`，只读，`RequireAuth`，`Cache-Control: no-store`）：读 `node_user_traffic_hourly`（已是每小时汇总，不扫原始上报）。回 `{daily:[{day,upload,download,billed}], hourly:[{at,upload,download,billed}]}`：`daily` 固定近 `TrafficHistoryDays`=31 天、按北京时间（`usageLoc`，同 `AccountUsage` 与 guard 每日拉取）切天、`day` 是日期串；`hourly` 固定近 `TrafficHistoryHours`=72 个整点（UTC，RFC 3339）；两个序列都连续升序、没有流量的桶补 0（`service/traffic_history.go` 补零，repo 只回有数据的桶）。upload / download 是实际字节，billed 是乘过节点倍率后扣进配额的字节。订阅不存在或没有流量时全 0、不报错（node 不读订阅表，属主是 subscription，所以不校验订阅是否存在）。
- 与 subscription 的 `subscription_usage_daily`（按站点时区切日的扣量，给用户端「用量」曲线）是两份数据：这里按节点入账汇总、北京时间切天，口径不同，不互相对账。保留期见「保留期」一节（小时汇总 400 天，窗口 31 天内不受影响）。
- 守卫：`service/traffic_history_pg_test.go`（合并节点、排除别的订阅与窗口外、补零连续、北京时间切天；把按日 SQL 的时区改成 UTC 边界用例会变红，2026-11-10 验证过）。

## IP 归属地库分层兜底（2026-11-11，只用于展示，不进判定）
- `internal/pkg/geoip` 的 `Resolver.Lookup` 先查 ip2region，缺项再用外部 MMDB 兜底库（`External`，DB-IP Lite 城市 + ASN）补：国家、省、城市、运营商各自缺才补，已有的一个字不动；ip2region 已给中文国家时不混入外部库的英文省市；补来的运营商是 AS 组织名（英文），按名字重判网络性质。IPv6 没有 xdb 或海外 IPv4 缺城市时靠它。风控判定仍只认 `ipintel`，`Classify` 的 `Input.GeoRegion`（ip2region 的省）只用来纠正「ASN 表记 CN、ip2region 记香港 / 澳门 / 台湾」：港澳台一律不算国内（阿里云香港、腾讯云香港）。
- 归属单位（`guard` 画像的 `owner`）分层在 `app/adapters.go` 的 `ownerChain`：纯真库优先（IPv4），没有结果再用外部库的 AS 组织名；画像 `geo`（country / region / city / isp / display）来自 `guardGeo` 包的 `Resolver`，`GET /v1/guard/profile/ip` 只增字段。
- 热换：`Resolver` 每 5 分钟（`reloadInterval`，由 Lookup 里抢到 CAS 的那次查询做，不另起 goroutine）比对 xdb 与 MMDB 文件的大小和修改时间，变了就换新并清缓存；xdb 搜索器必须在 `ipv4SearchMu` / `ipv6SearchMu` 锁内取（换库在同一把锁里替换并关闭旧的）；MMDB 换库在写锁内关闭旧 reader，查询持读锁。新文件打不开保留旧库。更新脚本 `deploy/update-geoip.sh` 每月原子替换文件（见 `deploy-scripts.md`、RUNBOOK 第 20 章）。
- 配置 `geoip.city_db` / `geoip.asn_db`（缺省 `/opt/pandora/geoip/dbip-{city,asn}-lite.mmdb`），缺文件只记 Info。系统状态新增组件 `geo_db`「IP 归属地库」（第 15 个，`report/service/system_geo.go`）：库日期 = xdb 文件头第 4–7 字节生成时间 / MMDB 构建时间 / 纯真库末条记录里的日期；自动更新的库超过 90 天告警，纯真库只显示（`Informational`）。
- 守卫：`geoip/external_test.go`（合并规则、缓存、换库；设 `GEOIP_REAL_CITY_DB` / `GEOIP_REAL_ASN_DB` 才跑真实文件冒烟与 rename 原子替换）、`ipintel/classify_test.go` 的港澳台用例、`deploy/update-geoip_mock_test.sh`。授权与署名见 `docs/third-party-data.md`。

## 批 3 退役运行状态巡检
- `CheckRetiredRuntime` → repo `RetiredRuntimeRows` 仅查退役行中 runtime_status/runtime_reason/runtime_reason_node_id/runtime_state_at 的残留；返回违例数和最多 5 个 id，只报警不更新。00144 CHECK 继续有效，PG 测试用合法的“原因残留”验证，不删库约束。

## 批 3 节点诊断观测
- `Sessions.Diagnostics` 只读匿名聚合当前未结束会话的协商能力、实际传输、配置/名单计算序号最大值（不是节点已应用代次），逐会话锁，不持 manager 锁获取 session 锁。
- 名单诊断起点是不同版本出队（`rosterState.sentAt`），同版本重发不重置；成功回执只有匹配当前 sent 版本才记最近一次耗时，不改既有确认/重发业务行为。不是从用户操作起算的端到端同步延迟；没有可关联回执显示 unknown。
- 流量只记本会话面板接收时间；协议没有节点采样时间戳，不能算端到端上报延迟，不加协议字段、不升级节点。
- `ServerDiagnostics` 由 node repo 一次聚合就绪/失联/排空/退役/无有效接入身份；身份使用 active 且未过期，与 HasActiveIdentity 一致。业务状态、观测状态、身份资格分别展示。
