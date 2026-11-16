---
paths:
  - "pdnd/kernel/vless*"
  - "pdnd/kernel/vmess*"
  - "pdnd/kernel/vision*"
  - "pdnd/kernel/singmux*"
  - "pdnd/kernel/trojan*"
  - "pdnd/kernel/mux_relay*"
  - "pdnd/kernel/uot_bridge*"
  - "pdnd/kernel/replay_filter.go"
  - "pdnd/kernel/transport/xhttp/**"
---

# NativeCore 数据面：VLESS / VMess / XHTTP / Vision / sing-mux

- VMess 的 authID 用按时间分代的精确表 `replayFilter`（`replay_filter.go`）：整代丢弃，每代满 `replayFilterMaxPerGen` 提前换代。
- VLESS / VMess 的 mux（XUDP）在 NativeCore 内实现。VLESS mux 的 UDP 子流按流持有 `uotRoutedPacketConn`（每目标复用上游 socket、计入 `muxUDP` 名额），不要退回每包起 goroutine、建 socket 的写法（守卫 `vless_mux_udp_test.go`）。
- sing-mux 多路复用（2026-11-10，用户要求；`kernel/singmux.go`，库 `github.com/sagernet/sing-mux`）：VLESS / VMess / Trojan / Shadowsocks（经典与 2022）在认证、登记用户会话、进在线设备之后，TCP 目标是 `sp.mux.sing-box.arpa:444`（`isSingMuxDestination`）就交给 `serveSingMux`，由 sing-mux 认出 smux / yamux / h2mux 与带不带填充；服务端不强制填充、不开 TCP Brutal。外层连接是一个用户会话（吊销即断，子流跟着断）；子流各自走路由（协议名与外层相同，含 `vless-reality` / `trojan-reality`）、共用用户的限速桶、流量记外层会话；TCP 子流没有半关闭（同 AnyTLS）；UDP 子流（固定目标与按包带地址两种）经 `newUOTRoutedPacketConn` 按包路由，每目标一个上游 socket，计入各适配器的 `muxUDP` 名额。VMess 先写响应头再把明文流交给复用。面板侧参数是 `client_mux_*`（只进订阅，见 module-node-protocol）。守卫 `singmux_test.go`：sing-mux 自己的客户端经五种入站 × 三种复用 × 填充开关跑 TCP 与两种 UDP、断言只占一条外层连接并计流量，另一条断言删用户后子流 3 秒内断。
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

> 从 `pdnd-kernel.md` 拆出，按路径单独加载，文字未改。
