---
paths:
  - "pdnd/node/**"
  - "pdnd/panel/**"
  - "pdnd/release/acceptancepanel/**"
  - "pdnd/main.go"
  - "pdnd/panels.go"
  - "pdnd/tenants.go"
  - "pdnd/addpanel.go"
  - "pdnd/buildinfo.go"
  - "pdnd/core/scoped.go"
  - "pdnd/release/pandora-native*.service"
  - "panel/internal/module/node/service/pdnd_install.sh.tmpl"
  - "proto/pandora/node/**"
---

# 节点端与面板的闭环（pdnd/node、pdnd/panel）

> 证书申请在 `pdnd-node-certs.md`、在线升级在 `pdnd-node-upgrade.md`、防御层上报与开关与安装器在 `pdnd-node-defense.md`，各按路径单独加载。




通道搬的是一条双向会话流（`proto/pandora/node/v1/node.proto`，设计见 `docs/architecture.md` 第 11 节）：
`EnrollmentService.Enroll` 一次性接入换客户端证书，`ControlService.Session` 是 mTLS 长连接会话。
一台服务器一个身份、一条会话，名下多个节点（入站）在同一条流里。
一个节点进程可以同时接多个面板（多机场共用一台机器）：每个面板各有一个身份、一条会话，见下「多面板」。
2026-11-09 起同一条会话可以走三种传输互备（gRPC、WebSocket、HTTPS 长轮询），见下「三条通道互备」。

主、额外面板共用 `sessionFeatures`，均声明 `panel.FeatureHy2Hop`（`hy2_hop`）；`upgrade_v1` 仍只由有升级器的主面板声明。`hy2_hop_hello_test.go` 用真 mTLS / gRPC 收取两类会话的 protobuf Hello。

## 三条通道互备（pdnd/panel/transport*.go、session.go）

- 线格式不变：三条通道搬同一套 `SessionRequest` / `SessionResponse`；gRPC 是原来的双向流；WebSocket 与 HTTPS 用 `nodeapi/framing` 的帧
  （1 字节种类 + 4 字节大端长度 + protobuf；状态帧 = 2 字节码 + 原因，码表与面板 `wire.Code` 一致）。面板侧路径与头名写死在 `transport.go`
  （`/pandora/node/v1/ws/session`、`/ws/enroll`、`/enroll`、`/poll/{open,send,recv,close}`、`X-Pandora-Session`），与 `panel/internal/module/node/channel/server.go` 两边一起改。
- 抽象：`transport`（`Kind` / `Open(ctx, requestID) wireStream` / `Probe(ctx)`）与 `wireStream`（`Send` / `Recv` / `Close`）。会话层 `runStream` 只认它们；
  身份失效由各实现翻成 `errReenrollRequired`（gRPC 看 PermissionDenied + trailer，帧通道看状态码 `CodeReenroll`），其余结束原因原样返回。`helloSendError` 对三种流同样：Send 回 io.EOF 就再 Recv 一次拿真实原因。
- WebSocket（`transport_ws.go`）：外层 wss（直连钉面板 CA 并出示客户端证书；`Channel.ViaCDN` 为真时按系统根验通信域名、不出示证书，CDN 只见密文），
  帧内再跑一层 TLS 1.3 + 客户端证书（`Identity.ClientTLSConfig(<通道主机>)`，面板内层证书的 SAN 带通信域名），身份永远是内层 mTLS。
