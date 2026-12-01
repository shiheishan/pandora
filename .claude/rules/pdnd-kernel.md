---
paths:
  - "pdnd/kernel/**"
  - "pdnd/core/mieru/**"
  - "pdnd/outbound/**"
---

# NativeCore 数据面（pdnd/kernel）

> 节点侧防御（回落、来源守卫、规则执行、内核防火墙、指纹、灰名单、对抗套件）在 `pdnd-kernel-defense.md`，hy2 / TUIC 的 UDP 收发效率与跳跃包装在 `pdnd-kernel-udp.md`，各按路径单独加载。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 传输子包、接客骨架（accept 循环、握手限时、HTTP 承载、h2、ErrorLog、Web ALPN）→ `pdnd-kernel-accept.md`（`kernel/transport/**`、`accept_loop*`、`inbound_http*`、`inbound_tls.go`、`http_serve*`）
> - Shadowsocks（经典 AEAD 与 2022）：防重放、UDP 会话、SS2022 → `pdnd-kernel-shadowsocks.md`（`shadowsocks*`、`replay_filter*`）
> - VLESS / VMess / XHTTP / Vision / sing-mux → `pdnd-kernel-protocols.md`（`vless*`、`vmess*`、`vision*`、`singmux*`、`transport/xhttp/**`）
> - 出站的域名解析 → `pdnd-kernel-outbound.md`（`pdnd/outbound/**`）
> - 互操作测试门 → `pdnd-kernel-interop.md`（`*interop*`、`h2_transport*`）
> - HY3 / HY2 TCP 半关闭、Fless / Fraw 接线 → `pdnd-kernel-hy3-fless-fraw.md`（`hy3*`、`fless*`、`fraw*`、`hysteria2.go`、`stream_uot*`、`flesswire/**`、`frawwire/**`、`internal/streamframe/**`）



协议以 Adapter 注册进 `AdapterRegistry`，只经 `DataPlane` 拨号与监听，流量在此按用户计量。增删协议另见 pdnd-build-boundary 规则文件。

## 底座包 `kernel/base`

- 适配器契约类型（`InboundSpec`、`DataPlane`、`AdapterHooks`、`ConnError`、`Adapter`、`AdapterFactory`、Stage 常量）与连接错误的分类、脱敏、对端地址处理（`MarkConnError`、`ClassifyConnError`、`MarkReplay`、`MaskRemoteAddr`、`SanitizeConnErrorReason` 等）定义在 `kernel/base`，kernel 包用类型别名重新导出契约类型。base 不得 import kernel 或任何协议、传输；往里加东西只加纯类型和纯函数。批 3 往下拆的方向：防御、用户会话、传输逐个搬到 base 之上，协议再迁出（见 `docs/pdnd-optimization.md`）。

## 分层守卫

- `kernel/layering_test.go` 的 `TestKernelLayering` 钉住同包文件之间的依赖方向：底座（其余文件）← 传输（仍在包内的 websocket_netconn、httpupgrade_netconn、native_transport_server；其余传输已是 `kernel/transport/*` 子包，由编译器管）← 协议（anytls、hysteria2、tuic、juicity、mieru、naive、shadowsocks、shadowtls、trojan、vless、vmess、proxy）。底座不得引用传输或协议的顶层声明，传输不得引用协议，协议之间互不引用（唯一例外 shadowtls→shadowsocks）；`adapter_registry.go`、`http_serve.go`、`transport_glue.go` 是装配文件，不受限。新增协议或传输文件前缀要同步加进测试里的两张表。几个协议共用的东西放底座文件（如 `dest_addr.go`、`user_password.go`、`datagram_*`、`quic_common.go`），不要放进某个协议文件让别的协议去引用。防御层（`defense_*`、`source_guard.go`）留在 kernel 包内（2026-11-03 定，用户选：它不依赖任何协议或传输，搬成独立包要连带改二十多个集成测试），方向由本测试守着。

## 接客骨架（细则在 `pdnd-kernel-accept.md`）
- TCP 类入站的 accept 循环一律走 `accept_loop.go` 的 `runAcceptLoop`；传进去的 handle 必须立刻返回，TLS / REALITY 握手一律放在连接自己的 goroutine 里。Accept 出错只在 done 关或 `net.ErrClosed` 时退出，其余退避重试。
- 全部 HTTP 承载的 `http.Server` 只经 `newInboundHTTPServer` 构造，不要直接 `&http.Server{}`；HTTP/2 一律用 net/http 自带的实现（探测回落的 h2 是唯一例外）；不要给 fork 的 `reality.Conn` 加返回 `tls.ConnectionState` 的方法。
- TCP 直连类 TLS 入站的 Web ALPN 派生配置走 `inboundWebALPNConfig`，不要在握手路径上直接 `withInboundWebALPN`。

## 防重放
- VMess authID、Shadowsocks salt、SS2022 的细则在 `pdnd-kernel-protocols.md` 与 `pdnd-kernel-shadowsocks.md`。只记认证通过的 salt；SS2022 用精确表不用 Bloom。

## 转发的空闲回收

