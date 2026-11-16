---
paths:
  - "pdnd/kernel/**"
  - "pdnd/core/mieru/**"
  - "pdnd/outbound/**"
---

# NativeCore 数据面（pdnd/kernel）

> 节点侧防御（回落、来源守卫、规则执行、内核防火墙、指纹、灰名单、对抗套件）在 `pdnd-kernel-defense.md`，hy2 / TUIC 的 UDP 收发效率与跳跃包装在 `pdnd-kernel-udp.md`，各按路径单独加载。



协议以 Adapter 注册进 `AdapterRegistry`，只经 `DataPlane` 拨号与监听，流量在此按用户计量。增删协议另见 pdnd-build-boundary 规则文件。

## 底座包 `kernel/base`

- 适配器契约类型（`InboundSpec`、`DataPlane`、`AdapterHooks`、`ConnError`、`Adapter`、`AdapterFactory`、Stage 常量）与连接错误的分类、脱敏、对端地址处理（`MarkConnError`、`ClassifyConnError`、`MarkReplay`、`MaskRemoteAddr`、`SanitizeConnErrorReason` 等）定义在 `kernel/base`，kernel 包用类型别名重新导出契约类型。base 不得 import kernel 或任何协议、传输；往里加东西只加纯类型和纯函数。批 3 往下拆的方向：防御、用户会话、传输逐个搬到 base 之上，协议再迁出（见 `docs/pdnd-optimization.md`）。

## 分层守卫

- `kernel/layering_test.go` 的 `TestKernelLayering` 钉住同包文件之间的依赖方向：底座（其余文件）← 传输（仍在包内的 websocket_netconn、httpupgrade_netconn、native_transport_server；其余传输已是 `kernel/transport/*` 子包，由编译器管）← 协议（anytls、hysteria2、tuic、juicity、mieru、naive、shadowsocks、shadowtls、trojan、vless、vmess、proxy）。底座不得引用传输或协议的顶层声明，传输不得引用协议，协议之间互不引用（唯一例外 shadowtls→shadowsocks）；`adapter_registry.go`、`http_serve.go`、`transport_glue.go` 是装配文件，不受限。新增协议或传输文件前缀要同步加进测试里的两张表。几个协议共用的东西放底座文件（如 `dest_addr.go`、`user_password.go`、`datagram_*`、`quic_common.go`），不要放进某个协议文件让别的协议去引用。防御层（`defense_*`、`source_guard.go`）留在 kernel 包内（2026-11-03 定，用户选：它不依赖任何协议或传输，搬成独立包要连带改二十多个集成测试），方向由本测试守着。

## 传输子包

- `kernel/transport/httpstream`（`H2Handler`、`GRPCHandler`、`GRPCHostsHandler`、`ParseH2Transport`、`ParseGRPCPath`、`IsH2Network`）是 h2 与 gRPC gun 的传输包，只提供 `http.Handler`，由 `kernel/http_serve.go`（装配文件）挂到统一构造的 `http.Server` 上（握手限时、空闲回收、错误日志留在内核）。host 匹配与帧缓冲池在 `kernel/base`。
- `kernel/transport/mkcp`（`Listen`、`ParseConfig`、`ParseMask`、`IsNetwork`）是最早拆出的传输包，只依赖 `kernel/base` 与 `internal/nativewire`；配置取值的小工具（`base.RawValue`、`RawString`、`RawInt`、`StringValue`、`StringList`）在 `kernel/base/raw_config.go`。`kernel/transport/reality`（`Listen`、`ListenOn`、`Host` 接口：来源防御的握手名额与拖延、回落转发、ClientHello 观测、接客循环由内核经 `kernel/transport_glue.go` 的 `realityHost` 提供）与 `kernel/transport/xhttp`（`Server`、`Config`、会话中转 `PacketBroker`、`SessionConn`；`http.Server` 的托管在 `kernel/http_serve.go` 的 `serveXHTTP`）也已拆出。内核里原来的 `RealitySession`、`ListenReality` 等名字由 `transport_glue.go` 用别名保留。需要读写传输内部状态的测试放在各传输包里；必须用真协议入站当 harness 的（如 xhttp 的内存封顶）留在 kernel，通过 `PacketBroker.Stats()` 读账目。

## 接客骨架

