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
- **刻意没动**：流量仍按服务器记；节点列表、详情、下发判断仍读服务器合并的那份（`nodes` 上的运行状态与回执，多台同时上报时最后写的为准）；指标曲线、实例级告警、按实例升级都是后续批次。守卫：`server_instances_pg_test.go`、`session_instances_test.go`。

## 下发纪元（Redis）
- 会影响名单的写：事务里 `MarkUsersChanged`；会影响节点配置文档的写：`MarkConfigChanged`（`service/epoch.go`）。提交后 `INCR node:users_epoch` / `node:config_epoch` 并 `PUBLISH node:changed`；丢通知时 `EpochPoll`（缺省 5s）与 `FullResync`（缺省 15s）兜底（`service/session.go`）。
- 订阅侧影响名单的事实经 `SubscriptionsChanged` 直接 bump，不经过 `MarkUsersChanged` 登记（`epoch.go`）。
- 改协议/端口/路由/退役等具体入口以代码里是否调 `MarkConfigChanged` / `MarkUsersChanged` 为准；`PatchNode`（事务内主体是 `patchNodeTx`，批量修改复用它）只在 `protocolChanged` 时推配置纪元、换池推名单纪元、超限标记变了两个都推，每次都 `MarkLinesChanged`（`service/nodes.go`）。
- 只影响订阅线路、不影响节点端配置与名单的写（中转、标签、倍率）用 `MarkLinesChanged`：提交后只清本进程的线路缓存，不推纪元（`epoch.go`）。

## 名单与线路资格
- 名单 `Rosters`、订阅线路 `node_source.go` 共用 `poolAdmits`（`service/delivery.go`）；池限组时空名单 = 不限，默认组用户进不了限组池。
- 后台节点列表 `state=cert` 与仪表盘 `CertAttentionNodes` 共用 `repo.CertAttentionBaseCond` / `CertFailingCond` / `CertExpiringCond`（`repo/report_reads.go`，两个占位符依次是 IP 证书、域名证书的门槛，service 按 `CertExpiringIP` / `CertExpiringDomain` 算好传入）；别在别处另写一份证书门槛。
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
- 在线 `IngestOnline` 只按服务器、名单过滤后交 `usage.RecordOnline`，再记防御的认证来源；节点列表在线与流量、设备计数、看板在线数、按节点流量都经 `Usage` 端口（`service/usage_port.go`，`UseUsage`，进 `MissingPorts`）读，窗口由 node 按设备策略算好传过去。node 的测试环境经 `withUsage`（`traffic_helpers_pg_test.go`）装真的 usage service。

## 设备窗口与 strict 名单
- 改设备策略（`SetDevicePolicy`）只在 settings 报告值真的变了时 `MarkUsersChanged`；在线设备总览 `OnlineDevices` 只统计 active 订阅。
- 在线统计窗口只读 `settings` 的 `DevicePolicy` / `ValidDeviceWindow`（`service/devices.go`）；strict 超限集合只由任务 `RecheckStrictDevices` 写 Redis `node:devices_strict_set`，`poolRosters` 只读，不在会话里按在线表现算。

## 并发与单进程假设
- `Sessions` 的纪元轮次、`MinRoundGap`（缺省 1s）合并推送；发送队列满则 `ErrSessionOverflow` 断流重连。一拍心跳的写已合成一条语句（见上文「一拍心跳一条语句」）；跨服务器的心跳合批写、PG LISTEN 纪元、多实例分流尚未做：会话状态在进程内，按单 `serve` 实例设计。
- 全量名单按 `UsersChunkSize`（500 人，一块编码后不到 32 KB）分块，发送循环逐块现转现发（`grpc/control_convert.go` 的 `usersFullChunks`），不要改回先转整份再发：gRPC 发送缓冲 32 KB 以上直接占 1 MB 一档，合批对齐后几百条流同时发全量，块大或整份先转就是几百 MB 的瞬时内存（10-14 闸门量到，守卫 `TestUsersFullChunkFitsSendBuffer`）。增量上限是另一个常量 `UsersDeltaMax`（5000），增量不分块。
- 建流对齐合批（`service/session_align.go`）：同一时段到达的建流共用一次 `ServerConfigs` + `Rosters`，批串行（同时只有一批读库）、一批一对序号（先配置后名单）；批的 ctx 用 `context.WithoutCancel` 派生，单条流断开不连累同批。`AlignTimeout`（缺省 10s）既是等待者的总时限（到期 `ErrAlignBusy`）也是一批读库的时限；没有并发数参数，不要再加逐流的对齐读。