- HTTPS 长轮询（`transport_https.go`）：外层 mTLS 直连、不经 CDN；第一次 Send（Hello）才 `open` 换会话号，之后 `send` 一帧一请求、`recv` 最长挂 25 秒（空体就再挂）、`Close` 尽力 `close`。非 2xx 响应体里的状态帧翻成错误；`X-Pandora-Reenroll: required` 也认。还没拿到会话号时 `Recv` 直接回 `io.EOF`，不等：收包 goroutine 在 Hello 发成之后才起，走到这里只会是 open 失败后 `helloSendError` 再读一次；以前在这里等会话号，面板重启时 open 回 EOF 就死锁、进程不重启永不重连（11-13 线上一台节点，守卫 `TestSessionHTTPSOpenEOFReconnects`）。
- 切换规则（`Run` / `noteStreamEnd`）：按优先序 `order` 用通道；同一条通道连续 `switchAfterFailures`（2）条流拿不到 Welcome 就换下一条配置了地址的通道（绕回；退避不复位）；拿到 Welcome 清计数。
  在备用通道上每 `primaryProbeEvery`（10 分钟）`Probe` 一次优先序第一的通道（计时记在会话的 `probeAt` 上：备用通道上的流断了又在备用通道上重建，不清零重计；回到优先通道时清零。2026-11-12 B13，原来按流计时，面板一要求重连就推迟一整个周期，演练里解封后约 18 分钟才回 gRPC；守卫 `TestSessionPrimaryProbeSurvivesBackupReconnect`），探通就以 `errPrimaryBack` 结束这条流并立刻在优先通道上重建（不等退避；与 TASKS 里「等自然断流再切回」不同，是实现时定的：重建只是一次 Hello 对齐，代价小）。
- 优先序：缺省 `grpc, websocket, https`；`Welcome.transport_policy` 非空就换成面板给的（缺的补在末尾），当前这条流不断，并落盘 `PolicyFile`（主面板 `<cache_dir>/transport.json`，其余 `<cache_dir>/panels/<名>/transport.json`）；启动先读它，面板不可达时也按上次优先序试。测试可用 `SessionOptions.TransportOrder` 覆盖。
  `Hello.transport` 自报本条流走的通道，面板后台据此显示「经 gRPC / WebSocket / HTTPS 轮询」。
- 配置：`panel.channels` / `panels[].channels` 是一个串 `ws=<host:port>,https=<host:port>`（`wscdn=` 表示 WebSocket 经 CDN；缺省端口 9444；`panel.ParseChannels` / `FormatChannels`），空即只有 gRPC；
  `enroll` / `add-panel` 有 `--channel`，安装器 `--channel` 写进 `config.json`（旧配置没有 `channels` 键时紧挨 `address` 前插一个）。
- 接入（`enroll_channel.go`）：gRPC 接入失败依次经 `Channels` 里的 HTTPS（POST 一帧）、WebSocket（内层只验面板的 TLS）接入，同一个 request_id，三条路都按 CA 指纹钉住面板、握手不过令牌不发出。
- 测试：`panel/transport_test.go` 用 `transport_fake_test.go` 的假通道服务（真 TLS 监听，WebSocket 内层 mTLS、长轮询、两种接入）与按地址分发的 `routeDialer`；`release/acceptancepanel/channel.go` 按契约独立实现同一套（`-channel-listen`、`-transport-order`，状态里 `transports` 按 Hello.transport 计数），`runtime-acceptance.sh` 加了「gRPC 地址不通 → 经 ws / https 接上」两轮；`nodesim --channel` / `--transport`。

## 分层

- `panel/` 只管协议与线格式，不做编排：接入（`enroll.go`）、身份目录（`identity.go`）、会话（`session.go`）。
  会话收到的配置、名单、流量回执经 `Events()` 交给编排层；编排层要发的心跳、流量、在线、回执经 `Send*` 交回来。
- `node/` 是编排，只认 `core.Core` 抽象，发布物里背后只有 NativeCore（`kernel.NativeCore`），测试里换成 fake。
  NativeCore 要提供的能力（整代装入站 `ApplyInbound` / `ApplyInboundWithUsers`、就绪探测 `InboundReady`、入站归属 `SetInboundOwner`）都是 `core.Core` 接口本身的方法，编排层不做可选接口断言；fake 实现完整接口（`node/fixture_test.go` 的 `fakeKernel`）。
- `release/acceptancepanel` 按面板契约独立实现 CA 指纹、证书签发与会话规则，刻意不 import `pdnd/panel`：
  夹具借用被测代码，两边一起错时验收照样变绿。只有它的 `main_test.go` 可以用 `pdnd/panel` 对打。

## 接入与身份