- TCP 类入站的 accept 循环一律走 `accept_loop.go` 的 `runAcceptLoop`（RealityListener 也是）。传进去的 handle 必须立刻返回：循环里只登记连接、起 goroutine，TLS / REALITY 握手一律放在连接自己的 goroutine 里。否则一条只连不说话的连接能让整个入站在握手超时内接不进新连接（`accept_silent_test.go`）。
- Accept 出错：done 关或 `net.ErrClosed` 即退出，其余一律退避重试（5ms 起翻倍、封顶 1 秒，不区分 Temporary）。不退避会在 EMFILE 时空转跑满一核，出错即退会让入站永久停止接客（`TestAdapterAcceptLoopsBackOffOnEMFILE`、`TestRealityListenerSurvivesEMFILE`）。
- `core/mieru/listener.go` 有一份同值的退避参数：kernel 依赖 core/mieru，那边不能反向引用，改一处要同步另一处。
- 握手限时：普通 TLS 用 `inboundHandshakeTimeout`（10 秒，`withHandshakeDeadline` / `serverTLSHandshake`），REALITY 握手 worker 15 秒。Close 打断的握手不算失败、不上报。ShadowTLS 组合入站把 `inboundHandshakeTimeout` 显式传给 `nativewire/shadowtls`，只限认证判定之前，判定后的诱饵中继不限时（原则见 pdnd-forks 规则文件）。
- 全部 HTTP 承载（WebSocket、HTTP Upgrade、gRPC、XHTTP、Naive）的 `http.Server` 只经 `newInboundHTTPServer` 构造，靠它的 `ReadHeaderTimeout` 给 TLS 握手与请求头限时；不要直接 `&http.Server{}`（`TestInboundHTTPServerBoundsHandshake`）。它还设 `IdleTimeout`（`inboundHTTPIdleTimeout`，取回落的 `neutralHTTPIdleTimeout` 即 nginx 缺省 keepalive_timeout 75 秒，探测方看不出入站与回落的差别；不做配置项）：只在没有在途请求时计时（HTTP/1 两个请求之间、h2 没有活动流时，到时发 GOAWAY 再关），gRPC / Naive CONNECT / XHTTP 的长流与劫持后的 WebSocket / HTTP Upgrade 会话不受影响。不设时握完不开流的 h2 连接与 keep-alive 连接永不回收。守卫 `inbound_http_idle_test.go`、`TestInboundHTTPIdleTimeoutMatchesFallback`。
- HTTP/2 一律用 net/http 自带的实现，协议集经 `http.Server.Protocols` 设：gRPC 与 XHTTP 用 `inboundH2Protocols`（TLS 上按 ALPN 走 h2；明文与 REALITY 解出的流按 prior knowledge 认 h2 前言；不认 `Upgrade: h2c`），Naive 开 HTTP/1 与 h2。明文 h2 要求连接不是 `*tls.Conn`、也没有返回 `tls.ConnectionState` 的 `ConnectionState()`：fork 的 `reality.Conn` 返回的是自己的类型，给它加这种方法会让 REALITY 上的 gRPC / XHTTP 全断（守卫 `reality_grpc_test.go` 的 `TestNativeRealityGRPCXrayClient` 与 `reality_xhttp_interop_test.go`）。唯一例外是探测回落的 h2（`serveFallbackHTTP`）仍用 x/net 的 `ServeConn`：net/http 对非 `*tls.Conn` 只能走明文 h2，要等齐客户端的 24 字节前言才发 SETTINGS，与真 Go 服务端（握完就发 SETTINGS）不同，探测方发半截前言就分辨得出。10-21 迁移前后逐入口采过帧（迁移后只少了 `NO_RFC7540_PRIORITIES` 设置项，与 Go 1.26 标准库服务端一致；回落仍带这一项，升 Go 1.27 时一并收敛）。守卫 `inbound_h2_fingerprint_test.go`（TLS 入站与回落先发 SETTINGS、明文不认 h2c 升级）。
- 它同时设 `ErrorLog`（`inbound_http_errorlog.go`）：net/http 缺省把「TLS handshake error from 完整IP」逐条写标准库 log、不限流。TLS 由 net/http 握手的入站（Naive）把 ErrorLog 换成带自己 connErr 的那份，握手失败走 OnConnError；panic（`http:` 与 `http2:` 两种前缀）按 Error 记；只丢 `httpPeerNoisePrefixes` 逐条列出的对端噪声，其余按 WARN 记（如 `http: Accept error … too many open files`）；记之前行内 ip:port 截网段。
- TCP 直连类 TLS 入站（Trojan、VLESS、VMess 的 tcp+tls 与 AnyTLS）每条连接握手用的 Web ALPN 派生配置走 `inbound_tls.go` 的 `inboundWebALPNConfig`：按 base `tls.Config` 的弱指针缓存，base 被回收时 `runtime.AddCleanup` 删条目（入站重建换证书即换新 base）。不要在握手路径上直接 `withInboundWebALPN`（每条连接一次 `Clone`）；交给握手之后不得再改 base 的字段。守卫 `TestInboundWebALPNConfigCacheHit`、`TestInboundWebALPNConfigAllocsOnCacheHit`、`TestInboundWebALPNCacheDroppedAfterBaseGC`。

## 防重放

- VMess 的 authID 用按时间分代的精确表 `replayFilter`（`replay_filter.go`）：整代丢弃，每代满 `replayFilterMaxPerGen` 提前换代。
- 旧版 Shadowsocks AEAD 的 TCP salt 用全进程共用的 `saltBloom`（`replay_filter_bloom.go`，误报 1e-6）：每 `ssSaltGenPeriod`（15 分钟）换一代、整代过期，一个 salt 至少记一代、至多两代；代内当前块写满就串一块翻倍的新块（不提前换代，爬坡时不丢已记的 salt），总容量超过两块最大块（约 7.2MB）才从最老的块起丢；整整两代没有写入全部丢掉。只记认证通过的 salt。SS2022 另有时间戳与精确表，不用 Bloom（SIP022），见下一条。守卫 `TestSaltBloom*`。
- SS2022 的 TCP salt 用全进程共用的精确表 `sharedSS2022SaltFilter`（`shadowsocks2022_tcp.go`，同 VMess 的 `replayFilter`）：SIP022 要求记 60 秒，30 秒一代、保留 3 代（至少 60 秒、至多 90 秒）；时间戳与当前差超过 30 秒直接按重放拒，所以不必记更久。只在身份头认出用户、固定头解开、时间戳合格之后才记（sing-shadowsocks 在认证前就记，乱发的 salt 也进表），每代上限 `ss2022SaltFilterMaxPerGen`（1<<17），满了提前换代。
- SS2022 的 UDP 不查 salt（每包没有 salt），按 SIP022 每个会话一个客户端 packet id 滑动窗口（sing-shadowsocks2 导出的 `SlidingWindow`，读循环与慢路径 worker 都会查同一会话，`winMu` 保护），每包另查时间戳 ±30 秒；窗口拒的包计 `udpDrops.replay`。会话按 session id 路由（见下文 UDP 一节）：会话在时，伪造来源重放一个合法包会落到同一个会话的窗口上被拒，不会另建会话；会话因任何原因结束后重建，窗口从空开始（见 SS2022 一节的已知取舍）。
- 旧版 Shadowsocks AEAD 的 UDP 每个认证通过的包都查 salt，用单独一张同类型的表（`shadowsocks_udp_replay.go` 的 `sharedSSUDPSaltBloom`，块 1<<12 起、上限 1<<21，总量约 15MB）：UDP 每包一条，与 TCP 共用会把 TCP 的保留期挤短。1 万包/秒时保留约 7 分钟，估算写在常量注释里。

