---
paths:
  - "panel/internal/module/node/channel/**"
  - "panel/internal/module/node/grpc/**"
  - "panel/internal/module/node/wire/**"
  - "panel/internal/module/node/service/session*"
  - "panel/internal/module/node/service/instance*"
  - "panel/internal/module/node/service/capabilities*"
  - "panel/internal/module/node/service/channel*"
  - "panel/internal/module/node/service/enroll*"
  - "panel/internal/module/node/service/identity*"
  - "panel/internal/module/node/service/bootstrap*"
  - "panel/internal/module/node/service/hy2_hop*"
  - "panel/internal/module/node/service/heartbeat*"
  - "panel/internal/module/node/service/diagnostics*"
  - "panel/internal/module/node/repo/beat*"
  - "panel/internal/module/node/repo/instance*"
  - "panel/internal/module/node/repo/session*"
  - "panel/internal/module/node/repo/diagnostics*"
  - "panel/internal/module/node/repo/identity*"
  - "panel/internal/module/node/handler/identity*"
---

# 节点模块：通道、多实例接入、会话与心跳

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
- **每台机器自己的节点状态**（2026-11-10，迁移 00131 `server_instance_nodes`，主键（实例, 节点），两个外键都 CASCADE）：带实例号的心跳（`RecordHeartbeat`）与配置回执（`RecordConfigAck`）在写服务器合并的那份之前，先写这台机器自己那行（心跳的那份在 `repo.RecordBeat` 的 `inst_nodes` 一段：只取这台服务器名下的节点，状态与原因没变不写；`MarkInstanceConfigApplied` / `MarkInstanceConfigFailed`，口径同服务器级）。`repo.SetNodeServer`（绑定、改绑、解绑）同一处删掉这个节点的全部实例行（上一台报的不算数）。`RecordHello`（主机器与加进来的机器都算）另按 Hello 自报的已应用摘要补写这台机器那一行（`MarkInstanceConfigsReported`，一条语句；失败记录只在失败的正是自报那一版时作废）：会话层把自报摘要当作已下发、不会再有回执，不补写这台机器会一直「配置落后」（2026-11-19）。服务器级合并的那份仍只认回执。守卫 `TestHelloAppliedFillsInstancePG`。后台机器列表每台带 `nodes`（`InstanceNodeSummary`：期望 = 下发文档里的节点 + 生成失败被跳过的，期望摘要与 `ConfigLaggingCount` 同一来源 `serverConfigsWithSkips`；装不上只数失败的正是期望那一版的；纯函数 `summarizeInstanceNodes`）。守卫：`instance_nodes_test.go`、`instance_nodes_pg_test.go`（删掉解绑清理会变红，2026-11-10 验证过）。
- **每台机器的可选能力说明**（2026-11-13 批 5.3，`service/capabilities.go`）：机器列表每台在线机器带 `capabilities`（`[{code,label,supported,reason}]`，离线为空数组、不猜）：`nodeCapabilities` 一张表列防御层、在线升级、端口跳跃、名单增量、访问留证，再加 DNS 托管商清单（`dns_providers`，看 `SessionTransportFacts.DNSKnown`，即 Hello 带没带 `dns_providers_v1`）；不支持的写原因与影响，访问留证在面板没开时原因写面板。能力名、中文名与原因只在这张表；协商口径不变（`newSession`）。新增 `panelFeatures` 里的能力要同时登记，守卫 `TestCapabilitiesCoverPanelFeatures`；另有 `TestCapabilitiesOf`、`TestTransportFactsCarryCapabilities`（2026-11-13 四处变异都变红）。
- **每台机器的出站组健康**（pdnd 批 3b，`service/session_groups.go`）：心跳 `NodeRuntime.OutboundGroups` 由 `HandleHeartbeat` 存进会话内存（`Session.groups`，持 mu，每拍整份替换；只留会话名单表 `s.nodes` 里有的节点，组名与成员名 1–64 字节，单拍至多 512 条），经 `SessionTransportFacts.OutboundGroups` 给机器列表 `outbound_groups`（`[{node_id,group,member,up}]`，离线为空数组）。不落库、不进 `RecordBeat` 那条语句、不参与下发判断。守卫 `session_groups_test.go`、`wire/convert_test.go` 的 `TestHeartbeatFromProtoOutboundGroups`。
- **刻意没动**：流量仍按服务器记；节点列表、详情、下发判断仍读服务器合并的那份（`nodes` 上的运行状态与回执，多台同时上报时最后写的为准）；指标曲线、实例级告警、按实例升级都是后续批次。守卫：`server_instances_pg_test.go`、`session_instances_test.go`。
## 心跳与配置回执
- 服务器心跳在 `servers.last_heartbeat_at`；后台失联 `NodeStaleAfter`（90s，`service/node_types.go`）。`RecordHeartbeat` 每拍写服务器心跳（离线→在线翻转与下发判定靠它），机器（实例）心跳只在库里的值旧过 `instanceBeatGrain`（45 秒）时写（只给机器列表判在线，最旧约 75 秒仍在 90 秒内），节点 `runtime_status` 只在变化时写（`service/session_store.go`）。
- **一拍心跳一条语句**：`RecordHeartbeat(ctx, serverID, nodes, metrics, at)` 把服务器心跳、实例心跳、这台机器自己的节点状态、`nodes` 上合并的状态、机器指标点交给 `repo.RecordBeat`（`repo/beat.go`），各是同一条语句里的一个写 CTE，一次往返、一次提交。写 CTE 看同一份快照、互不依赖；任何一项失败整拍都不落，下一拍再写。守卫 `service/heartbeat_stmt_pg_test.go` 用 `reqstats` 钉住每拍 1 条 SQL，往心跳里加东西要加进这条语句，不要另发一条。
- 配置回执 `RecordConfigAck`：`switched`/`health_passed` 写 `applied_config_*` 并清 `apply_failed_*`；`failed` 只写失败台账，已应用版本不动。
- 接入时回填服务器公网 IP 与地区的口径在 `module-node-inventory.md`「服务状态与运行态」。