## 在线升级（面板侧，迁移 00060；规格 `.claude/briefs/upgrade-spec.md`）
- 信任根在节点：面板不验签，只检查 `pdnd-manifest.json` 与 `.sig` 在分发目录里、清单能解析（schema 1、版本、serial、只认 linux-amd64 / arm64、文件名固定），且托管的二进制摘要与清单一致（`service/pdnd_manifest.go` 的 `PdndTarget`，小文件按 size+mtime 缓存）。下载地址 = 安装脚本同一个 origin + `/pdnd/bin/<file>`。
- 能不能升按 `upgrades.go` 的 `upgradeBlock` 依次判：未结束任务 → 发布包原因 → 非 ready → 没在线会话 → 会话没协商 `upgrade_v1` → 架构不在清单（取 Hello 自报的 arch，不用后台可改的 `servers.architecture`）→ 摘要已是目标 → `build_serial` 不比目标新。原因码与后台 `infra.ts` 的 `UPGRADE_REASON_TEXT` 同一张表，加码两边一起改。
- `build_serial` 与 arch 只在会话状态里（`SessionUpgradeInfo`，Hello 时取），不落库。
- `RequestUpgrades`：去重后 1..50 台；没装配分发 503、发布包不可用整单 409；一个事务里逐台判、批量插 sent（部分唯一索引 `server_upgrades_open_key` 挡同台第二条未结束任务，冲突的回 `in_progress`）、审计 `server.upgrade_requested`（`server_set`，带建成的 server_ids、目标版本与 serial、请求数与拒绝数）；提交后（`tx.AfterCommit` 键 `node:upgrade_dispatch`）经会话排 `Command.upgrade`，排上才写 `sent_at`，没排上当场 failed + `not_connected`。
- 状态只在带旧状态条件的 UPDATE 里改，影响 0 行当作别处已处理：staged 只从 sent；failed 与 rolled_back 都从 sent / staged / succeeded / timed_out（新进程连上判 succeeded 后助手仍可能确认超时去回退，回退失败报 FAILED rollback_failed；超时只是面板猜测；都以节点回报为准）；Hello 自报摘要等于目标 → succeeded（未结束的，或这台最近一次已超时的；更早的超时不翻）；Hello 带的 `last_upgrade` 与 `UpgradeReport` 走同一个 `RecordUpgradeReport`。`RecordHello` 先记 `last_upgrade`，记不上返回 `ErrUpgradeOutcomeUnrecorded`、建流失败不发 Welcome（节点拿到 Welcome 就删本机结局文件，这样它留着文件重连再报）；流上的 `UpgradeReport` 记不上只能记日志（节点发出即删，没有回执），是已知限制。下发后流在送达前断了的任务停在 sent，要等 deadline（约 13 分钟）超时才能重发。签名文件面板只看结构（key_id 16 位小写 hex、sig 解码 64 字节），不验签。前端一次最多勾 50 台（`UPGRADE_BATCH_MAX`，与 Go `UpgradeBatchMax` 同值）。节点没给原因记 `unknown`，detail 截到 1024 字节。
- 期限 = 建任务时刻 + 180 秒确认窗 + 10 分钟；任务 `node:upgrade_watch`（每分钟，`task/task.go`）把过期未结束的标为 timed_out（每轮 500 条，SKIP LOCKED）。每次状态变化推 `nodes.changed`。
- 后台服务器 DTO 带 `binary_sha256`、`upgrade{available,target_version,reason}`、`last_upgrade`；目标版本不另开接口（同一份发布包，每台的 `upgrade.target_version` 即目标）。`server_upgrades` 暂无保留期清理。

## 保留期
- 任务 `retention:node`（`task/task.go`）按 `service/retention.go` 的 `RetentionTables` 逐表分批清：流量上报、指标、在线设备 31 天，小时汇总 400 天，安装令牌 30 天（用量五张表从 4.3 起由 `PurgeRetention` 委托 usage 清，表顺序与任务名不变；`node:compact` 先降采样指标再调 `usage.CompactTraffic`）；防御小时汇总 365 天、批次号水位 3 天、认证来源回放 30 天，防御按天汇总与规则历史永久保留（见文末「防御存储与总览结论层」）。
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

## 误判回放与基础设施豁免（迁移 00074；防御体系 DEF-305/306）
- 目的：启用「封国内机房」之前，先知道通过认证的真用户里有多少来自机房网段，并保证自家基础设施永远不被自动规则封。代码在 `service/defense_replay.go`（记录、回放、门禁）、`service/defense_exempt.go`（豁免与过滤）、`repo/defense_exempt.go`。
- 记录：`IngestOnline` 成功后对本批通过认证的来源按设备键（IPv4 /32、IPv6 /64）归类，**只有 datacenter / scanner 类才落库**（`node_defense_auth_sources`：来源、归类、国内与否、次数、首末时间，**不含用户、订阅、节点**），最近一次出现后留 30 天；单批至多 200 个新来源；记录失败不影响在线上报。观察起点（`node_defense_observation`）在第一次收到认证上报时记下，只写一次。
- 门禁：`DomesticDatacenterGate` 要求观察满 30 天，并且最近 30 天认证成功过的国内机房来源**全部被自家服务器或人工豁免覆盖**；自动豁免不算（它只是运行期保护，不代表有人看过）；读失败按不通过。规则编译与「封国内机房」策略从 monitor 升到 enforce 必须调它（DEF-406）。
- 豁免三种：自家服务器（`servers` 表的公网 v4 / v6，实时推导、不入表）、人工（`node_defense_exemptions`，后台增删要重新认证与幂等键并写审计 `node.defense_exemption.create / delete`；IPv4 不比 /16 宽、IPv6 不比 /48 宽，库里有 CHECK；只收公网地址；同时有效最多 500 条；可设到期，最长一年）、自动（最近 7 天认证成功过的 datacenter 类来源，不续期就过期；scanner 类不自动豁免）。
- **规则编译的必经一步是 `FilterDenyPrefixes`**：候选封禁前缀与任一豁免重叠（含候选更宽、把豁免段包住）就整条剔掉并给原因；读豁免失败返回错误，调用方放弃这次编译（宁可不封，不能带着不完整的豁免去封）。测试里有「保留的前缀永不与豁免重叠」的性质检查。
- 资产来源：面板只知道 `servers` 表里的地址。Komari 探针里的其它机器（面板出口、探针、独立中转）面板连不到，要管理员从 Komari 资产里抄地址做人工豁免；目前没有自动同步。
- 接口：`GET /v1/node-defense/replay`、`GET|POST /v1/node-defense/exemptions`、`DELETE /v1/node-defense/exemptions/:id`；页面「节点防御 › 误判与豁免」。变异检查 `docs/node-defense/mutate-exempt.sh`（42 个，全杀死）。