## HY3 / HY2 TCP 半关闭（2026-11-14）

- hysteria2 服务端流提供 CloseWrite（只发 FIN），Read 的正常 EOF 归一为 io.EOF，不让上游错误包装误触发 Relay 整流关闭。hysteria2 TCP 取消 NoHalfClose，仍复用 core.Relay 的半关闭空闲收尾与用户限速/计量。完整 Close 仍打断等待，用户撤销不改为半关闭。
- `kernel/hy3_halfclose_test.go` 从 HY3 出站经真实 NativeCore 到目标 TCP，出站 CloseWrite 后目标才回响应；`hy3_tcpfallback_test.go` 覆盖显式 TCP 回落的 TCP/UDP。不能只跑参考客户端自测。客户端真进程互通由 Pandora 内核（mihomo 分支）负责（其 `PANDORA.md`）；原 `hy3_mihomo_interop_test.go` / `fraw_mihomo_interop_test.go`（独立 Mihomo + pandora-core 进程）随 pandora-core 于 11-16 删除。

## Fless / Fraw 接线（2026-11-14，11-15 转正）

- 11-15 起 fless、fraw 与 hy3（hysteria2 实现以 `hy3` 名注册，`newHY3Adapter`，`Protocol()` 随名）进默认注册与能力表，节点 Hello 报 `proto_*_v1`（`upgrade_cmd.go` 的 `sessionFeatures`），守卫 `fraw_capability_test.go`。fless/fraw 的白名单放行配置文档公共键 `base.IsConfigEnvelopeKey`（`config_envelope_test.go`），fraw 另放行 DNS-01 三键。基础路径互通不能代替非对称/迁移、预共享/媒体或面板全验收，不能为消除deadcode而加豁免。
- Fless 三carrier均在已认证REALITY内，再走fork AnyTLS用户认证；目标确认/方向FIN在私有子流帧中，不改普通AnyTLS帧语义。Fraw HTTPS与WebSocket共用挑战认证/完整SDP，信令请求结束不关闭Peer，用户撤销则关闭Peer及全部通道；未协商Peer15秒回收。
- 两者共用 `internal/streamframe` 的确认/方向FIN与4096字节报文边界，服务端UoT共用 `stream_uot.go`（客户端结束上行后桥关闭产生的 ErrClosedPipe 是正常收尾，不上报 OnConnError；守卫 `fraw_integration_test.go` 的 quiet 断言），仍按目标走DataPlane/路由/每用户UDP名额和限速计量。多目标UDP关联允许0.0.0.0:0初始标记（空目标规范化），不得将标记拨号；TCP、UoT IsConnect与每个业务报文仍要求有效非零目标。不得从客户端引用kernel；WebRTC客户端必须显式注入平台完整网络能力，缺失即拒绝。
- 基础验收在 `fless_integration_test.go` / `fraw_integration_test.go`，真实安全握手→协议出站→NativeCore→TCP/UDP目标、FIN后响应、计量和撤销；隔离回环证据不等于独立客户端、App/TUN或线上验收。
- Fless凭据表按UUID查找，但更新先按用户ID清理旧凭据，拒绝重复/跨用户凭据占用；两协议用户批次发布与撤销串行，撤销在适配器锁外关闭会话。入站父ctx取消必须关闭listener；Fraw关闭还要等HTTP/WSS处理者（含劫持后等待首帧）退出，不能只依赖http.Server.Close。
- Fless非对称方向票据与内层AnyTLS用户ID必须一致；单owner持有方向/代次、重放、回放预算和撤销。上下行仍各自完成REALITY/carrier；非对称可用additional_listeners追加最多3个独立IP的443入口，各自显式配置REALITY与carrier，共用同一适配器的用户表/owner/流量。多个入口启动任一失败回收已开监听，关闭等待全部入口；嵌套未知字段、任意层null、通配/组播/重复IP（含IPv4映射）拒绝。开发中relay.role=entry只转交方向流，owner复用本适配器状态；内部链必须专用mTLS链+叶证书摘要白名单+ALPN+scope绑定，入口socket来源随固定前言传给owner。owner内部额外TCP监听纳入端口登记，PKI/监听装配失败回收整个入站；未完成独立进程/跨机验收前不能仅凭同scope宣称支持。面板仍reserved，内部端口保存门禁与能力投放待接。显式迁移串行准入可取消，排队、旧读者退出和新路径握手共用15秒总期限，排队取消不拆旧路；进入换路后若协商结果不确定则结束会话，不重拨目标或偷偷跳代重试。
- Fless客户端主路径/downlink各自可选fragment布尔值：只将REALITY首个完整ClientHello记录分为64字节和剩余部分两次Write，不修改TLS字节；短写/错误/取消仍失败，不关认证、不自动降级。此开关不改变服务端、不能保证TCP分包或规避效果；未知/非法类型拒绝，真实双路径握手与迁移须回归。