- `pandora-native enroll --panel <host:port> --ca-sha256 sha256:<hex> --token-file <文件>`（或 `--token-stdin`）；
  不接受命令行明文令牌。CA 指纹是 `sha256:` + 小写 hex(SHA-256(CA 证书 SPKI DER))。
- 接入时 TLS 只信指纹匹配的那张 CA（`verifyPinnedChain`：链里找 IsCA 且指纹相等的证书，再只用它验叶子的主机名与 serverAuth）；
  不过就中止握手，令牌不发出（`TestEnrollRejectsWrongFingerprint`、`TestEnrollRejectsWrongHost`）。
- 私钥本地生成（P-256），不出机器。接入日志 `enroll.json`（request_id + 私钥 + 令牌哈希）在发请求之前落盘，
  崩溃或回包丢失后同令牌重跑沿用同一 request_id（`TestEnrollRetryReusesRequestID`）。
- 身份目录（缺省 `/var/lib/pandora-native/identity/`）：`ca.pem cert.pem key.pem server_id`，文件 0600、目录 0700。
  整套替换走 `next/` + `ready` 标记再逐个 rename（`stageAndPromote`），`LoadIdentity` 先补完或丢弃半截的 `next/`。
  不要另开写这几个文件的路径。目录须属运行用户（systemd 的 StateDirectory 会把 `/var/lib/pandora-native` 整个改给 `pandora`）。
- 证书剩余不到 10 天在会话里续期（RenewRequest → Certificate）：新私钥在内存里等证书到了再一起落盘；
  每条新流新建 ClientConn，下一条流就用新证书。

## 会话

- 第一条发 Hello（agent_version、二进制摘要、features、HostInfo、各节点已应用的配置摘要与名单版本），第一条收必须是 Welcome
  （Welcome 之前收到 Tombstone 也认）；Welcome 之前 `Send*` 一律返回 false。
- 每条流带 metadata `x-request-id`（新 UUID；帧通道放 HTTP 头 `X-Request-ID`）。发送队列有界，满了就断流重连，不阻塞主循环。
- 断线全抖动退避 1s–30s，拿到过 Welcome 的流结束后复位。`Command.reconnect` 按 in_ms + [0, jitter_ms) 重连；
  Tombstone（或建流被拒并带重新接入 trailer）后 `Run` 返回 `ErrTombstoned`、不再重连；`Server.stopAllForTombstone` 立刻停掉全部入站并删掉落盘缓存，重启也不靠缓存恢复（用户 10-13 定）。
- UsersFull 分块在 `panel/` 里收齐（`usersAssembler`），不全就回 `UsersAck{ok:false, reason:incomplete_chunks}`。

## 多面板（pdnd/panels.go、tenants.go、addpanel.go、core/scoped.go）

一个 `pandora-native` 进程接多个面板，每个面板的流量与在线人数各自精确入账，互不串。

- 配置：`config.json` 的 `panel` 段是主面板（名字固定 `main`，安装器只管它，向后兼容）；其余面板写在 `panels` 数组，或每个面板一个文件放配置文件同目录的 `panels.d/<名字>.json`
  （`pandora-native add-panel --name <名> --panel <host:port> --ca-sha256 sha256:<hex> --token-file|--token-stdin` 接入并写这个文件，重启后生效，以 root 运行）。名字 `^[a-z0-9][a-z0-9-]{0,31}$`，不许叫 `main`。
  接入顺序：主面板、数组、抽屉文件（按文件名排序）；同机端口先到先得，所以顺序就是冲突时谁赢。
- 各面板独立：身份目录（缺省 `<cache_dir>/panels/<名>/identity`）、`node.Server`（单 goroutine 主循环）、会话、流量缓冲与上报节拍、证书管理器与 `acme/`、落盘缓存（主面板仍是 `cache_dir` 本身，与升级前一致）。
  共用的只有一个 NativeCore 和进程级端口登记表。只有主面板有升级器、声明 `upgrade_v1`；额外面板不声明（一个进程只有一个二进制可换）。