## 并发与单进程假设
- `Sessions` 的纪元轮次、`MinRoundGap`（缺省 1s）合并推送；发送队列满则 `ErrSessionOverflow` 断流重连。一拍心跳的写已合成一条语句（见上文「一拍心跳一条语句」）；跨服务器的心跳合批写、PG LISTEN 纪元、多实例分流尚未做：会话状态在进程内，按单 `serve` 实例设计。
- 全量名单按 `UsersChunkSize`（500 人，一块编码后不到 32 KB）分块，发送循环逐块现转现发（`grpc/control_convert.go` 的 `usersFullChunks`），不要改回先转整份再发：gRPC 发送缓冲 32 KB 以上直接占 1 MB 一档，几百条流同时发全量就是几百 MB 的瞬时内存（守卫 `TestUsersFullChunkFitsSendBuffer`）。增量上限是另一个常量 `UsersDeltaMax`（5000），增量不分块。
- 建流对齐合批（`service/session_align.go`）：同一时段到达的建流共用一次 `ServerConfigs` + `Rosters`，批串行（同时只有一批读库）、一批一对序号（先配置后名单）；批的 ctx 用 `context.WithoutCancel` 派生，单条流断开不连累同批。`AlignTimeout`（缺省 10s）既是等待者的总时限（到期 `ErrAlignBusy`）也是一批读库的时限；没有并发数参数，不要再加逐流的对齐读。
## 批 3 节点诊断观测
- `Sessions.Diagnostics` 只读匿名聚合当前未结束会话的协商能力、实际传输、配置/名单计算序号最大值（不是节点已应用代次），逐会话锁，不持 manager 锁获取 session 锁。
- 名单诊断起点是不同版本出队（`rosterState.sentAt`），同版本重发不重置；成功回执只有匹配当前 sent 版本才记最近一次耗时，不改既有确认/重发业务行为。不是从用户操作起算的端到端同步延迟；没有可关联回执显示 unknown。
- 流量只记本会话面板接收时间；协议没有节点采样时间戳，不能算端到端上报延迟，不加协议字段、不升级节点。
- `ServerDiagnostics` 由 node repo 一次聚合就绪/失联/排空/退役/无有效接入身份；身份使用 active 且未过期，与 HasActiveIdentity 一致。业务状态、观测状态、身份资格分别展示。

> 从 `module-node.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-node.md`。