- Fraw 媒体模式（11-15，`frawwire/media.go`、`media_peer.go`，设计 docs/protocols/fraw.md 5.2）：入站 `mode=media`（`frawAdapter.media`）只接媒体 offer、预共享拒绝；SDP 只有一条 VP8 视频，SCTP 包放 RTP 载荷（1 字节 VP8 描述符），pion/sctp + datachannel DCEP 复用 64 名额与 channelConn；连接后 15 秒建不成关联即回收；`sdpMatchesMode` 要求两端模式一致、不回落。Hello 报 `fraw_media_v1`。验收：`media_peer_test.go`、`fraw_integration_test.go` 的 `media-outbound` / `media-websocket`；不是可播放视频，没有独立 WebRTC 对端互通证据。空闲省电（11-16，用户定 A + B3）：`media.go` 的 `pace` 连续 1 秒没数据把填充降到 1 fps、有数据立即恢复 30 fps；`frawwire/peer_idle.go` 在通道计数每次变化时（都在 `p.mu` 下，新加改 channels/pending/opening 的地方必须调 `idleCheckLocked`）对已建立、计数为 0 的 Peer 起回收计时，到点复核仍为 0 才关；服务端 `frawServerPeerIdle` 5 分钟，客户端出站 `frawPeerIdle` 1 分钟。守卫 `peer_idle_test.go`（两种承载回收、服务端单侧回收、不设不回收、降帧与恢复，11-16 变异验证过）、`outbound/fraw_idle_test.go`（回收后重建）。
- Fraw开发中预共享由Pion ORTC运行完整ICE/DTLS/SCTP，不能仅填ICE密码冒充协商。描述绑定逐用户/scope/session/角色/时效，严格拒null/重复/未知键、非法候选与签名；正确MAC仍须验证真实DTLS指纹。PreparePreshared保留候选socket/证书，单对象一次Start；已取消请求不消耗资格，进入建链后失败关闭，不自动退回动态信令。共享Peer只复用通道名额/帧/关闭，不引入第二套代理数据面；构造中/等待/活动通道共用64名额，出站先占位再构造，Close等待在途Open；跨对象消费/撤销由PresharedRegistry拥有（1024记录/128活动/每用户4），结束记录只留到期防重放记号，不保留Peer/取消函数/凭据；Close清空记录并等待任务。NativeCore薄适配将准备Peer计入动态/预共享共同128名额，StartWithSetup在网络握手前登记会话；处理器只在预共享启动前单次绑定。HTTPS短期分发/激活与出站signaling=preshared开发中，真实来源只取请求socket，认证快照在准备表读取凭据时再复核，不持用户批次锁收集候选。客户端local_candidate_ips独立筛选本地候选，不把远端candidate_ips白名单兼作本地接口列表。分发/独立对端与资源验收未齐，不宣称可投放。

## 转发的空闲回收

- 单向收尾（默认 1 秒，`runtime.half_close_seconds`）取进程设置与两端承载 `core.HalfCloseFloor` 的较大者。Fraw 子流（`frawwire.channelConn`，经 `streamframe.Stream` 透传）声明 5 秒：SCTP 最小重传超时 1 秒，一次尾部丢包恢复就让下行停顿超过 1 秒，节点与客户端两侧的 Relay 都会把还在传的下行截断（11-15 跨机浸泡 0.06%/0.38%；只放宽节点一侧仍有 1/4645、4/4625，两侧都改后 0/9420）。下限只放宽、不取消收尾。守卫 `core/relay_floor_test.go`、`internal/streamframe/floor_test.go`。别的承载不要随手声明下限。

- `core.Relay` 两个方向都没有数据超过 `runtime.connection_idle_seconds`（默认 1800 即 30 分钟，用户 10-08 定；与 Xray connIdle 同义但 Xray 默认 300；0 不回收）即断开，整段无数据的长连接（iperf3 的控制连接、不发保活的 SSH）也在此列。

## 连接失败观测链

- 适配器在失败点经 `connErrorReporter` 调 OnConnError；`reportAdapterConnError(Addr)` 统一跳过 `io.EOF`、`net.ErrClosed`、`context.Canceled`，不要在适配器里各自过滤。
- 日志里不落完整用户 IP 与凭据：`base.MaskRemoteAddr` 把对端截到 IPv4 /24、IPv6 /48（与面板 `middleware.ByIPPrefix` 同粒度），`base.SanitizeConnErrorReason` 抹掉 UUID、IP、域名、长 hex/base64 并截断。用户 UUID 就是口令，日志只记内部 ID（`core/mieru` 同此）。
- `connerror_log.go` 按 (入站, 协议, 阶段, 分类) 固定窗口限流，锁内只计数、日志写在锁外。
- 新增协议要在 `connerror_hook_test.go` 或 `connerror_hook_client_test.go`（真实 QUIC / mieru 客户端）补至少一条失败路径真的到达 OnConnError。
- 新增协议的完整接入清单（节点端、面板、订阅输出、预留位置）在 `docs/adding-a-protocol.md`；接入只加自己的文件和注册行，不改底层。

## 在线设备与设备数限制