- 隔离靠 `core.ScopedCore`：每个面板拿到内核的一个视图，入站 tag 统一加前缀 `hex(sha256("pandora-tag\n"+serverID)[:4])+"/"`（固定 9 字符，各面板的前缀互不为前缀）。
  装卸入站、增删用户、`GetTraffic`、`OnlineIPs`、`InboundReady`、`SetInboundOwner` 都只作用于本视图前缀下的入站，所以两个面板可以用相同的节点 id 与 uid 而不串账。
  视图上的 `Start`/`Close` 是空操作（内核生命周期归进程）；关停时 `CloseAndDrainTraffic` 在内核上做一次，再用 `Filter` 按前缀拆给各面板收尾上报。
  单面板部署不加前缀、日志里没有 `panel_name`，行为与升级前一致。
- 跨面板端口冲突只说「本机其他服务」，不泄露对方面板的节点 id；内核证书源取各面板 `certSources` 里 NotAfter 最新的；
  HTTP-01 挑战进程内串行（`certs/issuer.go` 的 `http01Mu`，都要占 80 端口）；lego 的全局 logger 只由第一个 Manager 接管（`certs.Options.KeepLegoLogger`）。
- 日志里面板名的字段叫 `panel_name`（`panel` 已被会话用来记面板地址）。
- 测试：`core/scoped_test.go`（前缀形状、互不为前缀、Filter 拆分）；`node/multipanel_kernel_test.go` 用真 NativeCore 加 SOCKS 客户端证明同 node id / 同 uid 两个面板的字节数各自精确；`panels_test.go`、`addpanel_test.go`。

## 编排不变式

- `node.Server` 是单 goroutine 主循环：会话事件、上报、心跳、内务（1 秒）节拍在同一个 select 里串行处理，节点状态不加锁。
  唯一例外是给 Hello 用的已应用版本快照（`Applied()`），改了 appliedSHA / started / userVersion 之后经 `publishApplied` 刷新。
- ServerConfig 是全量：按列表顺序装（同机端口先到先得，赢家固定），不在列表的节点停掉（先收最后一轮流量）。
  冷启动按缓存里记的顺序装。
- 配置版本身份只认 `content_sha256`（config_json 原字节的摘要）。坏版本台账每节点一个槽：旧配置在服务时按 1、2、4、5 分钟退避重试，
  节点已停时每分钟重试；面板重发同一个坏版本不重装，只补报 failed。
- 配置回执 switched / health_passed / failed 按「摘要 + 阶段」每条流各报一次（`n.acked` 每次 Welcome 复位），丢在断开的流上的由
  Hello 对齐兜底。health_passed 要切换后稳定 5 秒且内核 `InboundReady`。
- 用户镜像：`n.known` 与 `n.userVersion` 说的是同一件事「内核里已是这一版」，内核用户表被清空（入站重建失败、回滚失败、名单预装失败）
  时只能经 `resetUserMirror` 一起作废，并回 `UsersAck{ok:false, reason:resync}`。
- 名单增量只在本地确是 from_version 时打，否则回 `version_mismatch`；装不进内核回 `apply_failed`。面板对任何 ok=false 都应发全量。
- 先有名单、再开 accept：入站起来之前收到的全量存在 `n.staged`，装入站时经 `ApplyInboundWithUsers` 一起交给内核
  （名单来源依次是内核里现有的 `n.known`、`n.staged`、冷启动时的落盘缓存，都没有就带空名单）；入站起来了、名单没装上（`UsersPreloadFailed`）
  按内核用户表已空处理。只有回滚装回旧配置时走 `ApplyInbound`，随后 `AddUsers` 补回旧名单。
- 流量不丢：按 (节点, uid) 合并；inflight 收到 TrafficAck 才丢，每个上报节拍与每次 Welcome 原样重发（同一 report_id）；
  缓冲上限 2^17 条，超限先丢最旧的 inflight 并计数。退出时先关内核让在途连接入账，再报最后一轮并等 ack。
