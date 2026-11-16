---
paths:
  - "pdnd/kernel/transport/**"
  - "pdnd/kernel/accept_loop*"
  - "pdnd/kernel/accept_silent*"
  - "pdnd/kernel/inbound_http*"
  - "pdnd/kernel/inbound_h2*"
  - "pdnd/kernel/inbound_tls.go"
  - "pdnd/kernel/inbound_tls_test*"
  - "pdnd/kernel/http_serve*"
  - "pdnd/kernel/transport_glue*"
  - "pdnd/kernel/native_transport_server*"
  - "pdnd/core/mieru/listener*"
---

# NativeCore 数据面：传输子包与接客骨架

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

> 从 `pdnd-kernel.md` 拆出，按路径单独加载，文字未改。