- 各适配器内嵌一份 `online_devices.go` 的 `onlineDevices`（零值可用），不要再各写 `map[用户]map[IP]struct{}`。按设备键记引用计数：同一设备多条连接只占一个名额，计数到 0 才离线；设备上限按不同设备数判。
- 设备键是 `core.DeviceKey`（用户 10-09 定）：IPv4 与 IPv4 映射地址按单个地址，IPv6 按 /64 网段（写成 `2001:db8:1:2::/64`）。OnlineIPs 上报的就是设备键；面板取哈希前再按同一口径归一（`panel/internal/module/node/service/online.go` 的 `deviceKey`），新旧节点混跑也不多算。两边各有一张用例表（pdnd `core/device_key_test.go` 与面板 `panel/internal/module/node/service/metrics_test.go` 的 `TestDeviceKey`），不互相读，改口径要两边一起改。mieru 的 `core/counter.OnlineTracker` 也用它。
- 写法固定为 `if !a.online.enter(user, ip) { 拒绝 }` 紧跟 `defer a.online.leave(user, ip)`，异常退出也经 defer 撤销。新增协议要进接线用例：TCP 进 `online_devices_wiring_test.go`（同 IP 两条关一条仍在线、全关才离线、别的设备占满名额时被拒），有 UDP 路径的再进 `online_devices_wiring_udp_test.go`。
- 例外：mieru 用 `core/counter.OnlineTracker`（最后活跃时间 + 5 分钟 TTL，不按连接计数）；ShadowTLS 委托内层适配器。

## 协议实现约定

- UDP 中继的上下行必须解耦，各一个 goroutine 阻塞读，收尾走 `udp_relay.go` 的 `relayUDPDirections`（SOCKS5、Trojan、VMess command=UDP 共用）。下行不能与上行在同一循环轮询，否则回程被限成几包每秒（`*DownlinkBurstWithoutUplink` 系列测试）。
- Shadowsocks AEAD 分块负载上限 0x3FFF（SIP004），读写两侧共用 `ssChunkLimit`；超长块规范客户端会断连（`shadowsocks_chunk_test.go`）。
- Shadowsocks（经典 AEAD 与 2022 方法）同一端口同时听 TCP 与 UDP，任一 bind 失败整体失败；配置带 `network` 键按配置错误拒绝（与面板的共用约定，面板 schema 不收 `network`）。端口登记因此占 `tcp+udp` 两个键（`port_claims.go` 的 `inboundPortKeys`：登记时全部检查、全部占上，任一冲突整体不启动，释放时全部释放；冲突文案写 `443/TCP+UDP`；单边 bind 撞上本机其他进程时报撞上的那一种，如 `443/UDP`）。面板 `protocol/port_l4_test.go` 的 `TestListenL4MatchesPdndPortClaims` 用正则读 `TestInboundPortKeyDerivation` 的用例表，行格式 `{"协议", nil 或 map[string]any{...}, "L4"}` 不要改。
- Shadowsocks 的 UDP 按会话转发，不逐包处理。会话表与生命周期（建会话、建上游、下行、限速、在线设备、空闲回收、收尾、慢路径 worker 池）是经典 AEAD 与 SS2022 共用的嵌入式 `ssUDPHub`（`shadowsocks_udp_hub.go` 与 `shadowsocks_udp_*.go`），表键 `ssUDPKey`：经典按 (客户端地址, 用户)，SS2022 按 (客户端 session id, 用户)。各适配器只提供解包、读循环快路径、慢路径处理函数与下行编码（`bindUDP` 绑定 `udpEncode`、协议名）。UDP 解目标用 `parseSSAddr`（IP 目标不填 Host，每包省一次 `IP.String()`），取目标一律经 `ssUDPTarget`；TCP 仍用填好 Host 的 `parseSSDestination`。下面以经典为准，SS2022 的差别见 SS2022 一条：
  - 入站只有一个读循环，不按包起 goroutine，里面只做快路径：同地址先用该会话的用户试解（用户记录 retired、会话 ctx 已取消就跳过），明文写进读循环独占的缓冲（GCM 失败会清零 dst，不能原地试解），上行同步写上游（非阻塞 UDP 写）。解不开或该地址没有会话的包复制进 sing 的池化缓冲，交给本入站的慢路径 worker 池（`shadowsocks_udp_pool.go`：GOMAXPROCS 个 worker、队列 `ssUDPSlowQueue` 256，满了丢）按 `findSSUser` 逐用户试解。灌垃圾包只占满这个池，已建会话不受影响（`TestShadowsocksUDPGarbageFloodKeepsEstablishedSessions`）；代价是被灌时新会话的首包可能被丢、靠客户端重发。
  - 认证通过的包每个都查 salt（`shadowsocks_udp_replay.go`，UDP 单独一张 `saltBloom`，块上限 1<<21、总量约 15MB，容量估算写在常量注释里），重放的包不转发、不建会话（`TestShadowsocksUDPReplayedPacketDropped`）。
  - 建会话只登记、不做 I/O：`getOrOpenUDPSession` 全程持 udpMu（查已有 → 名额 → 在线设备 → 用户会话表 → 入表），读循环与 worker 并发处理同一 (地址, 用户) 也只建一个。上游（`ListenUDP`，中转出站要握手、域名要解析）在会话自己的 goroutine 里建（`establishUDPSession`），建立期间到的包进会话的小队列（`ssUDPPendingMax` 8 个，满了丢），建好后按序发出；失败只走 `finishUDPSession` 一处收尾，名额、设备、用户会话表全部归还。守卫 `shadowsocks_udp_establish_test.go`（一个用户的 ListenUDP 卡住时别的用户照常往返、队列上限、失败归还）。
  - 每会话一个上游 socket 和一个下行 goroutine；下行直接调用 hy2 的 `hy2DownlinkUDP`（冷态不占收包缓冲、共用存货与名额），交给它的「客户端连接」`ssUDPClientWriter`（`shadowsocks_udp_downlink.go`）在 WritePacket 里经 hub 的 `udpEncode` 按真实来源地址加密（IP 按 ATYP 1/4，中转给的域名来源按 ATYP 3）、写回入站 socket，编码缓冲从池里借、返回前还。WritePacket 的错误会让 hy2DownlinkUDP 结束整个会话，所以只有 ctx 取消或 `net.ErrClosed` 才返回错误；编码失败、超出桶容量、ENOBUFS 之类只丢这个包（计 `udpDrops.downlink`）。
  - 路由：出站按首包目标选（建上游时记下 tag）；之后目标变化时按新目标再 `Select` 一次（底座 `udp_route_guard.go` 的 `selectUDPRoute`，hy2 / TUIC 共用：DataPlane 接口没有查询，对 `*routedDataPlane` 读 current 的 Runtime，对实现了 `Select` 的测试替身直接调），结果与会话的 tag 不一致（含 block）就丢这个包，不换上游；同一目标连续发包只查第一次。私网拦截仍由直连上游逐包判定。守卫 `TestShadowsocksUDPRouteCheckedPerDestination`、`TestShadowsocksUDPPrivateTargetDroppedAfterPublicFirst`。
  - 空闲只按客户端上行判断（下行不续期，上游一直推包也照样回收）：上行空闲 `ssUDPIdleTimeout`（5 分钟，与 juicity、UoT 同值）由 `udpJanitor` 关会话；在线设备在会话建立时 enter，上行空闲 `ssUDPDeviceIdleTimeout`（60 秒）先 leave（会话保留、下行照常），再有上行时重新 enter，被拒就关会话（设备数受限的用户切网络后，旧地址至多再占一分钟）；收尾在 `finishUDPSession` 里撤。删用户经 `userSessions.revoke` 踢；入站 Close 全关；名额按 `udpSessionsPerUser`。守卫 `TestShadowsocksUDPDownlinkOnlyReleasesDevice`、`TestShadowsocksUDPDownlinkOnlySessionReclaimed`。
  - 限速：同一用户的 TCP、UDP 下行在同一个桶上 `WaitN`（先预支、桶变负数再睡）；UDP 上行不能睡（读循环与 worker 全入站共用），用 `ReserveN`，要等不超过 `ssUDPUplinkMaxDebt`（50ms）就记债立即放行，超过才 `CancelAt` 并丢包。不要改回 `AllowN`：下行跑满时桶一直在 0 以下，上行（DNS、QUIC 的 ACK）几乎全丢（`TestShadowsocksUDPUplinkPassesWhileDownlinkSaturated`）。
  - 域名目标按会话缓存最近一次解析（`ssUDPResolveTTL`，与 hy2 同值），没命中时另起 goroutine 解析、同一会话同时只解一个，期间的包丢弃（计 `udpDrops.resolve`），触发解析的那个包解析完补发（`TestShadowsocksUDPDomainResolve`）。这与建立期小队列不冲突：小队列只管上游 socket 建好之前，解析发生在上游建好之后的写上游一步。
  - 丢包按原因计在 `a.udpDrops`（pending、queue、rate、route、replay、resolve、downlink），只作诊断与测试，不上报。
  - 其余守卫：`TestOnlineDevicesWiringSSUDP`、`TestShadowsocksSamePortTCPAndUDPInterop`、`TestShadowsocksUDPDownlinkBurstWithoutUplink`、`TestShadowsocksIdleUDPSessionHeap`（1000 个空闲会话每会话存活堆 ≤16KB）、`shadowsocks_udp_lifecycle_test.go`（上限、空闲回收、删用户、关入站不留 goroutine）、`shadowsocks_udp_gaps_test.go`（NAT 后两个用户不串、换用户记录换会话与限速）。