- 落盘缓存（`<cache_dir>/nodes/`）：`server.json` 记身份与节点顺序，每节点 `config.json`（原字节 base64 + 摘要）与 `users.json`，
  0600 / 0700。读回时核对摘要，换了身份的缓存整个丢弃。冷启动先装缓存再连面板，心跳报 `serving_cached_config` 直到 Welcome。

## 心跳与运行状态

- 心跳带 `HostMetrics`（整数口径：CPU 万分比、负载 ×100、字节）与每个节点的 `NodeRuntime`：
  RUNNING；DEGRADED（新配置装不上、旧配置在服务：`config_apply_failed` 或内核原因；靠缓存服务：`serving_cached_config`）；
  DOWN（入站没起来：`not_started` 或内核原因）。证书：`cert_pending`（acme 证书还没到：没在服务就 DOWN，旧配置在服务就 DEGRADED）、
  `cert_expired`（DEGRADED：在服务的证书过期了，继续服务、只如实上报，用户 10-20 定）。
- `NodeRuntime.cert`（`CertStatus`）：acme 节点报证书管理器的状态（标识符、到期、最近失败的原因码与详情、下次尝试），
  因 cert_pending 装不上时报新配置的标识符；file 节点只报装上时从 `cert_path` 读出的到期时间；不用证书的不带。
- `Hello.configured_transports` 是节点本机已配置地址、可以尝试的通道种类（含 gRPC，不含主机与端口），与当前 `Hello.transport` 分开：前者说明故障时有候选，后者说明本条流实际走哪条。没有备用地址的旧节点只报 gRPC；不支持该字段的旧版本在面板显示「通道配置未上报」。面板只保存当前会话事实，不把它当每条备用通道已切换验收。
- `NodeRuntime.reality_target`（`RealityTargetStatus`，2026-11-10）：REALITY 入站的目标站自测。节点自己和 dest 握手
  （`node/reality_probe*.go`）：先带混合组 + X25519（记版本、站点选的组、h2、耗时），是 TLS 1.3 再只带 X25519MLKEM768 握一次（`hybrid_only_ok`）；
  失败只报原因码 `dial_failed` / `tls_failed` / `not_tls13` / `timeout`。调度在主循环内务里：按 (dest, SNI) 去重，每 6 小时加抖动一次，
  最多 4 个并发，结果经带缓冲的 channel 回主循环；目标换了丢掉旧结果。dest 与 SNI 由 `core.InboundRealityTarget` 从内核配置取。
  只看握手参数、不校验证书，不是可用性探测；同一站点不同地区结果可能不同，所以只能在节点上测。没测过的入站不带这个字段。
- 内核端口冲突原因 `port_in_use:<端口>/<tcp|udp>:<占用者节点 id 或 other>` 上报时拆成 `reason=port_in_use:<端口>/<L4>`
  与 `reason_node_id`（同一台服务器的节点才写得出 id：入站归属按服务器身份哈希登记）。
- 在线地址按 (节点, uid) 上报，设备键口径由内核保证（IPv4 按地址、IPv6 按 /64，`core.DeviceKey`）；一条消息至多 5000 条。

## 节点配置文档（NodeConfig.config_json）里节点端读取的键

面板按这张表组装文档；这里没有的键节点端不读。协议由 `NodeConfig.node_type` 决定（文档里的 protocol 不读）。
文档整份作为 `core.InboundConfig.Raw` 交给内核；内核的 `rawString` 类帮手对下划线与大小写宽容，面板一律用下划线小写。

通用（`node/config_apply.go`）：