- 单向收尾（默认 1 秒，`runtime.half_close_seconds`）取进程设置与两端承载 `core.HalfCloseFloor` 的较大者。Fraw 子流（`frawwire.channelConn`，经 `streamframe.Stream` 透传）声明 5 秒：SCTP 最小重传超时 1 秒，一次尾部丢包恢复就让下行停顿超过 1 秒，节点与客户端两侧的 Relay 都会把还在传的下行截断（11-15 跨机浸泡 0.06%/0.38%；只放宽节点一侧仍有 1/4645、4/4625，两侧都改后 0/9420）。下限只放宽、不取消收尾。守卫 `core/relay_floor_test.go`、`internal/streamframe/floor_test.go`。别的承载不要随手声明下限。
- 按需嗅探（批 1d-1，`kernel/sniff_conn.go`，解析在 `sniff/`）：`routedDataPlane.DialTCP` 在 `route.Engine.NeedsSniff` 为真时（TCP、还没有应用层协议，按规则顺序第一条「取决于嗅探」的规则——目标没域名时的域名类条件、带域名条目的规则集、`app_protocol`——排在任何确定命中的规则之前）不立即拨号，返回懒拨号连接：攒客户端首批数据（≤18 KiB）认 TLS SNI / HTTP Host / BitTorrent，认全、攒满、超时（`runtime.sniff_timeout_ms`，默认 300）或客户端半关闭时按嗅探结果选出站并拨号，再写出攒的字节。嗅探结果只进 `Meta.Domain`（原本为空时）与 `Meta.AppProtocol`，用于选出站和访问留证，**不改写拨号目标**。拨号失败在首次写时返回（入站握手已回成功，表现为连接建立后断开）；拨号后经 `DirectStream` 交出上游，转发可切回 splice。`Meta.Protocol` 是入站协议名（`protocol` 匹配器），与嗅探无关。UDP（批 1d-2，`kernel/sniff_packet.go`，解析在 `sniff/quic.go`）：`ListenUDP` 同样按 `NeedsSniff` 返回懒建上游的 `sniffPacketConn`，攒头几个包（≤8 个）解 QUIC v1/v2 Initial 取 SNI（CRYPTO 帧按偏移拼，支持跨包和乱序），首包不是 QUIC 立即建上游；hy2 / TUIC / SS 的转发经 `sniffedUpstream` 等它定下来后换成真上游，裸 socket 批量收发不丢。会话内发往别的目标的包仍由 `udpRouteGuard` 按建会话时（未嗅探）的出站复查。守卫 `kernel/sniff_conn_test.go`、`kernel/sniff_packet_test.go`、`route/rule_sniff_test.go`、`sniff/*_test.go`。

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
- 连接数上限（批 2a，`kernel/conn_quota.go`）：数每个用户在统一出口同时打开的上游连接（TCP 连接与 UDP 会话合计），按面板范围一份（`connQuotaFor(tag)`，同限速器）。只在 `routedDataPlane.DialTCP` / `ListenUDP` 占名额，适配器不改；归还挂出站租约的关闭钩子（`outbound.WithCloseHook`），不要为计数包连接（会挡住 splice 与 UDP 批量收发）；拨号失败当场还，嗅探懒拨号连接经 `giveBack` 还。上限来自 `core.User.ConnLimit`，经 AddUsers / UpsertUsers / 装入站时的名单 `setUsers`。守卫 `conn_quota_test.go`。
- 节点总带宽（批 2b，`kernel/node_bandwidth.go`）：配置文档顶层 `bandwidth_limit_mbps` 给这个入站一个共用令牌桶，`routedDataPlane` 把拨出的上游 TCP 连接（`limitTCP`）与 UDP 会话（`limitUDP`）包一层，上下行合计，与按用户限速叠加。没配时原样返回，不要改成无条件包装（会挡住 splice 与 UDP 批量收发）。守卫 `node_bandwidth_test.go`。
- Shadowsocks UoT（批 5a，`kernel/uot_serve.go`）：经典与 2022 的 TCP 请求目标是 sing UoT 魔术地址（v2 `sp.v2.udp-over-tcp.arpa`、旧版 v1）时进 `serveUOT`（AnyTLS 的 `handleUOT` 也改成调它），名额用入站的 `muxUDP`；`parseSSDestination` 只对魔术地址放行端口 0（客户端就写 0），UDP 包路径仍拒端口 0。守卫 `ss_uot_test.go`。
- 例外：mieru 用 `core/counter.OnlineTracker`（最后活跃时间 + 5 分钟 TTL，不按连接计数）；ShadowTLS 委托内层适配器。

## 协议实现约定

- UDP 中继的上下行必须解耦，各一个 goroutine 阻塞读，收尾走 `udp_relay.go` 的 `relayUDPDirections`（SOCKS5、Trojan、VMess command=UDP 共用）。下行不能与上行在同一循环轮询，否则回程被限成几包每秒（`*DownlinkBurstWithoutUplink` 系列测试）。
- Shadowsocks、SS2022、VLESS / VMess mux、sing-mux、XHTTP、Vision 直通、VMess 编码的约定在 `pdnd-kernel-shadowsocks.md` 与 `pdnd-kernel-protocols.md`。

## fd 耗尽演练（`kernel/chaos_fd_linux_test.go`）

- `TestChaosFDExhaustion` 真压低 `RLIMIT_NOFILE`：上游拨号撞 EMFILE 的连接干净关掉、拨出去的在限制恢复后照常转发、没有一条悬着，会话与 goroutine 回基线；accept 撞 EMFILE 进入退避、恢复后被接进来。客户端、回声上游与 pdnd 在同一进程共用限制，失败腾出的 fd 会被后面的拨号或回声的 accept 抢走，所以哪几条失败不确定，断言只写确定的事；`lifecycleEcho` 的 accept 因此对非 `ErrClosed` 错误稍等重试，不退出。

## 传输与订阅的对口

- gRPC 的 gun Hunk 帧（`grpc_stream.go`）与 Host / `:authority` 比较不比端口（`host_match.go` 的 `requestHostMatches`）都要和订阅渲染保持同一口径：写法与守卫测试见 subscription-render 规则文件。改了这两处，跑 subscription-e2e skill 实连一遍。