- SS2022 按 SIP022 + SIP023（EIH）多用户（`shadowsocks2022*.go`），与面板的共用约定：
  - 配置 `password` = 标准 base64 的服务端身份密钥 iPSK（面板按节点派生、不存库），解出长度必须等于方法密钥长度，否则入站不启动；只认 `2022-blake3-aes-128-gcm` / `aes-256-gcm`。`2022-blake3-chacha20-poly1305` 没有身份头（SIP023 只定义 AES，sing 客户端带多段密码直接报 ErrNoEIH），按「不支持的加密方式」拒绝启动入站（`parseSS2022Spec`）。
  - 用户的 uPSK = SHA-256(`pandora/ss2022/user-psk/v1` || 0x00 || 小写 UUID) 取前 keyLen 字节（`ss2022UserPSK`，面板同算法，两边各有一条用例钉住同一组向量 `TestSS2022UserPSKVectors`）；用户表键是 blake3(uPSK) 前 16 字节，快照 copy-on-write、收包不加锁。客户端密码 `base64(iPSK):base64(uPSK)`。用户增删、限速、设备、流量、删人踢线与经典同一套（`ssUser` 复用，MasterKey 存 uPSK）。
  - TCP：`salt | EIH | 固定头 | 变长头` 全用定长读（不经 bufio）；EIH 用身份子密钥解出用户 hash，会话与响应用 uPSK。读块上限 0xFFFF（SIP022；写仍按 0x3FFF 分块）。响应头懒发：第一次 Write 把 salt、固定头（长度 = 首块数据长度）与首块数据一次写出，与 sing-box、shadowsocks-rust 一致；没写过数据就半关时补长度 0 的固定头加一个空块（sing-shadowsocks2 客户端按声明长度总读一块）。`ss2022Conn` 自带 CloseWrite。
  - UDP：分离头与 EIH 用 iPSK 直接 AES 解，EIH 与分离头明文异或得用户 hash，认不出的包在读循环快路径就丢（两次分组解密加一次 map 查找，不复制、不进慢路径）；有会话的包用会话预建的 AEAD 解（`ss2022UDPState`），没有会话的进慢路径派生密钥、建会话。服务端按 session id 路由，验证通过（窗口接受）的包来自新地址时 `roam` 换回包地址并换设备键（SIP022：客户端换网络会话不断），占不到设备就关会话。回包分离头与 AEAD 用 uPSK、包号从 0 递增、不加填充。快路径解包与下行编码每包 0 分配（`TestSS2022UDPOpenAndEncodeZeroAllocs`；scratch 由读循环持有：栈上数组传进分组密码接口方法会逃逸）。
  - 已知取舍：防重放窗口跟着会话走。会话因任何原因结束（空闲回收、删人、UpsertUsers 换用户记录、建上游失败、roam 或重新占设备时设备超限被取消）后，同一 session id 的下一个合法包会重建会话，新窗口从空开始，±30 秒内重放旧会话的包可能被再转发一次；只有能截获流量的一方做得到，后果是 UDP 包重复投递（sing-shadowsocks 会话被 LRU 淘汰后相同），不留墓碑、不跨会话搬窗口。能力矩阵的 Features（如 `2022-multi-user`）面板目前不消费，仅供说明。
  - 守卫：`shadowsocks2022_test.go`（向量、配置、多用户互通、大块、空响应、排空（含别的节点的 iPSK、篡改身份头）、删人踢线）、`shadowsocks2022_udp_test.go`（多用户、未知用户、超窗、重放与伪造来源 `TestSS2022UDPReplayDropped`、换地址、删人同时踢 TCP 与 UDP、名额、灌垃圾 `TestSS2022UDPGarbageFloodKeepsEstablishedSessions`、别的节点的 iPSK 与篡改身份头丢包、`TestSS2022IdleUDPSessionHeap` 每会话存活堆 ≤16KB，与经典一样经真 NativeCore 数据面量：测试平面只给 `net.PacketConn`，下行会常驻 64KB 阻塞读）、`TestOnlineDevicesWiringSS2022UDP`、基准 `BenchmarkSS2022UDPFastPath` / `OpenOnly` / `Encode`。