| 键 | 类型 | 说明 |
|---|---|---|
| `server_port` | 整数 1–65535，必填 | 入站端口。监听地址固定为全部地址（不读 listen_ip）。 |
| `outbounds` | 数组，可选 | 每项 `tag`、`type`（字符串，必填）、`settings`（对象，可选，按出站类型解析）。 |
| `routes` | 数组，可选 | 每项 `outbound`（必填，引用 outbounds 的 tag）、`matcher`（对象，可选）。 |
| `final` | 字符串，可选 | 没命中规则时走的出站。outbounds / routes / final 都不给 = 没配分流（直出）；给了空的 = 清空已有规则。 |
| `cert_mode` | 字符串，可选 | `acme`（节点端自动申请）/ `file`（缺省）。只对带证书的协议有意义（见下「TLS 证书」）。 |
| `cert_identifier` | 字符串，acme 时必填 | 证书名字：SNI，没有就用节点地址（面板 `config_docs.go` 写入，协议配置里夹带的会被删掉）。 |
| `cert_challenge` / `dns_provider` / `dns_env` | 字符串 / 字符串 / 对象，可选 | 仅 `cert_mode=acme` 时有意义：`cert_challenge=dns` 走 DNS-01，`dns_provider` 选托管商，`dns_env` 是它要的环境变量（名 → 密钥）；缺省 HTTP-01。面板只在 acme+dns 时写这三个键。 |
| `ech_keys` | 数组，可选，≤8 项 | ECH 服务端密钥（迁移 00045）：每项 `config`（base64，单个 ECHConfig，版本 0xfe0d）、`private_key`（base64，32 字节 X25519）、`send_as_retry`（布尔，只有当前钥为 true）。面板只给能用 Go 标准库 TLS 的入站下发（vless/vmess/trojan 普通 TLS、AnyTLS、naive 等，不含 REALITY 与 QUIC 类）；节点端在 `loadInboundTLSConfig` 与 AnyTLS 的 TLS 配置上装 `EncryptedClientHelloKeys`，开了即只收 TLS 1.3（`kernel/inbound_tls_ech.go`）。轮换后旧钥在过渡期内仍下发，供拿着旧订阅的客户端解密。 |

共用块（`kernel/`）：

- `network`：tcp（缺省）/ ws / httpupgrade / grpc / h2 / xhttp / xhttp-h3 / mkcp / udp，按协议取值，见 `kernel/capabilities.go` 的能力矩阵。
  - ws、httpupgrade：`ws_path`（没有就读 `path`）、`host`（没有就读 `server_name`）。
  - h2（vless / vmess / trojan，`kernel/h2_transport.go`）：`path`（缺省 `/`）、`host`（可逗号分隔多个，没配就不查 :authority；REALITY 下另外接受 REALITY server name）。TLS 按 ALPN 协商 h2，REALITY 与明文由客户端直接发 HTTP/2 前言；HTTP/1.1、错路径、错 host 一律 404。请求体是上行、响应体是下行，不分帧（不同于 gRPC）。面板只放行 TLS / REALITY 上的 h2。
  - grpc：`grpc_service_name` 或 `grpc_path`、`host`。
  - xhttp / xhttp-h3：`host`、`path`、`mode`、`sc_max_buffered_posts`、`sc_max_each_post_bytes`、`sc_min_posts_interval_ms`、
    `sc_stream_up_server_secs`、`server_max_header_bytes`、`uplink_http_method`、`uplink_chunk_size`、
    `session_placement` / `session_key`、`seq_placement` / `seq_key`、`uplink_data_placement` / `uplink_data_key`；
    xhttp-h3 不走 REALITY 时要 cert_path、key_path。
  - mkcp：`kcp_settings` 对象（`mtu`、`tti`、`uplink_capacity`、`downlink_capacity`、`congestion`、`read_buffer_size`、
    `write_buffer_size`、`seed`、`header.type`、`mask` / `mask_password`，或 mask 数组每项的 `type` 与 `settings.password`）。
- TLS 证书：`cert_mode` 为 `acme` 时要 `cert_identifier`（面板算好的证书名字，域名或 IP，已规整），不许带 `cert_path` / `key_path`；
  否则（`file` 或缺省）`tls`（布尔）为真时要 `cert_path`、`key_path`（节点机上的文件路径）。检查与取证书在 `kernel/inbound_cert.go`，规整口径
  `core.NormalizeCertIdentifier` 与面板 `protocol.NormalizeCertIdentifier` 必须一致。vless / vmess 的普通 TLS（`tls=true`）面板已开放 acme 与 file 两种来源（vless 的 TLS 只在 tcp / ws / httpupgrade / grpc / mkcp 上，`vless.go` Validate 拒绝 xhttp；xhttp-h3 的证书只手填）。