## 来源画像（防御体系 DEF-303/304）
- 纯计算在 `internal/pkg/defprofile`：`Extract` 从小时汇总取特征，`Profile` 加网络归类与面板佐证得出 0–100 分、档位（low / watch / elevated / high / severe，**仅建议，不直接处置**）和证据列表；每一分一条带短码的证据，分数 = 证据之和（夹取后），阶梯类证据每类只取最高档。分值与阈值是常量集中在 `score.go`，改动要同步 `profile_test.go` 的边界表。
- 行为只用节点今天上报的信号（场景、次数、小时、服务器、入站、级别、认证标记）；TLS 指纹属 DEF-601；源端口规律（DEF-308）见文末「源端口规律摘要」。
- 联合佐证：节点见过认证成功 −60；同一 IPv4 最近 30 天有 1–4 个账号用过面板 −30（5 个以上当共享出口不降分，留 0 分说明）；IPv6 /64 来源不查（审计按完整 IP 存）。面板侧佐证经窄接口 `LoginCorroboration`（node 只拿账号个数），装配在 `app/defense_adapters.go`，用审计 `TraceIPs`；读失败或没装配只是少这类证据，不报错。
- `Service.ProfileSources` 批量读（小时汇总 30 天，入站数取小时汇总最近 3 天的 `count(DISTINCT inbound)`，各一条 SQL；IPv6 来源键是带 /64 掩码的 inet，查询要写 /64 前缀），一次最多 200 个；总览来源排行每行带 `risk`，点行看全部证据。变异检查 `docs/node-defense/mutate-profile.sh`（83 个，全杀死）。

## 发布检查的提示
- `CheckPublishable`（`service/plan_pools.go`）三种拒绝分开写：没绑池 `poolNoteUnbound`、绑的池都停用 `poolNoteAllDisabled`、池里没有可服务节点；后台据此排查（用户 2026-10-14 定）。门户侧不暴露原因。池状态只管能不能再绑，不影响已有绑定的下发。

## 规则下发（签名规则包、决策引擎、国内机房策略，迁移 00075；防御体系 DEF-401~406）
- 面板决定封谁，节点只执行：显式规则表 `node_defense_rules`（L4 ≤24h、L5 ≤30d，没有永久规则；手工建的立刻生效；**自动只到 L4，L5 只能由人确认**，待确认的提议 7 天不确认作废；同前缀同级别的在途规则唯一）、策略表 `node_defense_policies`（现在只有 `cn_datacenter`：off / monitor / enforce，种子是 monitor；**切 enforce 要过 `DomesticDatacenterGate`**，任何修改要写原因、重新认证并进审计）。类型与常量在 `service/defense_rules_types.go`，增删确认撤销在 `defense_rules.go`，决策在 `defense_decide.go`，编译签发在 `defense_compile.go`，签名密钥在 `defense_sign.go`（主密钥封存，AAD `node_defense_signing_key`，密钥丢了或主密钥换了不要静默重新生成，那会让所有节点拒收）。
- **编译 = 显式规则 + 策略前缀**：策略把国内机房（高把握）ASN 经 `ipintel.Table.Prefixes` 展开，豁免整段切掉；**每个候选封禁前缀都必须过 `FilterDenyPrefixes`，读豁免失败整次放弃、旧包保留**（宁可不封）。策略展开超过 `policyMaxPrefixes`（6 万）整个策略不下发（不下发半份；真实数据上展开 1259 条）；比 /12 宽的拆成 /12。内容哈希（规则含到期时间、策略模式与数据集版本、全部豁免前缀、签名密钥）相同且 6 小时内发过就不重发，超过 6 小时重发一次让节点上的剩余 TTL 重新对齐；内容变了才推进配置纪元，经会话 `SessionResponse.defense_rules`（`OutDefenseRules`，只发给协商了 defense_v1 的节点）下发。定时任务 `node:defense_publish`（1 分钟）与 `node:defense_decide`（5 分钟）。
- 决策（`defprofile.Decide` 纯函数 + `DecideDefense`）：只有评分进 severe 才自动处置；共享出口类（固网 / 移动 / 教育网）与内网不自动处置；L4 有效期按这个来源 30 天内被封次数 10 分钟 → 1 小时 → 24 小时，封过 3 次以上再提议 L5。限额：总开关或 L4 关了整轮不跑、24 小时窗口内事件不足 20 条不画像、取前 200 个来源、一轮最多新建 50 条、在途规则总数 2000、与豁免重叠的跳过；先封分数高的。自动规则不带操作者，审计动作 `node.defense_rule.auto`。
- 接口：`GET /v1/node-defense/rules`；`POST /v1/node-defense/rules`、`POST /v1/node-defense/rules/:id/confirm`、`DELETE /v1/node-defense/rules/:id`、`PUT /v1/node-defense/policy` 都要重新认证与幂等键（scope `node_defense_rule_create / confirm / revoke`、`node_defense_policy_update`）。新增审计动作要同步进前端 `security/logic.ts` 的 `ACTION_NAMES` 与资源类型。页面「节点防御 › 拦截规则」（`defense/RulesTab.tsx`、`RulesModals.tsx`、`rules.ts`），mock 在 `dev/mock/admin/defense-rules.ts`，与 Go 的校验同口径。
- 保留：`node_defense_rules` 永久保留（用户 2026-11-09 定「主要数据永久保存」；原来撤销或到期满 30 天清理，已删）。变异检查 `docs/node-defense/mutate-rules-panel.sh`（117 个，3 个等价变异在脚本注释里说明；`i-v4-exclude-end` 靠 `TestPrefixSetPrefixesMatchesEncode` 开头的单地址边界断言杀死——没有它时展开会一路生成几十亿条前缀、测试进程被系统杀掉），改编译、规则、决策、前缀展开前后都要重跑，不得有 SURVIVED；真实数据展开数量用 `IPINTEL_REAL_FILE=… go test -run TestPolicyExpansionRealDataset -v`。