- VLESS / VMess 的 mux（XUDP）在 NativeCore 内实现。
- sing-mux 多路复用（2026-11-10，用户要求；`kernel/singmux.go`，库 `github.com/sagernet/sing-mux`）：VLESS / VMess / Trojan / Shadowsocks（经典与 2022）在认证、登记用户会话、进在线设备之后，TCP 目标是 `sp.mux.sing-box.arpa:444`（`isSingMuxDestination`）就交给 `serveSingMux`，由 sing-mux 认出 smux / yamux / h2mux 与带不带填充；服务端不强制填充、不开 TCP Brutal。外层连接是一个用户会话（吊销即断，子流跟着断）；子流各自走路由（协议名与外层相同，含 `vless-reality` / `trojan-reality`）、共用用户的限速桶、流量记外层会话；TCP 子流没有半关闭（同 AnyTLS）；UDP 子流（固定目标与按包带地址两种）经 `newUOTRoutedPacketConn` 按包路由，每目标一个上游 socket，计入各适配器的 `muxUDP` 名额。VMess 先写响应头再把明文流交给复用。面板侧参数是 `client_mux_*`（只进订阅，见 module-node-protocol）。守卫 `singmux_test.go`：sing-mux 自己的客户端经五种入站 × 三种复用 × 填充开关跑 TCP 与两种 UDP、断言只占一条外层连接并计流量，另一条断言删用户后子流 3 秒内断。
- Shadowsocks 读块（经典与 2022）收长度为 0 的空块：验过认证标签就跳过读下一块（`ssSkipEmptyChunk`）。sing-shadowsocks 的批量写（`WriteVectorised`）遇到空缓冲会写这种块，sing-box 在 SS 上开 smux 时真的会出现，它自己的服务端照收；原来按非法长度断开，SS 2022 + smux 连不上。标签不对仍报错（`TestShadowsocksStreamReadSkipsEmptyChunk`）。
- XHTTP 按请求判定角色（`xhttp.go` 的 `classifyRequest`），适配器只按 `XHTTPSession.Kind` 分派。auto（节点缺省）照 Xray 服务端逐请求收：不带会话的上行请求是 stream-one；带会话的 GET 是下行；带会话与序号的是 packet-up；带会话无序号的是 stream-up。Xray 的 auto 在 REALITY 上选 stream-one（有 downloadSettings 时选 stream-up），其余选 packet-up。
  - 会话型请求共用 `xhttp_session.go`：一个会话只许一种上行，第二条 stream-up 回 409。
  - 未认证会话（协议层还没清掉读截止）按 `xhttp_budget.go` 限会话数与待读字节，超出回 503。
  - 出错只回状态码，不写错误文本。
- Vision 直通（command=2）之后，读写都改走外层的底层连接，不再经外层加解密（`vision_direct.go`）。
  - 切读方向前要交出外层已缓冲的 input 与 rawInput：REALITY 经 fork 的 `TakeBufferedForDirect`，普通 TLS 经垫在 `tls.Server` 下的 `visionTLSTap`（`vision_tls_tap.go`），它在 Vision 会话期间按记录逐条交付。
  - 直通后 Close / CloseWrite 先作用于底层 TCP；踢人（`user_sessions.go` 的 `closeAbruptly`）先关底层 TCP 再关外层，避免外层 close_notify 卡 5 秒写截止或落进裸流。
  - 回归测试 `TestVLESSRealityVisionInnerTLS13Direct` 含合包变体。
  - 读侧确定不会再切直通（`releaseDirectWatch`）后才打开 REALITY 的机会式多读（fork 的 `SetReadCoalescing`：一次 Read 解出 rawInput 里已到齐的多条记录）；切直通之前打开会把对端的裸流量当记录解密、连接即断。守卫 `TestVLESSRealityVisionPlainPassthroughBulk`。
  - 直通后两端都是裸 TCP，`core.Relay` 改走 splice(2)（`core/relay_splice_linux.go`，只在 Linux）：`VisionConn` 实现 `core.DirectStream`（`DirectRead` 只在读侧已直通、剥填充与 TLS 识别都结束、外层残留 / readBuf / pending 都为空时交出底层连接；`DirectWrite` 在写侧直通后交出），转发的 `copyRaw` / `copyAdaptive` 每搬完一块查一次 `spliceEnds`，所以切换发生在转发中途、不丢不重。splice 循环先在 netpoller 里等源可读、用 SIOCINQ 问有多少字节再让 `TCPConn.ReadFrom(LimitedReader)` 恰好搬这么多：不能直接给大 N（标准库要搬满才返回，计数、活动时间、限速都会滞后，慢连接会被当空闲回收——`TestRelayIdleTimeout` 守着）。限速用户同样走 splice（按问到的字节数取令牌）。守卫 `core/relay_splice_linux_test.go`（两端裸 TCP、中途切换、非 TCP 不走），`TestVLESSRealityVisionInnerTLS13Direct` 的流量计数断言在直通后经 splice 路径。