- `security`：vless 是 none / reality（TLS 用 `tls` 键）；trojan 是 tls / reality；anytls 缺省是证书 TLS、`reality` 时走 REALITY（不要证书，不许同时 `tls=true`）；vmess 里是加密方式。
- REALITY（`security: reality`）：`dest`、`server_names`、`private_key`、`short_ids`、`max_time_diff`、`xver`。
- 探测回落 `fallback`：`"host:port"` 字符串（trojan、anytls、naive）。

按协议：

| 协议 | 读的键 |
|---|---|
| vless | network、security、tls / cert_path / key_path、REALITY 块、传输块 |
| vmess | network、security（加密方式）、tls / cert_path / key_path、`alterId`（只接受 0）、传输块 |
| trojan | network（tcp / ws / httpupgrade / grpc / h2 / mkcp）、security、tls / cert_path / key_path、REALITY 块、fallback、传输块 |
| shadowsocks | `method`（经典 AEAD 五种；2022 只认 `2022-blake3-aes-128-gcm` / `2022-blake3-aes-256-gcm`，`2022-blake3-chacha20-poly1305` 没有 SIP023 身份头，按「不支持的加密方式」拒绝启动入站）、`password`（只 2022 方法有：标准 base64 的服务端身份密钥 iPSK，解出长度必须等于方法的密钥长度，否则入站不启动；用户的 uPSK 由 UUID 算，见 pdnd-kernel 规则文件）；同端口总是 TCP+UDP，带 `network` 键即拒绝；`plugin` 非空即拒绝 |
| hysteria2 | network（只 udp）、cert_path、key_path（必填）、`obfs`（对象：`type: salamander`、`password`）、`up_mbps`、`down_mbps`、`ignore_client_bandwidth`（布尔，强制 BBR：服务端无视客户端声明的带宽、一律 BBR 并让客户端也走 BBR；与 sing-box 同名同义，为真时不能再带正的 `up_mbps` / `down_mbps`，面板与节点端都拒绝；每用户限速与它无关，hy2 / TUIC 的 TCP 子流与 UDP 会话都套用户桶）、`udp_timeout`、`udp_queue_size` |
| tuic | network（只 udp）、cert_path、key_path（必填）、`congestion_control`（cubic / new_reno / bbr）、`alpn`、`zero_rtt`、`auth_timeout`、`heartbeat`、`udp_timeout`；出现 `udp_over_stream` 即拒绝 |
| anytls | network（只 tcp）、security（缺省证书 TLS；`reality` 时读 REALITY 块、不读证书）、cert_path、key_path、`tls`、`padding_scheme`、fallback |
| juicity | network（只 udp）、cert_path、key_path（必填）、`congestion_control` |
| naive | network（只 tcp）、security、tls / cert_path / key_path、fallback |
| socks、http | network（tcp；socks 另可 udp）、security、tls / cert_path / key_path |
| shadowtls | network（只 tcp）、`password`、`version`（缺省 3）、`strict`、`server` 或 `handshake_server`（必须写成 host:port：配置文档摊平后 `server_port` 永远是入站端口）、`wildcard_sni`、`method`（内层 shadowsocks 方法） |
| mieru | `transport`（tcp / udp） |

数字一律经 `internal/confnum` 解析（JSON 数字与数字串都认）；时长类键（udp_timeout、auth_timeout、heartbeat、max_time_diff）
接受秒数或 Go 时长串。改内核读的键要同步这张表与面板的配置组装。

## 配置文档的 cert_mode=self（2026-11-03）
- `cert_mode: "self"` 时文档带 `cert_pem` / `key_pem`（面板生成的自签证书，PEM 文本），不带 cert_path / key_path；`core.InboundCertMode` 返回 `CertModeSelf`，`kernel/inbound_cert.go` 入站启动时 `tls.X509KeyPair` 解析一次，各协议共用。私钥只在面板（封存）、mTLS 通道与节点内存里，日志不得打印配置文档。