## 前缀名单（Tor 出口、云厂商地址段，防御体系 DEF-307）
- 纯计算在 `internal/pkg/ipintel/lists.go`（`ParsePrefixList` / `ParseAWSRanges` / `ParseGCPRanges`、`PrefixSet`、`CheckListReplace`），拉取与存取在 `service/ip_lists.go`。**不是 ASN 表**：只回答「这个地址在不在名单里」，用来补 AS 名看不出来的机房和标出 Tor 出口，结果只进 `Classify` 的 `Input.Tor` / `Input.CloudList`，不直接生成封禁规则。
- 存取复用 `ip_intel_datasets / ip_intel_status`（`source` 为 `list_tor_exit / list_aws / list_gcp`，≤32 字符），没有新迁移；存的是规范化文本（`PrefixSet.Encode` 的 gzip），校验和是规范化明文的 SHA-256。`fetchConditional` 是 ASN 表与名单共用的条件请求。
- 守卫：严格解析（一行坏数据整份拒绝）、前缀不宽于 IPv4 /8、IPv6 /16、条目上限、合并后区间数有下限（`defaultIPLists` 里 Tor 300、AWS 1000、GCP 60，改了要同步 `TestDefaultIPListSources` 与 RESEARCH 的实测数字）、相对旧版缩水云名单 30% / Tor 60%；每个名单独立，一个失败不影响别的，旧数据保持不动；只留生效版与上一版，读不出来退回上一版。新增名单只要往 `defaultIPLists` 加一项并给解析器。
- 分类优先级：内网 → 扫描器 → **Tor 出口（`KindTor`，高把握，不自动处置）** → 厂商机房 → ip2region 机房 → **云名单命中（机房，中等把握，证据 `list:aws`）** → 教育 → 通用机房词 …。任务 `node:iplists_refresh` 每 6 小时；总览接口 `ip_lists`（没有数据为 `[]`）。变异检查 `docs/node-defense/mutate-lists.sh`（61 个），改这条链路前后都要重跑，不得有 SURVIVED。

## 源端口规律摘要（防御体系 DEF-308，迁移 00076）
- 节点在每个上报桶里多带三个计数（proto `DefenseBucket` 字段 10–12，可选；旧节点不报、旧面板忽略）：相邻两次失败连接的源端口比较了几对 `port_pairs`、其中相同 `port_same`、只大了 1～4 的 `port_seq`。只记比较结果，不记端口，摘要大小不随连接数增长。UDP 来源可伪造、不采样。
- 入账（`mergeDefenseBuckets`）不信任节点：n 个连接至多 n−1 对，same 不超过 pairs，seq 不超过 pairs−same，同键合并时各桶先各自夹再相加；库里 `node_defense_hourly` 有 `port_same + port_seq ≤ port_pairs` 的 CHECK。摘要只进小时汇总（`port_pairs / port_same / port_seq`），没有原始事件行表（00122 起）。
- 画像（`defprofile/score.go`）：窗口内累计后，固定端口（≥8 对且相同占 ≥80%，+15，证据 `port_fixed`）；固定不成立时顺序递增（≥20 对且占 ≥80%，+8，证据 `port_sequential`）。顺序门槛更高、分更小：Windows 与部分 Linux 客户端重连时也是顺序递增，只当佐证，认证成功过的来源照样 −60。采样的是走完 TCP 握手后失败的连接，纯 SYN 扫描到不了这里（那由 P5 的 nft 路径看）。证据文字由面板生成，前端不需要认识新证据码。
- 变异检查 `docs/node-defense/mutate-ports.sh`（68 个，全杀死）：改节点比较、入账规整、小时汇总或评分前后都要重跑，不得有 SURVIVED。

## 内核层端口扫描信号 syn_scan（防御体系 DEF-503）
- 场景编号 11 `syn_scan`（proto `DEFENSE_SCENARIO_SYN_SCAN`，只追加）：节点读 root 助手导出的 `scanners.json`，每个新被内核标记的来源发一条（一次标记 = 一条事件，不随被丢的包数增长）。面板侧要同步四处：`service.DefenseScenarioNames`、`defprofile.ScenarioSynScan`、前端 `logic.ts` 的标签与 mock，`wire/defense_scenarios_test.go` 钉住线格式、名字对照与画像常量三方一致（新增场景漏改任何一处都会失败）。
- 画像：有 `syn_scan` 记 80 分（证据 `syn_scan`，`synScanPoints`），单独就到 severe，即自动 L4 的门槛；认证成功过的来源仍 −60（总览来源排行本来就不含认证过的来源）、面板登录佐证 −30，共享出口类网络仍由 `defprofile.Decide` 拦下不自动处置。80 分刻意等于 severe 的下限：改门槛或分值要同步 `TestSynScanAloneIsSevere`。
- 决策入口：`DecideDefense` 原本只对「窗口内事件数 ≥ 20」的来源做画像；含 `syn_scan` 的来源不受这个门槛限制（`hasScenario`），否则一次标记永远进不了决策。`TestSynScanTriggersL4WithoutEventThresholdPG` 钉住。
- 变异检查 `docs/node-defense/mutate-fwbridge.sh` 里 `p-*` 开头的几条覆盖面板侧。