- VMess 照 Xray：响应头首字节回显请求头的 V 字节；aes / chacha / auto 默认带 GlobalPadding（0x08）。
  - 每块先从同一条 SHAKE128(IV) 流取填充长度（%64），再取长度掩码；读写两侧次序必须一致。
  - 终止空块的长度等于「标签 + 填充」，要整块读掉。
  - Xray 的 none 带 ChunkStream + ChunkMasking：TCP 不加填充，UDP 可加填充。
  - 回归测试用 Xray 的编码库（`vmess_xray_client_test.go`）。

## 出站的域名解析（`outbound/resolver.go`）

- 直连出站与 hy2 / TUIC UDP 中继的域名目标都经 `outbound.SystemResolver()`（进程级一份 `CachedResolver`，包住 `net.DefaultResolver`），不要在别处直接调 `net.DefaultResolver.LookupNetIP`：缓存要全进程共享才有意义。`NewDirect` 的 resolver 传 nil 即是它；抽成 `Resolver` 接口只为测试换假的。
- 它做的是 mihomo / sing-box / xray 的 DNS 缓存同一件事：正向缓存 `dnsPositiveTTL`（1 分钟，标准库不交出记录 TTL，按固定时长）、负向缓存 `dnsNegativeTTL`（5 秒）、同键（network|host）并发合并成一次上游解析、上游解析自带总超时 `dnsLookupTimeout`（5 秒，不等 resolv.conf 的 5s×2）、上游失败时 `dnsStaleFor`（10 分钟）内沿用过期结果并在负向 TTL 内不再问上游（DNS 挂掉时常去的站点照连、新连接不必每条都等满超时）。条目上限 `dnsMaxEntries`（8192），满了先清过期、再随手淘汰 1/8。
- 等待者的 ctx 只管它自己等多久：上游解析用 `context.WithoutCancel` 另起超时，一个客户端中途离开不会让同名等待的其他连接跟着失败。返回的切片是副本。守卫 `outbound/resolver_test.go`。

## fd 耗尽演练（`kernel/chaos_fd_linux_test.go`）

- `TestChaosFDExhaustion` 真压低 `RLIMIT_NOFILE`：上游拨号撞 EMFILE 的连接干净关掉、拨出去的在限制恢复后照常转发、没有一条悬着，会话与 goroutine 回基线；accept 撞 EMFILE 进入退避、恢复后被接进来。客户端、回声上游与 pdnd 在同一进程共用限制，失败腾出的 fd 会被后面的拨号或回声的 accept 抢走，所以哪几条失败不确定，断言只写确定的事；`lifecycleEcho` 的 accept 因此对非 `ErrClosed` 错误稍等重试，不退出。

## 传输与订阅的对口

- gRPC 的 gun Hunk 帧（`grpc_stream.go`）与 Host / `:authority` 比较不比端口（`host_match.go` 的 `requestHostMatches`）都要和订阅渲染保持同一口径：写法与守卫测试见 subscription-render 规则文件。改了这两处，跑 subscription-e2e skill 实连一遍。

## 互操作测试门

- 三个构建标签都不进默认套件：`interop`（外部 Xray 的 xhttp/mkcp、sing-anytls 客户端）、`interop_mihomo`（需 `MIHOMO_BIN` 与 `MIHOMO_SHA256`）、`interop_external`（sing-box / Juicity / Naive，各需钉住哈希的外部二进制，`*_BIN` + `*_SHA256`）。
- CI 只以非 race 方式跑 `interop` 里的 Xray（XHTTP、VMess、REALITY+Vision）与 AnyTLS 两组：外部客户端自带数据竞争，Xray 在 -race 下还会崩在自己的 checkptr 上，不能进 race 套件（原因见 `anytls_client_interop_test.go` 文件头）。新加 Xray interop 测试要同步 `pandora-native.yml` 的 `-run` 正则（AnyTLS 那组现在含 `TestAnyTLSRealityNativeClient`：sing-anytls 客户端经 Xray REALITY 客户端连原生 AnyTLS）。
- h2 传输（`h2_transport.go`）没有 Xray 对照：钉住的 Xray v1.260327.0 已删掉 `http` 传输。第三方真连靠 `interop_mihomo` 里的 `vless-h2-tls` / `vmess-h2-tls` / `vless-reality-h2` 三行和订阅 E2E 的 sing-box；默认套件里 `h2_transport_test.go` 用标准库 h2 客户端覆盖握手、双向回声、陌生人 404、远端地址与读超时。mihomo 的 trojan 出站不认 h2、anytls 出站不认 REALITY（官方 v1.19.32 实测），所以这两个组合没有 mihomo 用例。