## ClientHello 指纹信号 scanner_fp（防御体系 DEF-601）
- 场景编号 12 `scanner_fp`（proto `DEFENSE_SCENARIO_SCANNER_FP`，只追加）：节点上 ClientHello 命中已知扫描工具指纹时发（规则与指纹表在 `pdnd/internal/tlsfp`，见 `pdnd-kernel.md`）。面板要同步的还是同样四处：`service.DefenseScenarioNames`、`defprofile.ScenarioScannerFP`、前端 `logic.ts` 标签与 mock，`wire/defense_scenarios_test.go` 三方对齐。
- 画像：有 `scanner_fp` 记 25 分（`scannerFPPoints`，证据 `scanner_fp`），单独只到 watch，不到自动处置档；次数不放大分值（一轮 nmap 会发几十个 ClientHello）；与握手层探测、多端口等叠加才往上走（三类叠加已到 severe）。它不计入 `probe_traffic`。指纹只说明「用了这类工具」，不说明这个来源做了什么，所以刻意比 `syn_scan` 的 80 分低得多。
- 变异检查 `docs/node-defense/mutate-fp.sh` 里 `n-*` 开头的几条覆盖面板侧。

## 外部情报灰名单（防御体系 DEF-602，迁移 00077，`service/defense_greylist.go`、`pkg/crowdsec`）
- 语义：公开扫描器 / 滥用名单与 CrowdSec 拦截器的决定编成规则包里的 `Grey` 规则（操作 3），节点把命中的来源放在 L2 / L3，**只降级、不封禁**。上限 L3 在三处各守一次：`crowdsec.Map`、`defrules` 编码校验、节点执行；`TestMapNeverExceedsL3`、`TestGreylistNeverProducesDenyPG` 守着。不要为灰名单加 L4+ 的路径。
- 策略键 `greylist`（`node_defense_policies`，off / monitor / enforce，缺省 off）经已有的 `PUT /v1/node-defense/policy` 开关（请求体 `key` 缺省或 `cn_datacenter` 是国内机房，`greylist` 是灰名单，其他值 400）；切 enforce 不需要误判回放闸门。**旧版节点不认识 Grey 操作，会整包拒收**：先升级节点，再开 monitor（节点只数「本来会降级」，规则带 `ReasonObserve`），观察后才 enforce。off 时规则包里没有任何 Grey 规则。
- 来源与配置：`defense.greylist.lists`（名称小写字母数字下划线 1～24 位、https 地址、级别 2 或 3，最多 8 个，写在配置文件）；`defense.greylist.crowdsec.url`（配置文件）与拦截器密钥（只能走环境变量 `PANDORA_DEFENSE_GREYLIST_CROWDSEC_API_KEY` / `_FILE`，写进配置文件启动即拒）要么都配要么都不配；`wire.go` 里 `UseGreylist` 配置不合法直接启动失败。名单沿用前缀名单的拉取、严格解析与缩水守卫（`greyListMinRows=20`、`greyListMaxShrink=0.6`），名单名带 `grey_` 前缀，不参与 Tor / 云分类（`ListHits` 跳过 `Grey != 0`）。
- CrowdSec：`GET /v1/decisions/stream?startup=…&scopes=ip,range`，头 `X-Api-Key`；第一次、出错之后、每 6 小时（`crowdsecFullResync`）用 `startup=true` 拿全量，失败只记状态不清空已有集合；任务 `node:crowdsec_sync` 每分钟一次。映射：ban 且场景含 scan / prob / crawl / enumerat → L3，其余一律 L2；国家 / AS 范围、模拟决定、剩余 <60s、过宽范围（IPv4 <16、IPv6 <32）忽略；到期按 24h 封顶；内存集合上限 10 万。
- 编译：候选 = 公开名单（按配置顺序）+ CrowdSec，同前缀留高级别（平手留先到的），内网 / 非全局地址静默忽略，前缀下限 IPv4 /16、IPv6 /32；单包最多 `greyMaxRules=30000`，超出按（级别高、名单先列、地址）截断并在摘要里提示；每条候选都要过 `FilterDenyPrefixes`（自家服务器、人工豁免、最近认证成功的来源），读豁免失败整次放弃；规则 id 从 `2<<40` 起、TTL 12h（`greyRuleTTL`，每次编译重新断言）、原因 5 公开名单 / 6 CrowdSec。去重哈希含模式、前缀、级别与原因——改了名单级别或模式必须出新包（`TestGreylistPublishNotStalePG`）。
- `GreylistStatus` 给后台页用（策略、灰名单名单状态、CrowdSec 条数 / 丢弃数 / 最近同步 / 最近错误，不含密钥）；后台页面还没做（DEF-701）。
- 变异检查 `docs/node-defense/mutate-greylist.sh`（170 个，两个等价变异的理由写在脚本头）不得有 SURVIVED；改了灰名单的收集、编译、映射、客户端或线格式前后都要重跑。

## 灰名单计数与后台页（防御体系 DEF-701，迁移 00078）
- 节点上报 `grey_applied`（灰名单命中后真的抬了分数的次数）与 `would_grey`（灰名单策略在 monitor 时「本来会降级」的次数）：proto `DefenseStats` 字段 20 / 21 → `core.DefenseStats` → `node_defense_status` 两列（节点自本次启动起的累计值，每次整行覆盖）→ 规则页 `nodes[].grey_applied / would_grey`。monitor 阶段靠 `would_grey` 判断灰名单会不会误降级真实用户，不要删。
- 节点上报内核层（root 助手 + nft）状态 `kernel_fw` 与端口扫描标记累计数 `kernel_fw_scan_flags`：proto `DefenseStats` 字段 22 / 23 → `core.DefenseStats` → `node_defense_status` 两列（迁移 00082）→ 总览 `servers[].kernel_fw / kernel_fw_scan_flags`。状态码是节点与面板之间的契约，定义在 `pdnd/kernel/defense_fw_run.go` 的 `FWState*`（off / idle / ok / truncated / helper_error / no_helper / no_snapshot，由 `fwBridge.state` 按严重程度归类：写不了文件 > 助手应用失败 > 放行名单被截断 > 还没有快照），面板入库时 `kernelFWCode` 只认这些码、其余存成 `unknown`（节点自报，不把任意文字写进库），空串 = 旧节点没报，页面显示「—」。前端文案在 `screens/defense/logic.ts` 的 `kernelFWView`，新增状态码要三处同改（节点常量、面板白名单、前端文案）；`defense_fw_state_test.go` 对每个码有用例，变异过 6 个。
- `GET /v1/node-defense/rules` 多了 `greylist`（`mode / revision / note / updated_at / rules / lists[] / crowdsec{}`，来自 `GreylistStatus`，不含密钥）；`rules` = 规则包总数 − 手工 − 自动 − 策略，不会为负。`PUT /v1/node-defense/policy` 请求体的 `key` 缺省是国内机房策略，`greylist` 是灰名单策略（前端 `buildPolicyBody(form, current, 'greylist')`）。
- 页面「节点防御 › 拦截规则」多了「外部情报灰名单」卡片（模式标签、一句话摘要、CrowdSec 同步状态、名单状态表）与节点表的「灰名单 降级 / 本来会降级」列；弹窗 `RulesModals.tsx` 的 `PolicyDialog` 国内机房与灰名单共用，灰名单没有误判回放门禁，但提示「先升级节点再开」。mock 在 `dev/mock/admin/defense-rules.ts`（`greyPolicy`），`tests/mock-admin-defense-rules.test.ts` 守着与 Go 同口径。

## 节点防御告警（防御体系 DEF-702，`service/defense_alerts.go`、迁移 00079）
- 评估任务 `node:defense_alerts` 每分钟跑：读 `node_defense_status`（每台服务器最近一份上报）与 `node_defense_hourly` 的每小时合计，产出四类告警——断路器触发、规则包被拒收（扣掉断路器拦下的）、防御层熄火、来源事件激增（上一整点小时 ≥1000 条且 ≥ 前 24 小时每小时平均的 10 倍，平均为 0 时只看绝对下限；前 24 小时至少 6 个有数据的小时才评估）。上报超过 15 分钟的节点视为失联，前三条不再触发。
- 判定是纯函数 `defenseAlerts(rows, hours, now)`，`EvaluateDefenseAlerts` 只负责读库与发送；一条发送失败不挡其他条，返回第一个错误。没装配 `UseDefenseAlerts` 时什么都不做（不读库）。
- 去重键 `breaker|rejected:<服务器>:<节点启动 id>:<累计数>`、`tripped:<服务器>:<节点启动 id>`、`surge:<小时>`：状态不变不重发，节点重启或计数增加是新的一次。键长度上界（服务器 UUID + 64 位启动 id + 计数）要留在 notify 的 150 字以内，加字段前先算。
- 投递走 notify 的 `NotifyAdminsDefense`（模板 `admin.defense_alert`，迁移 00079 种子与 `registry.go` 逐字一致）：没有后台开关，配了管理员群组就发；变量只有 title / server / detail / advice，都按字数截断（60 / 80 / 300 / 300），不关某个用户（`writeAdminNotice` 的白名单里已加这个模板）。
- 处置写在 `panel/deploy/RUNBOOK.md` 第 18 章（含回滚到仅观察或关闭的四步）。变异检查 `docs/node-defense/mutate-alerts.sh`（47 个）不得有 SURVIVED。内核层助手故障目前没有上报字段，评估不到，手册里写明靠 systemd 自查。

## 防御开关与修改原因（防御体系 DEF-701-a，迁移 00080）
- `node_defense_settings` 是单行表（`id boolean CHECK (id)`），存总开关与 L2–L5 的期望档位 + 修订号 + `updated_by` + `note`。`note` 是**最近一次修改的原因**，选填（11-10 后台重做第五批起；此前必填）、trim 后最多 200 个 rune（`defenseRuleNoteMax`，与规则备注、策略原因同口径），没填存空串，后台显示「还没有记录原因」。
- `PUT /v1/node-defense/settings`（幂等 + `node_defense_settings`）整份替换五项并带 `note`；任一取值非法或原因超长都整份 422 并按字段指出，**在碰库之前**（handler 测试断言这一点）。内容没变时既不推进修订号也不写审计——原因只在真改动时有意义。
- 审计数据用 `reason` 键而不是 `note`：`audit/repo.selectRecords` 把 `data->>'reason'` 当「原因」列直接显示，`note` 只进展开详情。策略更新（`defense_rules.go`）与开关更新（`defense_settings.go`）都写 `reason`，改这两处时别写回 `note`。历史策略审计行是旧的 `note` 键，列表里看不到原因，只能展开。
- 前端 `defense/SettingsTab.tsx` 的「修改原因」卡片与 `logic.ts` 的 `buildSettingsBody(f, note)` 一一对应（`{ok, body} | {ok, errors}`，形状同 `buildPolicyBody`）；本地校验不过就不开确认框，直接在字段上报错。`NOTE_MAX` 在 `logic.ts` 定义，`rules.ts` 重新导出供既有引用。mock 在 `dev/mock/admin/defense.ts`，会把原因写进 `recordAdminAudit(..., reason)`。

## 防御开关按权限组覆盖（防御体系 DEF-701-b，迁移 00081）
- 「节点组」在本项目里落地为权限组（`node_pool_members`）：服务器表没有分组字段，而一台服务器上常挂多个池的节点。一台服务器挂多个池时逐级取最保守的一档（与 pdnd 的 `defense_panel.go`「多面板取最保守」同一规则），实现在 `repo.EffectiveDefense` 那一条 SQL 的 `min` 聚合里，不要在 Go 里再写一遍。
- 所有开关行（全局 `node_defense_settings` 与每个 `node_defense_group_settings`）共用序列 `node_defense_settings_push_seq`，`push_revision` 只增不减。**节点的 `applied_revision` 认的是 `push_revision`，不是 `revision`**：`revision` 只是后台显示的「第 N 版」。加 / 改 / 撤覆盖都必须经 `BumpDefenseGroupRevision`（它同时推进全局那一行的 `push_revision`），否则撤覆盖会让有效修订号倒退、会话层的「只发更大的」把真实变化挡掉。
- 下发改成按服务器：`SessionBackend` 若实现 `DefenseSettingsForBackend` 就用 `DefenseSettingsFor(ctx, serverID)`；只实现旧的 `DefenseSettingsBackend` 时退回全局（对没覆盖的服务器是正确答案）。新增下发路径时别绕开这个接口。
- 接口 `GET/PUT /v1/node-defense/groups`、`DELETE /v1/node-defense/groups/:pool_id`：读要登录，写与撤都要 `Idempotency` + 原因（选填，≤200 字；撤销没有请求体时按空处理）。前端调 `DELETE` 也必须带幂等键，漏了会被 400 挡下（曾经就是这样显示的「撤销没反应」）。
- 总览的 `servers[]` 带 `pools` / `desired_mode` / `desired_levels`（这台服务器覆盖后的有效档位），前端 `serverSync` 用 `desiredFor` 判断「待应用」，不要退回全局开关比较。

## 用户详情防御视图与写操作的原因（防御体系 DEF-701-c；原因 11-10 起选填）
- `Service.UserDefense(ctx, ips)`（`service/defense_user_view.go`）回答「这个账号用过的 IP 在节点上被怎么判过」：来源键 IPv4 /32、IPv6 /64（`defenseSourceKey`），去重、上限 `UserDefenseMaxIPs`=50，每条带画像（复用 `ProfileSources`）、归类（`ClassifySource`）、生效中规则（级别 + 到期）、30 天事件合计与最近出现。被封与高分排前。任何一段读失败都降级成「没有数据」并记日志，不让画像请求失败。
- **按 IP 查，不按用户查**：返回的只有 IP 上的事实，不含任何账号身份。别往里加「这个 IP 上还有哪些账号」——共享出口背后是别人；只保留「N 个账号登录过」这种计数（画像里已有的 `panel_shared` 就是这条线）。
- identity 侧只经 `OpsDefense` 窄接口（`app/adapters.go` 的 `opsDefenseAdapter`）调用，`UserProfile.Defense` 原样透传；没装配时 `sources` 是空数组而不是 null（前端 schema 要求数组）。
- 事件合计的坑：库里的 `host(source)` 对 IPv6 **不带掩码**，而来源键是 `/64`。`repo.DefenseSourceTotals` 回的键要用 `sourceTotalsKey` 转回前缀地址再查，否则 IPv6 的 `events` 永远是 0。这一条曾经真的错过一次（SQL 里还多打过一个逗号，整条查询静默失败）。
- 前端在 `admin/screens/users/RiskTab.tsx`（「最近使用的 IP」之后）与 `users/defense.ts`（展示口径：`defenseKindText` / `defenseRiskText` / `defenseRuleText` / `defenseUntilText`）。到期时间是**往前**算的，`core/format.ts` 的 `relativeTime` 只往后看，不要混用。归类与档位的名字要与 `screens/defense` 一致（两处各留一份映射，别跨页 import）。
- **写操作都收原因，但选填**（11-10 后台重做第五批，用户定「原因只在涉钱处必填」；此前按设计文档 §6「配置误操作」必填）：开关、池覆盖、策略、新建规则、确认 L5、驳回 / 撤销规则、增 / 删豁免，全部 `requireDefenseReason`（`defense_rules_types.go`：trim 后 ≤200 rune，空串放行）或同口径的内联校验，原因进审计的 `reason` 键（审计列表「原因」列读的就是它，没填就是空串，审计照写）。新增任何影响真实流量的写接口时照这个办：`Idempotency` + 原因字段 + 审计。
- 「没改动就不写审计」不算违反上一条：开关、池覆盖、策略在内容与现状相同时直接回现值、不推进修订号。判据是「有没有改动」，不是「有没有带原因」。
- 删豁免的审计同时带 `added_note`（当初登记的备注）与 `reason`（这次删的原因），两个键别合并。

## 订阅伪装域名（`node_cover_hosts`，迁移 00084，2026-11-03）
- 表属 node 模块：`address`（IPv4 或 IPv6 字面量，主键，写入取规范小写、IPv4 映射写法按 IPv4）→ `cover_host`（小写点分域名；迁移 00094 起在每个地址族里唯一，同一域名可各挂一个 IPv4 与一个 IPv6，部分唯一索引 `node_cover_hosts_cover_v4_key` / `_v6_key`），库里 CHECK 与 `service/covers.go` 的校验同口径（改一边改另一边）。伪装域名挂在入口地址上，节点与中转线路按各自 `server_host` 共用，不动 `nodes`、`node_relays` 的写路径。IPv6 行只给私有 DoH 的 AAAA 用：订阅线路按 `Node.Host`（IPv4）匹配，v6 行不会改写任何节点的 server。
- 后台接口：`GET /v1/node-cover-hosts`、`PUT|DELETE /v1/node-cover-hosts/:address`（改与删要重认证；审计 `node.cover_host_put` / `node.cover_host_delete`）。前端在「节点与服务器 › 订阅下发」页的「伪装域名」卡（见 `screens-admin-nodes-routing.md`）。
- 读：`Service.CoverHosts` 给 subscription 的 `NodeSource`；不经线路缓存、也不推纪元，订阅侧自己快照 30 秒。订阅怎么用见 `subscription-render.md`「伪装域名与私有 DoH」。
- 单元的写在同一个事务里时，唯一冲突会让事务作废（测试共用事务时把冲突用例放最后，见 `service/covers_pg_test.go`）。

## 节点端：只换分流不重建入站（2026-11-03）
- `pdnd/node/config_apply.go` 的 `applyConfigOnce`：节点已在服务、节点类型没变、新旧配置去掉分流键（`outbounds`、`routes`、`final`）后规范序列化相同（`routingOnlyChange`）→ 只调内核 `SetRouting` 热换分流，不重建入站（在线连接不断、用户表不动、不重装名单）。`Core` 接口新增 `SetRouting`（`ScopedCore` 加前缀转给内核；内核原来就有，整份 `Build` 校验通过才换，被拒时旧分流原样保留）。其余任何键变了（端口、协议参数、证书、限速等）仍整代重建。
- 分流被拒走原有的坏版本台账（旧配置继续服务、按退避重试，重试不会重建入站）。动机：2026-11-03 实测在后台改一条路由，节点日志出现「入站已就绪」（入站被重建），在线用户会瞬间重连。守卫：`node/config_routing_hot_test.go`。

## 节点侧使用与扫描关联（V-73，迁移 00090，2026-11-04）
- 2026-11-12 起表与读接口（`DeviceHolders`、`AccountUsage`、`RuleFacts`）都在 usage 模块（`usage/service/profile.go`）；node 只留 `ScannerSources`（`service/scanner_sources.go`，从防御小时汇总挑扫描类来源，守卫 `TestScannerSourcesPG`），app 的 `guardNode` 把它传给 `usage.RuleFacts`，节点名经 `NodeLabels` 补。下面是口径，文件位置以 usage 为准。
- `node_usage_daily`（日、节点、订阅、设备键 HMAC 摘要；首次/最近在线、刷新次数）给 `node_alive_ips` 补上历史，保留 90 天（`UsageRetentionDays`，`RetentionTables` 末尾；表不是追加写，清理走普通分批 DELETE）。`IngestOnline` 在写完 alive 之后顺带写它，节奏同 `aliveRefresh`（2 分钟内不重写），失败只记警告不挡上报。一天按北京时间（`usageLoc`，和 guard 的每日拉取同口径）。
- 读接口在 `service/usage.go`，给防御中心用：`DeviceHolders(ip, days)`（现算该来源的设备键摘要去反查订阅，**只有 IP → 订阅这个方向**，摘要不能还原成 IP）、`AccountUsage(subIDs, days)`（每日设备数、节点数、流量〔`node_user_traffic_hourly`，北京时间分天〕，各节点分布）、`RuleFacts`（近 7 天：每订阅「一天 ≥10 个不同设备键」的天数、设备键被 ≥3 个订阅共用、扫描关联）。扫描关联 = 防御小时汇总里近 7 天出现过场景 9/11/12（多端口、内核端口扫描、扫描工具指纹）且 ≥3 条事件的来源，现算摘要去在线历史里找哪些订阅用过；握手失败、认证失败这类场景真用户也会触发，不用来关联账号（`TestAccountUsageAndRuleFactsPG` 钉住，做过变异：把场景 3 加进去会变红）。
- 设备键就是来源地址（IPv4 按地址、IPv6 按 /64），手机换网会增加，公司出口会被多个账号共用，所以这些信号都只是弱信号，规则分低且不算强证据。
- 服务器 DDNS 域名（11-05，迁移 00104，用户定家宽一律用域名）：`servers.ddns_host`（后台录入，节点通道不碰；库里 CHECK 小写域名至少两段）。自家基础设施防御豁免（`loadExemptions`、`ExemptionOverview`）经 `service/ddns.go` 的 `infraAddrs`：填了域名的按域名现解析（系统解析器、3 秒超时、进程内缓存 5 分钟，失败也缓存），解析不出来才退回库里记的 IP；没填的照旧。接入时回填的 `public_ipv4` 对家宽会过期，所以不再当家宽的依据。后台服务器编辑框多「动态域名」，详情侧栏显示。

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
