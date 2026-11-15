---
paths:
  - "pdnd/kernel/**"
  - "pdnd/core/mieru/**"
  - "pdnd/outbound/**"
---

# NativeCore 数据面（pdnd/kernel）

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

## 认证失败的回落

- ECH 只经 `applyInboundECH`（`inbound_tls_ech.go`）装进 base `tls.Config`，在 `loadInboundTLSConfig` 返回前与 AnyTLS 构造 base 时各调一次；之后 Web ALPN 派生配置 `Clone` 会带上它。不要在握手路径上改 `EncryptedClientHelloKeys`。REALITY（`internal/reality/**`）与 QUIC 类入站不接 ECH。
- Trojan / AnyTLS / Naive 认证不过、或不是本协议客户端，一律交给 `probe_fallback*.go`：配了 `fallback` 由回落站点应答，没配是中性 404；不回 407、不带 realm。
- HTTP 承载的回落里，CONNECT 不走 `httputil.ReverseProxy`：Go 1.26.9 起它对 CONNECT 一律走 ErrorHandler（CVE-2026-56866），回成节点合成的 502 就是指纹。改由 `probeFallbackConnect` 发 `CONNECT /`：只转请求头、不带请求体（探测方在 CONNECT 后面带的字节一个也不进回落站点），专用 Transport 关 keep-alive，回落站点回 2xx 也只转这一个响应、不建隧道。守卫 `probe_resistance_connect_test.go`（h2 与 http/1.1 都带走私字节）。
- 来源防御引擎 `source_guard.go`（进程级 `defaultSourceGuard`；信号模型 `defense_signal.go`；本地配置 `defense_config.go`，节点配置目录下的 `defense.json`，`WatchDefenseConfig` 热加载；设计与待办见 `docs/node-defense/`）：只对**认证之前**的 TCP 连接按来源处置，已认证连接与已建立会话完全不经过它（I1）。键同设备口径 `core.DeviceKey`：IPv4 单地址、IPv6 /64。**信号只在连接失败漏斗 `reportAdapterConnErrorAddr` 里发一处**（`emitSignal`，按 `base.ClassifyConnError` 与错误类型映射成 `Scenario`），适配器不要另写按 IP 的计数；分数 = 各场景权重之和（`scenarioWeights`），10 分钟半衰期，≥5 为 L1 观察、≥30 为 L2 降级、≥100 为 L3 拖延。接入点固定：`withHandshakeDeadline`（TLS 类）与 `RealityListener.startHandshake` 取握手名额（`acquireHandshake`，L2 并发 128→4）和 L3 拖延（`tarpit`，每来源与全局名额有上限，满了退回 L2 行为，拖延期间可被 Close 打断）、`probeFallback.serveConn` 与 REALITY 回落取回落名额（`acquireFallback`，L2 并发 32→2 加令牌桶 1/s 桶深 4）、`onlineDevices.enter` 的 `markGood`（认证成功过的来源 7 天内免限，也不拖延）。名额一律用栈上的 `guardSlot`（热路径 0 分配，`BenchmarkSourceGuardGoodHandshake`），握手结束或转入 dest 转发前就 `release`。UDP 来源只计数、不进表、不处置（I10）；状态只在内存，条目上限默认 65536（`max_sources`，有在途连接的条目不淘汰）。三态 off / monitor / enforce，总开关与各级别取较小者，monitor 只计「本来会处置」；缺省总开关 enforce、L2 enforce、L3 监控（DESIGN 里自动处置缺省 monitor 的阶段性取舍见 `defense_config.go`），坏配置文件保留上一份有效配置。内部 panic 一律 recover 放行连接（I2），累计 10 次整层熄火。重放命中必须用 `base.MarkReplay` 标记（类型 `replayedError`，仍归 auth），漏斗按类型而不是错误文本映射成 `replay_hit`；回落通道撞上字节上限（`relayProbeFallback` 的上下行、HTTP 回落的 `uploadCapNotifier` 与 `cappedReadCloser.onCap`）经 `noteFallbackAbuse` 记 `fallback_abuse`。级别有最短停留 `sourceMinDwell`（2 分钟）：被敌意信号确认过的级别在停留期内不下降，新信号续期。新增入站协议要走这些点并保证失败经漏斗上报，并在 `defense_scenarios_test.go` 里加一条经真实入站触发的用例。测试包默认把总开关关掉（`main_defense_test.go` 的 `TestMain`），守卫测试用 `withDefense` / `newTestGuard` 显式打开并换新引擎。守卫：`source_guard_test.go`（引擎）、`defense_signal_test.go`（场景映射、漏斗、配置解析与热加载）、`defense_scenarios_test.go`（每个场景经真实入站 / 适配器触发，含 UDP 适配器只观察）、`source_guard_wire_test.go`（真 Trojan 入站「扫描器刷到降级后真用户照常连通」、REALITY 握手名额与拖延、`withHandshakeDeadline`、`online_devices` 接入）；变异检查脚本是 `docs/node-defense/mutate-guard.sh`（变异体清单见 progress.md），改引擎前后都要重跑一遍，不得有 SURVIVED。别把失败计数条目的「空闲」阈值改回 1：一次失败后衰减略小于 1，条目会在两次探测之间被删，逐个来的扫描器永远累计不起来（`sourceIdleFails`）。上报窗口的桶里还带源端口比较摘要（`defense_port.go` 的 `portTrack`：相邻两次连接端口相同 / 只大 1～4 的对数，`agg.record` 的最后一个参数是端口；UDP 与多端口合成信号传 0 不采样；给 `core.DefenseBucket` 加字段要先过 `TestDefenseBucketFieldsAreWhitelisted` 的隐私评审）。
- 防御数据质量一批（2026-11-09，背景：线上 7 天 207 万条事件里 92% 来自自家中转入口这 6 个已认证来源，防御对中转后的节点失明；设计见 `docs/node-defense/progress.md` 当日条目）：
  - **基础设施来源折桶**：`defense.json` 的 `infrastructure`（网段列表，最多 256 条，`parsePrefixList`）与 `proxy_protocol.from` 都算基础设施（`DefenseConfig.infrastructurePrefix`）。`signalEx` 一进来先查：命中就把信号按 (网段地址, 场景, 入站, 子原因) 记进上报窗口（桶带 `Infrastructure`），**不计分、不进来源表**，`neverBlocked` 与内核层 `fwNeverBlock` 也放行。入口机本来就是 markGood 的，折桶只是让面板看到「入口后面有多少失败」而不是几千条按入口地址散落的事件。
  - **可信前置的 PROXY protocol**（`accept_proxyproto.go`，用 `github.com/pires/go-proxyproto`）：来源落在 `proxy_protocol.from` 的 TCP 连接，accept 循环把它交给 `acceptProxyProtocol` 在连接自己的 goroutine 里读 v1 / v2 头（限时 `proxyHeaderTimeout` 5 秒，同时等头的连接数上限 `proxyPendingMax` 1024，超出直接关），之后整条连接的 `RemoteAddr()` 是头里的客户端地址，防御、设备数、路由来源一行不改。非可信来源的字节一律当协议数据，谁也伪造不了来源；可信来源没带头按前置地址服务并 Warn（第 1 次与每 1000 次）；头非法关连接；LOCAL 命令（健康检查）保留前置地址；读出真实地址后再 `denyBySourceRules` 一次（accept 循环那次判的是入口地址，入口永不丢）。`proxyConn` 实现 `core.TransparentConn`：bufio 吐完后交出底层 TCP，Vision 直通的 splice 照走。UDP 入口（hy2 / TUIC / Juicity）不带头，来源仍是入口地址。入口端对应 ANY 中转的 `send_proxy_protocol`。
  - **REALITY 拒绝子原因**：fork 的 `internal/reality/handoff.go`（我们自己的文件，不是上游的）在 `RejectedError.Detail` 带 `RejectDetail`（NotTLS / Version / SNI / NoKeyShare / Auth / TimeSkew / ShortID / ClientVer），`signalExtraOf` 取出来进 `bucketKey.detail`。
  - **auth_fail 的凭据基数**：各协议认证失败时用 `base.MarkAuthAttempt(err, 凭据原文)` 代替 `MarkConnError(ConnErrAuth, …)`（VLESS uuid、Trojan 口令摘要、VMess authID、hy2 Auth 头、Juicity uuid、Naive / SOCKS5 / HTTP 用户名口令；TUIC 与 Shadowsocks 没有可取的凭据，不改），错误类型仍归 auth。节点里只留 16 位 FNV 哈希的去重集合（`credSet`，每桶最多 `credSetMax` 32 个），上报的只有个数。一个来源拿一把错钥匙反复试与拿几十把钥匙轮着试，面板现在分得开。
  - 守卫 `defense_quality_test.go`（配置解析、折桶、子原因经真 REALITY 监听器、凭据基数经真 Trojan 入站、PROXY v1 / v2 / 缺头 / LOCAL / 非法头 / 不可信来源 / 超时不卡 accept / 真实地址过 L4 规则 / 等头名额 / 经真 Trojan 入站来源记成头里的客户端）。
- 面板规则执行点 `defense_rules.go`（面板下发的 L4/L5 封禁规则；规则包格式、前缀树、验签在共享模块 `nodeapi/defrules`，节点和面板共用）：规则是数据，节点只验证和执行，从不自己决定封谁。**入口只有 `applyPanelRules`**（节点 `onDefenseRules` 经 `core.DefenseRuleController` 调进来）：公钥第一次收到就钉住，之后只认这把；验签、SHA-256、`Decode` 严格解码任何一步失败都保留旧规则表并计数 `rules_rejected`；**熔断**（`defrules.AuthBreaker`，数据来自 `goodSourceList`）：新包里命中最近认证来源的数量 ×200 超过这些来源的总数就整包拒收（`breaker_trips`），所以面板被攻破或配置错误也封不掉真用户。通过后原子替换整张表（`atomic.Pointer`），到期的规则查询时视为不存在，没有任何失败路径会变成「封」。**执行点只有 accept 循环里一处**：`if denyBySourceRules(conn) { _ = conn.Close(); continue }`，在握手之前；`neverBlocked`（已认证来源、回环 / 私网 / 链路本地 / 组播 / 未指定地址、配置 `never_block` 最多 256 条）和 UDP 永不丢；各级 L4 / L5 沿用 `defense.json` 的 off / monitor / enforce，`defrules.ReasonObserve` 位让单条规则只观察；同一前缀的规则取最高级别，同级时执行规则压过只观察规则（`ruleOutranks`）。执行点 0 分配（`TestDenyBySourceRulesAllocations`）。统计 `ruleStats` 随防御上报带回面板（`rules_seq / rules_active / rules_rejected / breaker_trips / rule_drops / would_rule_drop`）。守卫：`defense_rules_test.go`、`node/defense_rules_test.go`；变异检查 `docs/node-defense/mutate-pdndrules.sh`（57 个）与 `mutate-defrules.sh`（46 个），改这条链路前后都要重跑，不得有 SURVIVED。
- 面板规则执行点 `defense_rules.go`（面板下发的 L4/L5 封禁规则；规则包格式、前缀树、验签在共享模块 `nodeapi/defrules`，节点和面板共用）：规则是数据，节点只验证和执行，从不自己决定封谁。**入口只有 `applyPanelRules`**（节点 `onDefenseRules` 经 `core.DefenseRuleController` 调进来）：公钥第一次收到就钉住，之后只认这把；验签、SHA-256、`Decode` 严格解码任何一步失败都保留旧规则表并计数 `rules_rejected`；**熔断**（`defrules.AuthBreaker`，数据来自 `goodSourceList`）：新包里命中最近认证来源的数量 ×200 超过这些来源的总数就整包拒收（`breaker_trips`），所以面板被攻破或配置错误也封不掉真用户。通过后原子替换整张表（`atomic.Pointer`），到期的规则查询时视为不存在，没有任何失败路径会变成「封」。**执行点只有 accept 循环里一处**：`if denyBySourceRules(conn) { _ = conn.Close(); continue }`，在握手之前；`neverBlocked`（已认证来源、回环 / 私网 / 链路本地 / 组播 / 未指定地址、配置 `never_block` 最多 256 条）和 UDP 永不丢；各级 L4 / L5 沿用 `defense.json` 的 off / monitor / enforce，`defrules.ReasonObserve` 位让单条规则只观察；同一前缀的规则取最高级别，同级时执行规则压过只观察规则（`ruleOutranks`）。执行点 0 分配（`TestDenyBySourceRulesAllocations`）。统计 `ruleStats` 随防御上报带回面板（`rules_seq / rules_active / rules_rejected / breaker_trips / rule_drops / would_rule_drop`）。守卫：`defense_rules_test.go`、`node/defense_rules_test.go`；变异检查 `docs/node-defense/mutate-pdndrules.sh`（58 个）与 `mutate-defrules.sh`（46 个），改这条链路前后都要重跑，不得有 SURVIVED。
- 本机 Go 1.27.1 早于这批修复（h1 服务端 CONNECT 后不关连接，会接着服务流水线请求）：跑这组测试用 `GOTOOLCHAIN=go<go.mod 版本>`（现在是 go1.26.10），与 CI 同版本。
- Shadowsocks（经典 AEAD 与 2022）与 VMess 认证失败（含 salt / authID 重放、SS2022 的身份头查不到用户与时间戳超窗、请求头没读全）不立刻关，返回 `drainAfterReport`，上报之后由 `drainUntilPeerClose`（`replay_filter.go`）读到对端关（排空），关闭发 FIN 而不是带着未读字节的 RST。约束：
  - 读满 `drainMaxBytes`（16MB）即关；读缓冲 2KB（`TestDrainMemoryPerConn`）。
  - 全进程同时排空的上限 `drainMaxConcurrentDefault`（4096），名额满时踢最老的一条放新的进来，不拒新：拒新会让占满名额的一方把别的认证失败逼回 RST（`replay_filter_drain.go` 的 `drainRegistry`，守卫 `TestDrainFullEvictsOldestWithFIN`、`TestDrainRegistryCountUnderChurn`）。
  - 同一来源（IPv4 单个地址、IPv6 /64，`drainSource`）同时排空至多 `drainMaxPerSourceDefault`（16）条，同样踢本来源最老的；同源上限先于全局上限生效（`TestDrainPerSourceCap`、`TestDrainSourceKey`）。
  - 每条排空总时限在 [5, 10) 分钟里随机（`drainMaxDurationDefault` 加 `drainJitterDefault`），与对端行为无关，到点发 FIN 关（`TestDrainMaxDurationClosesWithFIN`）。
  - 各协议的排空用例：`TestShadowsocks*DrainsUntilPeerClose`、`TestSS2022TCP*DrainsUntilPeerClose`、`TestVMess*DrainsUntilPeerClose`。

## 防重放

- VMess 的 authID 用按时间分代的精确表 `replayFilter`（`replay_filter.go`）：整代丢弃，每代满 `replayFilterMaxPerGen` 提前换代。
- 旧版 Shadowsocks AEAD 的 TCP salt 用全进程共用的 `saltBloom`（`replay_filter_bloom.go`，误报 1e-6）：每 `ssSaltGenPeriod`（15 分钟）换一代、整代过期，一个 salt 至少记一代、至多两代；代内当前块写满就串一块翻倍的新块（不提前换代，爬坡时不丢已记的 salt），总容量超过两块最大块（约 7.2MB）才从最老的块起丢；整整两代没有写入全部丢掉。只记认证通过的 salt。SS2022 另有时间戳与精确表，不用 Bloom（SIP022），见下一条。守卫 `TestSaltBloom*`。
- SS2022 的 TCP salt 用全进程共用的精确表 `sharedSS2022SaltFilter`（`shadowsocks2022_tcp.go`，同 VMess 的 `replayFilter`）：SIP022 要求记 60 秒，30 秒一代、保留 3 代（至少 60 秒、至多 90 秒）；时间戳与当前差超过 30 秒直接按重放拒，所以不必记更久。只在身份头认出用户、固定头解开、时间戳合格之后才记（sing-shadowsocks 在认证前就记，乱发的 salt 也进表），每代上限 `ss2022SaltFilterMaxPerGen`（1<<17），满了提前换代。
- SS2022 的 UDP 不查 salt（每包没有 salt），按 SIP022 每个会话一个客户端 packet id 滑动窗口（sing-shadowsocks2 导出的 `SlidingWindow`，读循环与慢路径 worker 都会查同一会话，`winMu` 保护），每包另查时间戳 ±30 秒；窗口拒的包计 `udpDrops.replay`。会话按 session id 路由（见下文 UDP 一节）：会话在时，伪造来源重放一个合法包会落到同一个会话的窗口上被拒，不会另建会话；会话因任何原因结束后重建，窗口从空开始（见 SS2022 一节的已知取舍）。
- 旧版 Shadowsocks AEAD 的 UDP 每个认证通过的包都查 salt，用单独一张同类型的表（`shadowsocks_udp_replay.go` 的 `sharedSSUDPSaltBloom`，块 1<<12 起、上限 1<<21，总量约 15MB）：UDP 每包一条，与 TCP 共用会把 TCP 的保留期挤短。1 万包/秒时保留约 7 分钟，估算写在常量注释里。

## HY3 / HY2 TCP 半关闭（2026-11-14）

- hysteria2 服务端流提供 CloseWrite（只发 FIN），Read 的正常 EOF 归一为 io.EOF，不让上游错误包装误触发 Relay 整流关闭。hysteria2 TCP 取消 NoHalfClose，仍复用 core.Relay 的半关闭空闲收尾与用户限速/计量。完整 Close 仍打断等待，用户撤销不改为半关闭。
- `kernel/hy3_halfclose_test.go` 从认证 SOCKS5 经统一客户端核心、真实 NativeCore 到目标 TCP，目标等上传 FIN 后回响应；`hy3_clientcore_test.go` 覆盖统一入口 fallback TCP/UDP。不能只跑参考客户端自测。
- `hy3_mihomo_interop_test.go` / `hy3_mihomo_helpers_test.go`（tag `interop_mihomo`）用哈希核验过的独立 Mihomo 与 pandora-core 进程验证 TCP FIN、UDP、测速、错凭据/pin 及退出不绕行，含实际 CLI 导入路径。Mihomo v1.19.33 的 SOCKS 入站先回 success 再拨上游，失败重试期限5秒；负例必须检查真实数据/测速/选择，不把本地握手成功当出口成功，不无依据要求3秒收尾。仅隔离回环，不代表平台/TUN/生产已验。

## Fless / Fraw 接线（2026-11-14，11-15 转正）

- 11-15 起 fless、fraw 与 hy3（hysteria2 实现以 `hy3` 名注册，`newHY3Adapter`，`Protocol()` 随名）进默认注册与能力表，节点 Hello 报 `proto_*_v1`（`upgrade_cmd.go` 的 `sessionFeatures`），守卫 `fraw_capability_test.go`。fless/fraw 的白名单放行配置文档公共键 `base.IsConfigEnvelopeKey`（`config_envelope_test.go`），fraw 另放行 DNS-01 三键。基础路径互通不能代替非对称/迁移、预共享/媒体或面板全验收，不能为消除deadcode而加豁免。
- Fless 三carrier均在已认证REALITY内，再走fork AnyTLS用户认证；目标确认/方向FIN在私有子流帧中，不改普通AnyTLS帧语义。Fraw HTTPS与WebSocket共用挑战认证/完整SDP，信令请求结束不关闭Peer，用户撤销则关闭Peer及全部通道；未协商Peer15秒回收。
- 两者共用 `internal/streamframe` 的确认/方向FIN与4096字节报文边界，服务端UoT共用 `stream_uot.go`（客户端结束上行后桥关闭产生的 ErrClosedPipe 是正常收尾，不上报 OnConnError；守卫 `fraw_integration_test.go` 的 quiet 断言），仍按目标走DataPlane/路由/每用户UDP名额和限速计量。多目标UDP关联允许0.0.0.0:0初始标记（空目标规范化），不得将标记拨号；TCP、UoT IsConnect与每个业务报文仍要求有效非零目标。不得从客户端引用kernel；WebRTC客户端必须显式注入平台完整网络能力，缺失即拒绝。
- 基础验收在 `fless_integration_test.go` / `fraw_integration_test.go`，真实安全握手→协议出站→NativeCore→TCP/UDP目标、FIN后响应、计量和撤销；隔离回环证据不等于独立客户端、App/TUN或线上验收。
- Fless凭据表按UUID查找，但更新先按用户ID清理旧凭据，拒绝重复/跨用户凭据占用；两协议用户批次发布与撤销串行，撤销在适配器锁外关闭会话。入站父ctx取消必须关闭listener；Fraw关闭还要等HTTP/WSS处理者（含劫持后等待首帧）退出，不能只依赖http.Server.Close。
- Fless非对称方向票据与内层AnyTLS用户ID必须一致；单owner持有方向/代次、重放、回放预算和撤销。上下行仍各自完成REALITY/carrier；非对称可用additional_listeners追加最多3个独立IP的443入口，各自显式配置REALITY与carrier，共用同一适配器的用户表/owner/流量。多个入口启动任一失败回收已开监听，关闭等待全部入口；嵌套未知字段、任意层null、通配/组播/重复IP（含IPv4映射）拒绝。开发中relay.role=entry只转交方向流，owner复用本适配器状态；内部链必须专用mTLS链+叶证书摘要白名单+ALPN+scope绑定，入口socket来源随固定前言传给owner。owner内部额外TCP监听纳入端口登记，PKI/监听装配失败回收整个入站；未完成独立进程/跨机验收前不能仅凭同scope宣称支持。面板仍reserved，内部端口保存门禁与能力投放待接。显式迁移串行准入可取消，排队、旧读者退出和新路径握手共用15秒总期限，排队取消不拆旧路；进入换路后若协商结果不确定则结束会话，不重拨目标或偷偷跳代重试。
- Fless客户端主路径/downlink各自可选fragment布尔值：只将REALITY首个完整ClientHello记录分为64字节和剩余部分两次Write，不修改TLS字节；短写/错误/取消仍失败，不关认证、不自动降级。此开关不改变服务端、不能保证TCP分包或规避效果；未知/非法类型拒绝，真实双路径握手与迁移须回归。

- Fraw 媒体模式（11-15，`frawwire/media.go`、`media_peer.go`，设计 docs/protocols/fraw.md 5.2）：入站 `mode=media`（`frawAdapter.media`）只接媒体 offer、预共享拒绝；SDP 只有一条 VP8 视频，SCTP 包放 RTP 载荷（1 字节 VP8 描述符），pion/sctp + datachannel DCEP 复用 64 名额与 channelConn；连接后 15 秒建不成关联即回收；`sdpMatchesMode` 要求两端模式一致、不回落。Hello 报 `fraw_media_v1`。验收：`media_peer_test.go`、`fraw_integration_test.go` 的 `media-outbound` / `media-core-websocket`；不是可播放视频，没有独立 WebRTC 对端互通证据。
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

## Hysteria2 跳跃包装生命周期

- 聚合连接（`newHysteria2HopPacketConn`）拥有主端口与全部额外端口；启动被拒、启动失败或关闭时必须释放聚合连接，不能只关主 socket。任一额外端口 bind 失败整体失败，额外端口上限 64。
- 取包等待聚合 channel 时，`SetReadDeadline` 必须唤醒已有读取者；更新、清除截止同样通知所有读取者，底层读循环不设置读取截止，避免过期重试空转（共用 `hopReceive`）。守卫 `hysteria2_hop_lifecycle_test.go`。
- Linux 上全是 UDP socket 时用 `hysteria2HopBatchConn`（`hysteria2_hop_linux.go`，第二批 11-11）：实现 quic-go 认的 OOBCapablePacketConn 加 ReadBatch，每个 socket 一个 recvmmsg 读循环，保留每包 OOB 与 Flags；`SyscallConn` 只开放 `Control` 且对每个 socket 执行（quic-go 设的 ECN 接收、DF、packet-info、缓冲因此落到全部端口），`Read` / `Write` 报错；回包选路不变（客户端地址 → 最近交给 QUIC 的包的端口，未知走主端口），GSO 整条消息走同一 socket。混淆层经 `batchUDPConn` 接口包在它外面。其余平台用逐包的 `hysteria2HopPacketConn`。守卫 `hysteria2_hop_batch_linux_test.go`（各端口批量收、OOB、回包端口、三种场景下各端口 socket 选项与主端口一致）与 `TestHysteria2SalamanderBulkTCPAndUDP/hop`。远端性能闸门未跑，不得当成性能验收完成。

## Hysteria2 / TUIC 的 UDP 收发效率

QUIC 栈是 sagernet/quic-go（经 sing-quic 与 `internal/nativewire` 的 hy2 / TUIC fork），不 fork quic-go：整份 fork 要给 `connection.go`（3000 多行）加 800 行豁免，需用户授权；本地实验里「同步发送」「ACK 抽稀」对 TCP 没有收益（见 w9quic 报告）。效率改动都在 quic-go 的公开接口之外：

- DATAGRAM 分片按连接的实际上限（`nativewire/dgram`）：用必然超长的缓冲调 `SendDatagram` 问上限（只比长度、不发包），缓存 1 秒；实际只用上限减 `AckMargin`（64）。不留余量时贴上限的 DATAGRAM 碰上带 ACK 的包装不下，quic-go 试 10 次就丢（`TestLimitSizedDatagramsSurviveBidirectionalTraffic` 去掉余量即红）。不要改回上游固定的 1197。
- 上行 UDP 转发（`datagram_udp.go` 的 `hy2BatchWriter`）：同一目标、等长的连续包合成一条 UDP_SEGMENT（GSO）消息，经 `WriteBatch` 的 OOB 交给内核；iovec 直接指向各包不复制。私网拦截仍逐消息判定（一条 GSO 消息同一目标），被拒（EIO / EINVAL 等）时本会话关 GSO、从失败那条起逐条重发。只在 Linux，回归测试 `datagram_gso_linux_test.go`。
- Salamander 混淆在 Linux 上走 `batchSalamanderConn`：自己实现 quic-go 认的 `OOBCapablePacketConn` 与 `ReadBatch`，quic-go 才会照常 recvmmsg 批量收、GSO 发；GSO 写时逐段加盐、段长改为原段长 + 8。它不内嵌 `*net.UDPConn`，未混淆的收发方法一个都不透出。它的 `SyscallConn()` 只是给 quic-go 读侧批量用的：sagernet/quic-go 从 `-sing-box-mod.6` 起见到 `syscall.Conn` 就直接对 fd 发包，会绕过混淆发明文 QUIC，所以 quic-go 最高到 mod.5（11-11 从 mod.4 升，mod.5 只加 DATAGRAM 参数字段）、sing-quic 停在 v0.6.1（用户 10-21 定，详见 pdnd-forks 规则文件 hysteria2 / tuic 那条）；守卫是 Linux CI 的 `TestHysteria2SalamanderBulkTCPAndUDP`，darwin 测不出来。
- hy2 服务端设 `AssumePeerMaxDatagramFrameSize`（1200，同上游 hysteria 697203f）：官方客户端 v2.8.2 起握手不发 max_datagram_frame_size（v2.11+ 仅关 Chrome 模仿时），不设则当对端不支持 DATAGRAM、UDP 下行全断。TUIC 不设。守卫 `kernel/quic_omit_datagram_hy2_test.go`（客户端设 `OmitMaxDatagramFrameSize`，去掉服务端这行即红）。
- hy2 抗探测（调研 #3/#4）：开混淆的入站关版本协商包、不发无状态重置，对随机 UDP 探测一字不回；不开混淆的入站发无状态重置（进程随机密钥，重启后旧连接收不到 reset，等空闲超时，与上游一致）。守卫 `kernel/quic_hy2_transport_test.go`。
- hy2 / TUIC 入站起来后检查 UDP 收发缓冲（`quic_socket_linux.go`）：pdnd 无 CAP_NET_ADMIN，受 `net.core.rmem_max / wmem_max` 限制拿不到 quic-go 要的 8MB，不足一半就 Warn 一次并提示 sysctl。上限由面板的节点安装脚本写进 `/etc/sysctl.d/90-pandora-native.conf`（16MB，面板 `panel/internal/module/node/service/pdnd_install.sh.tmpl` 的系统参数段），手工安装见 `release/README.md`；不要给 unit 加 CAP_NET_ADMIN。
  同一段系统参数还补网络质量（`pandora_tune_network`），**只做一次**（用户 10-30 定）：第一次装时当前拥塞控制还是发行版缺省的 cubic / reno（即还没有 bbr）才补一整段——拥塞控制换 bbr（先 `modprobe tcp_bbr`，内核没有就不写）、默认队列在 pfifo_fast / pfifo / bfifo / fq_codel 时换 fq（bbr 靠 fq 配合出速）、
  `tcp_slow_start_after_idle=0`、`tcp_mtu_probing` 至少 1（已更大的保持）、`tcp_rmem` / `tcp_wmem` 的上限抬到 16MB（已更大的保持）。已经是 bbr（含别人配好的）、bbr2 等别的拥塞控制、或读不到（容器）则整段不动。
  无论补没补，drop-in 里都留一行 `# pandora-network-quality: applied|skipped` 标记，之后重装把标记及其后内容原样抄回、不再重新判断（所以我们补的 bbr 不会在重装时丢，别人之后改掉了我们也不去争）。
  测试 `TestInstallScriptSysctlNetworkQuality`、`TestInstallScriptNetworkQualityOnlyOnce`。
- 多面板共用一个 NativeCore 时，各面板经 `core.ScopedCore`（`pdnd/core/scoped.go`）拿视图，入站 tag 加面板专属前缀，所以内核里按 tag 记账的流量、在线、用户名单互不串；内核本身不感知面板，端口登记表仍是进程级、先到先得。规则见 pdnd-node-panel 的「多面板」一节。
- UDP 转发的出站 socket（`newHy2UDPUpstream`）固定申请 `hy2UDPSocketBuffer`（106496，内核记账与读回 212992，即常见发行版的 rmem_default、官方 hysteria 与 sing-box 不调时的大小）。rmem_max 8MB 档下申请 4MB 让 hy2 UDP 下行输官方 hysteria 5–6 个百分点，只改这一项即拉平；持续过载时大缓冲只多收注定在 QUIC 发送侧被丢的包。数据与理由写在常量注释里，改值要带同口径的复测数据。上游 socket 每会话一个，固定申请也让每会话的 udp_mem 记账不随机器的 rmem_default 膨胀。默认拦私网时经 `outbound.UDPBatchConn` 调缓冲，不拿裸 socket。
- 空闲的 hy2 / TUIC UDP 会话不常驻收发缓冲。
  - 下行（`datagram_downlink.go`）：冷态经 `internal/udprecv` 的收包器等 socket 可读，等待期间不占缓冲：`RawConn.Read` 的第一次回调只用 1 字节 MSG_PEEK 看有没有包、不借组，没有就交给 netpoller 等；叫醒后才借 2 包小组、非阻塞 recvmmsg。每次醒来「窥视落空 + 收到」两次系统调用、借还一次，与持有缓冲阻塞读（sing-box）同形状。
    - 冷态借小组先占冷态名额 `hy2DownlinkColdSlots`（16×GOMAXPROCS，4 核 64 组 8MB）：借到组就被调度挂起的会话会偶发地一下堆到几百个（VPC 1024 冷会话：250–720 组，RSS +60–120MB），靠减少借还压不住。冷态小组还组前不等 I/O（两包总能整包复制，写回在还组之后），等名额的会话不会被卡住的写回连累。这个前提由 `datagram_downlink.go` 的编译期断言钉住（预算 ≥ 小组包数 × `hy2UDPMaxDatagram`，单包上限是 ≥64 的 2 的幂），运行期守卫 `TestHy2ProbeGroupAlwaysFullyCopied`、`TestHy2DownlinkColdSlotsSurviveStuckWriteback`（名额 +8 个会话卡在写回时名额全空、别的会话照常写回），名额上限守卫 `TestHy2DownlinkColdSlotsBoundProbeGroups`。等名额不带 ctx、发生在 `RawConn.Read` 回调里，正因为持有方不等 I/O 才有界，别为此去掉断言。热态持组不占冷态名额（另有热态名额）。
    - 第一次回调就借组收（落空再还）：每次醒来借还两次，VPC 1024 冷会话时存货表排队、小组存货涨到 450–514 组（RSS +70MB），守卫 `internal/udprecv` 的 `TestReadyHoldsNoBatchWhileWaiting`（等待期间借 0 次、一次醒来借 1 次）。
    - 「上次收空了就跳过第一次回调直接等」会漏包：Go 的 netpoller 在 `RawConn.Read` 开始时清掉就绪标记（`poll_runtime_pollReset`），之前到的包不再触发（Linux 实测一轮 120 包只收到 85 包）。
    - 不要改回「阻塞窥视等包、再借缓冲收」（每次醒来三次，每 Gbps 多约 10% CPU），守卫 `TestHy2DownlinkRecvSyscallsPerPacket`（真 socket 数 `Receiver.Recvs`，冷态与中速每包 ≤2.05）。不要在回调里嵌套 x/net 的 ReadBatch（同一个 fd 的读锁，死锁）。Linux 上窥视也用 recvmmsg（vlen 1、1 字节、MSG_PEEK），不用 recvfrom：linux/386 没有 `SYS_RECVFROM`；CI 的 linux-race job 有「Cross-platform build and vet」一步钉住 linux/386、linux/arm、darwin、freebsd 的 vet 与 windows 的 build。来源地址有意不带 IPv6 zone（改前的 x/net 路径同样丢，理由写在 `udprecv.addrPort`）。
    - 醒来后小组连收两次都满才借 32 包批量组（三五包的小串不占 2MB，守卫 `TestHy2DownlinkSmallBurstStaysOnProbeGroup`）。冷态每次收完先把包复制成按长度分配的小缓冲、归还收包组再写回：写回在 QUIC 的 DATAGRAM 队列满时阻塞，零拷贝时每个卡住的会话占着 128KB；复制按实际占用的块封顶 `hy2DownlinkCopyBudget`（128KB）：sing 的 `buf.NewSize` 按 2 的幂分档（64B 起，到 64KB），`Cap()` 报的是请求长度，记账用 `hy2CopyBlockSize`（4097×35、16385×11 两档守着）。一次收到的大包超出上限时，剩下的占着收包组零拷贝写回，写完才归还收包组（批量组连同名额与份额，守卫 `TestHy2DownlinkLargeOverflowIsolation`），小组与批量组走同一段代码。每个卡住的冷态会话的常驻上限：hy2 单包 ≤4096，32 包恰好 128KB，复制不会超出；TUIC 单包可到 0xffff，复制 ≤128KB，另有全进程至多「批量名额」个会话各占一个 2MB 批量组（守卫 `TestHy2DownlinkStuckLargePacketsBounded`、`TestHy2BlockedUDPSessionHeap`）。冷态每秒不到 500 包，复制开销可忽略，热态仍零拷贝。
  - 进出热态用同一把尺子：一段 `hy2DownlinkWarmIdle`（100ms）的平均速率到每秒 500 包（`hy2DownlinkWarmMinPackets` 50 包）。段长 20ms 时段的起点落在包上，音频（每 20ms 一包）加视频（每 33ms 一串 12 包，合计约每秒 410 包）常有一段折算超过每秒 500 包，名额被占满（实测平均 62/64；「连续两段 20ms 都够」仍有 20/64）。守卫 `TestHy2DownlinkMixedAVStaysCold`、`TestHy2DownlinkPacedBurstStaysCold`、`TestHy2DownlinkPairedLowRateStaysCold`、`TestHy2DownlinkStaleColdCountDoesNotWarm`。热态省的是借还与复制（零拷贝），系统调用次数与冷态相同。
  - 热态名额 `hy2WarmLimit`（全进程一份 `hy2DownlinkWarm`，64×GOMAXPROCS 个，每用户 1/4）由会话带着（`hy2Downlink.warmLimit`）：同时处在热态的会话有上限，热态小组的常驻（含还回后留在存货里的）才有界；占不到的会话照常冷态收包。测试注入自己的名额，不替换全局变量（替换时别的会话还占着旧名额，归还会永远阻塞）。守卫 `TestHy2DownlinkWarmSlotsCapped`；生产入口 `hy2DownlinkUDP` 必须用共享的那一份，守卫 `TestHy2DownlinkUDPUsesSharedWarmLimit`。
  - 每次改读截止后都再看一次 ctx：回冷态清截止会盖掉收尾时 AfterFunc 刚设的截止，只能靠这次复查结束（守卫 `TestHy2DownlinkClearDeadlineRacesCancel`）。非阻塞收报读截止到点不是会话结束（`TestHy2DownlinkDeadlineDuringDrainKeepsSession`；真 socket 上非阻塞收走 `RawConn.Control`、不看截止，守的是处理）。上行用 `WaitReadPacket` 零拷贝等首包，凑批才借缓冲。
  - 借还走存货表（`datagram_stock.go` 的 `hy2Stock`）：借时有就拿、没有才新分配，还时一律收下，闲置后由后台回收，回收时长每张表各自定：下行收包组 5 秒（组大，高峰过后不久留），上行凑批缓冲 30 秒（本机探针：5 秒时每 7 秒一阵的上行每阵都重新分配，TotalAlloc 多 2–3 倍；上行组逐条分配、高峰占用小）。守卫 `TestHy2StockJanitorPerStockIdle`、`TestHy2StockTrimKeepsRecent`。不用 sync.Pool（按 P 存放、换 P 拿不回，GC 清一半），也不用定长空闲表（表满即丢、表空即分配，审查探针里 2 秒新分配 2425 组）。守卫 `TestHy2DownlinkBuffersNotReallocated`。
  - 批量组只在占到名额时借：全局 `hy2DownlinkBatchSlots`（8×GOMAXPROCS 组），每用户最多 1/4（`hy2DownlinkBatchPerUser`，`relayHy2UDP` 按 userID 认人）。写回在 QUIC 的 DATAGRAM 发送队列满时阻塞，借来的缓冲占到返回为止；名额或份额不够时用小组收，每个卡住的会话最多 128KB。守卫 `TestHy2DownlinkPerUserShare`、`TestHy2DownlinkSlotsExhaustedOthersStillForward`、`TestHy2DownlinkSlotReturnedOnPanic`。
  - 共享缓冲的前提：nativewire 的 hy2 / TUIC `WritePacket` 返回前同步编码并复制（`SendDatagram` 自带复制），返回后不再引用负载。改成异步持有负载，借来的缓冲还回后会被别的会话（别的用户）覆盖，等于串数据。守卫 `datagram_writecopy_test.go`（经真客户端，WritePacket 返回后涂掉缓冲、客户端仍收到原文）与 `TestHy2DownlinkCrossSessionIsolation`。
  - 其余守卫：`datagram_mem_test.go`（空闲、活跃、卡在写回的存活堆）、`datagram_recv_test.go`（真 socket 逐字节、IPv4 / IPv6 来源、收尾、不留 goroutine）、`TestHy2DownlinkMediumRateTwoRecvsPerPacket`。`datagram_share_test.go`、`datagram_warm_test.go` 用上游替身（按 udprecv 的语义实现 `Ready` / `Recv`：先窥视、空就等，`calls` 按系统调用计，窥视也算），一次收包能给多包，批量组、名额与热态在 darwin 上也走得到；真 socket 的用例在 darwin 上一次只收一包（recvfrom），recvmmsg 与批量路径只在 Linux CI 上走到。
  - 下行收包器不分协议族（IPv6 上游同样就绪收、在 Linux 上 recvmmsg 批量收）；默认拦私网时收包器由 `outbound.UDPBatchConn.Receiver()` 给出，只能收，裸 socket 不出 outbound 包；上行批量发送仍只在 IPv4 本地地址时。加密、封装类出站只有 `net.PacketConn`，下行退回阻塞 ReadFrom、常驻 64KB。
- hy2 / TUIC 的 UDP 会话套用户限速（2026-11-09；原来只有 TCP 子流套）：`relayHy2UDP` 收 `core.SpeedLimiters.For(user)` 的桶。上行与 SS 的 UDP 同一做法（`hy2AllowUplink`：`ReserveN`，预支不超过 `udpUplinkMaxDebt` 50ms 就放行、超过就整批丢，不阻塞）——第一版用阻塞 `WaitN`，客户端把上行打满就吃光共用的桶，下行一个令牌拿不到、上游 socket 溢出丢包；下行写回前逐包 `WaitN`（`hy2WaitTokens` 按桶容量分段等，WaitN 要的比桶大会直接报错）。与同一用户的 TCP 共用一个桶，限的是用户不是会话。下行等令牌时持着收包组与卡在 QUIC 发送队列上是同一种占用，受同样的名额约束；冷态小组仍是还组之后才等。SS 的 UDP 由 `ssUDPClientWriter` 自己限，调 `hy2DownlinkUDP` 传 nil，别限两遍。Juicity 的 UDP（`juicity_udp.go`，每条 UDP 流取一次桶）与 AnyTLS 的 UoT（`uotUDPLimits.limiter`）走的是可靠的流，上下行都阻塞 `hy2WaitTokens`：上行等令牌就是对客户端的背压，不像 hy2 的不可靠会话那样要丢。守卫 `TestHysteria2UDPUsesUserSpeedLimit`、`udp_speedlimit_test.go` 的 `TestJuicityUDPUsesUserSpeedLimit` / `TestUOTUsesUserSpeedLimit`（一秒窗口里回来的包不超过桶容量加一秒令牌；拿掉限速器即红。发包要每毫秒一包：一口气灌会把回声侧的 UDP socket 灌溢出，不限速也收不满，用例就空了）。
- hy2 / TUIC 的 UDP 会话逐包复查路由（2026-11-11，对应上游 GHSA-vgrc-hq28-p3xp）：建上游前 `newUDPRouteGuard` 按首包 meta 记下出站 tag，之后 `hy2BatchWriter.add` 在解析之前问 `udpRouteGuard.allows`，目标与最近一个放行的目标不同就换上目标字段再 `selectUDPRoute`，tag 不一致（含 block）丢包、不换上游；同一目标连续发包只比较一次。检查必须放在 add 里、解析之前：放在上游 `WriteTo` 包装层只看得到 IP（域名规则失效），还会挡掉批量与 GSO。守卫只在上行 goroutine 用、不加锁（SS 的会话被读循环与 worker 共用，自带锁，不共用这份）。守卫 `TestQUICUDPRouteCheckedPerDestination`（真 hy2 / TUIC 客户端：首包放行后发往 block 目标的包一个都不出去，之后同会话照常往返、不另建上游；去掉检查即红）、`TestUDPRouteGuardAllows`。
- hy2 `ignore_client_bandwidth`（强制 BBR）：见 pdnd-node-panel 规则的配置字段表；pdnd 只把它交给 fork 的 `ServiceOptions.IgnoreClientBandwidth`，与 `up_mbps` / `down_mbps` 为正时拒绝启动（`hysteria2IgnoreClientBandwidth`），守卫 `hysteria2_bbr_test.go`。
- hy2 HY3 超集（2026-11-11）：`bandwidth_cap_mbps` 让服务端只认这个 Brutal 上限（客户端 `Hysteria-CC-RX` 再高也不采用，防虚报挤占），与强制 BBR 互斥；`adaptive_brutal` 按 `ConnectionStats.SmoothedRTT` 闭环调 Brutal 目标（RTT 超过基准 3 倍且多 20ms 就乘 0.7 降速，RTT 正常后每 30s +10% 试探，不低于 1 Mbps），同样与强制 BBR 互斥；`hy3_caps` 声明支持的扩展能力，认证响应里只回「客户端 ∩ 服务端」的交集，空集合一个头都不写。解析函数在 `kernel/hysteria2.go`，守卫 `kernel/hysteria2_hy3_test.go` 与 fork 的 `adaptive_brutal_test.go`；改动见 pdnd-forks 规则。
- HY3 五项能力的 kernel 侧（2026-11-13，`docs/features/hy3.md`）：`hysteria2Obfs` 认 `obfs.type` 为 salamander 或 obfs2；`hysteria2PortPool` 在 `hy3_caps` 含 portpool 时要求 `hop_ports`（候选 = 主端口 + 跳跃端口，间隔取 `hop_interval`，缺省 30s）；`hy3_caps` 只写 obfs2 而混淆不是 obfs2 按谎报拒绝。tcp-fallback（`hysteria2_tcpfallback.go`）：同端口 `net.Listen("tcp")`，经 `runAcceptLoop` 接客、`serverTLSHandshake`（Web ALPN）握手、限时读 8 字节前言 `hy3wire.TCPPreface`，对上交 `hy3wire.TCPPacketMux`（服务端 `ServeTCPFallback`），对不上经 `serveFallbackHTTP` + `neutralHTTPHandler` 回中性 404。端口登记 `inboundPortKeys` 对开了 tcp-fallback 的 hysteria2 占 `tcp+udp`（判定 `hy3TCPFallback` 放在底座 `port_claims.go`，协议文件引用它）。`hy3_mode`（`hysteria2_masque.go`，11-14）：turbo（缺省）/ masque（只接 RFC 9298 CONNECT-UDP）/ auto（都接），masque 与 auto 配了任何 obfs 即拒绝启动（标准客户端不混淆）；面板 schema 还没加这一项。参考客户端 `pdnd/hy3wire/client` 与验收命令 `cmd/pandora-hy3-probe` 只用 quic-go / http3，不链 sing-quic。
- hy2 / TUIC 与 Shadowsocks（经典与 2022）每用户在途 UDP 会话上限 `udpSessionsPerUser`（1024，`udp_session_quota.go`），挡 fd 与 udp_mem 被单个用户耗尽；超出拒新不踢旧，走 OnConnError 的 limit 分类。
  - Juicity 每个 UDP 目标一条路由（一个上游 socket），按同一上限计；路由没有上行也没有下行 `juicityUDPIdleTimeout`（5 分钟）即回收、归还名额（`juicity_udp.go`，守卫 `TestJuicityUDPRouteIdleReclaim`）。
  - AnyTLS 的 UoT 一个目标算一个会话，该用户在同一入站上的全部 UoT 流共用名额；超额或发往某个目标失败只丢那个包、经 onDrop 记一条，不关流；目标空闲 `uotUpstreamIdleTimeout`（5 分钟）回收（`uot_bridge.go`）。名额与该目标的 socket、读 goroutine、读缓冲同时释放：只有把目标移出表的一方归还名额，读 goroutine 靠 done 退出，客户端不读下行时也不滞留。守卫 `TestUOTTargetsBoundedByUserUDPQuota`、`TestUOTQuotaSharedAcrossStreamsOfOneUser`、`TestUOTReclaimedTargetsReleaseReaderWhenConsumerStalls`、`TestUOTIdleTargetsReclaimed`。
- Hysteria2 认证前的约束在 `internal/nativewire/hysteria2/service.go`（fork 改动明细见 pdnd-forks 规则文件）：认证前每条请求流读请求头限时 10 秒（`DefaultPreAuthHeaderTimeout`，超时只拒那条流，不关连接）；未认证且没有在途请求的连接空闲 75 秒关（`DefaultPreAuthIdleTimeout`，取 nginx keepalive_timeout，有请求在途不计时）；认证前在途请求至多 32 条（`preAuthMaxInflight`，多出的 H3_REQUEST_REJECTED）；HEADERS 声明长度超过 32KB 拒（`preAuthMaxHeaderBytes`，H3_EXCESSIVE_LOAD）。没有「握手后 10 秒未认证即关」：那样会误杀伪装站点的正常长连接（`TestPreAuthActiveMasqueradeConnSurvives`）。其余守卫 `preauth_test.go`、`preauth_idle_test.go`。
- `internal/nativewire` 的 hy2 / TUIC 服务端在 QUIC 连接断开时关掉其上全部 UDP 会话（`closeUDPSessions`）：会话 ctx 来自服务而非连接，不关要等 udpTimeout（5 分钟）才收尾，期间占着上游 socket、在线设备与会话名额（`TestOnlineDevicesWiringUDP` 守着）；置 `udpClosed` 与拷列表在同一把 `udpAccess` 里，之后到的包不再建会话（TUIC quic 中继模式会在单向流 goroutine 里建，`TestNoUDPSessionAfterClose`）。
- 内核里直接用包级 `slog.*` 的日志（缓冲告警、关停、panic）靠 main 的 `installLogger` 把进程 logger 设成 slog 默认才是 `level=` 格式、受 log_level 约束；标准库 log 包转进来的输出按 WARN 记，log_level=warn 时不被吞（`logger_test.go`）。能拿到注入 logger 的地方优先用注入的。
- 包装 quic-go 的监听 socket 时必须保留批量与 GSO：任何只实现 `net.PacketConn` 的包装都会让 quic-go 退回逐包 ReadFrom / WriteTo（每 Gbps 多约一核）。测量口径与 harness 见 w9quic 报告（回环、私网目标放开）；生产默认拦私网时走 outbound 的带检查批量接口，GSO 消息同样逐条过 guard。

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

## 内核层助手（fwhelper，DEF-502）

- 主进程没有网络管理权限，只写 `/var/lib/pandora-native/defense/rules.json`（`fwhelper.Rules`：严格固定格式 JSON，字段见 `rules.go`，永远不是 nft 语法）。root 助手 `pandora-native defense-apply` 由 `pandora-native-defense.path`（PathChanged）与 `.timer`（60 秒）触发：校验 → `Compile(now)` → 渲染脚本 → `nft -c` 预检 → 单事务应用；表缺失时退回 `/var/lib/pandora-native-defense/last-good.json`。结果写 `status.json`，被标记的扫描来源写 `scanners.json`（都是 0644，节点只读）。
- 新加规则字段要同时改 `Validate`/`Compile` 的上限与前缀下限（IPv4 /8、IPv6 /16）、`render.go`、`mutate-fwhelper.sh`；封禁项用绝对时间 `expires_unix`，不要写相对 TTL（助手重跑会把相对 TTL 续命）。嵌套前缀由 `prefix.go` 拆成互不相交，总元素数上限 40 万，超了整份拒绝而不是截断。
- 检测集合在重复应用时保留（不 flush），静态集合 flush 后重填；集合类型不兼容时只在预检通过后才删除重建。IPv6 的扫描键是 /64。观察模式（`Scan.Drop=false`）只标记，不丢包。
- 单元不能开 PrivateNetwork（要改宿主的表）；只放 AF_NETLINK，能力集 CAP_NET_ADMIN + CAP_DAC_OVERRIDE，`ReadWritePaths=-/var/lib/pandora-native/defense`。`defense_unit_test.go` 守着这些加固项，改单元要同步。
- 真 nft 的测试在新网络命名空间里跑，没有 root 会跳过（变异会存活），所以 `mutate-fwhelper.sh` 要 root 下跑。端到端：`docs/node-defense/lab/defense-helper-e2e.sh <仓库根>`（会占用 `/var/lib/pandora-native*` 与 `/usr/local/bin/pandora-native`，结束时清理）。
- 方案对比与参数的来龙去脉见 `docs/node-defense/ADR-001-port-scan-detection.md`。

## 内核层桥接（DEF-503，`kernel/defense_fw.go`、`defense_fw_run.go`）
- 节点侧只做两件事：把「本机配置 + 各面板规则表 + 认证成功过的来源 + 自己在服务的 TCP 端口」合成助手认的 `fwhelper.Rules`（纯函数 `buildFirewallRules`），内容变化才原子写出（0600，最短间隔 `fwMinWrite`=15 秒）；读助手的 `status.json` 与 `scanners.json`，把新标记的来源作为 `syn_scan` 信号（权重 30，一次到 L2）送进来源守卫与上报窗口。`main.go` 里 `go kernel.RunKernelFirewall(ctx, log)`，本机配置没开时每轮只是一次原子读。
- 开关只看本机文件 `defense.json` 的 `kernel_fw.enabled`（缺省关；面板打不开它）。`fwActive`：`kernel_fw` 开且 L4 或 L5 的生效状态不是 off。关闭（含从开到关、含上个进程留下启用文件而这次关着）时把文件改写成 `enabled:false`，助手据此拆表；从没用过且没有文件就什么都不写。节点退出不拆表：重启期间内核里的丢弃继续有效，条目自带 TTL。
- 映射：L4 enforce → 扫描判定会丢（`Scan.Drop`）；monitor → 只标记；deny 只收 L4/L5 级、该级生效状态是 enforce、没带 `ReasonObserve`、没过期的条目，到期时刻取规则自己的墙钟 `Deadline.Unix()`（同一份规则每次合成结果一致，不会因取整抖动被当成「变了」），条数超过上限留到期最晚的。never-block 先放固定网段（本机、内网、链路本地、组播）、本机配置 `never_block`，再放认证成功过的来源（IPv4 /32、IPv6 /64，排序后截断到助手的 8192）。没有任何服务端口时扫描判定关掉（否则每个 SYN 都算打到没监听的端口）。
- **放行名单溢出必须整层退化**（I1）：认证来源超过 `fwhelper.MaxNeverBlock` 时，被截断的那些在内核里没有豁免，而 deny 与扫描判定照样会丢它们的新连接。所以 `fwNeverBlock` 返回「是否截断」，`buildFirewallRules` 在截断时把 `Scan.Drop` 置 false 并清空 `Deny`——这一轮内核只标记、不丢包；`syncRules` 用 `warnOnce("neverblock-truncated", …)` 记一条 WARN（同一条只记一次）。**不要**把这里改回「照样丢」：宁可这一刻不拦，也不能赌溢出的是哪些来源。进程内防御按来源逐条判，没有这个上限，不受影响。守卫 `TestFirewallNeverBlockOverflowFailsSafe`、`TestChaosNeverBlockOverflowFailsSafe`，变异体 `c-never-truncation-not-reported`、`c-never-overflow-still-drops`。
- 助手的 never-block 不设前缀宽度下限（放得再宽也只会少丢，且 `fc00::/7` 本来就比 deny 的 /16 下限宽）；deny 仍是 IPv4 ≥/8、IPv6 ≥/16。
- 助手没装、目录不可写、快照过期都只记一条日志（同一条错误只记一次，恢复后清掉），不影响进程内的防御。`FirewallStatsNow()` 已删（没有调用方，DEF-701 要展示时再按需加）；上报里只带 `KernelFWScanFlags`。
- 真内核端到端 `TestKernelFirewallEndToEnd`（root + nft，新网络命名空间，回环上加几个源地址）：扫描者被标记并发信号、之后什么都被丢；普通新用户、宿主上别的服务（节点不知道的端口）、认证过的用户、本机回环不受影响；L4 规则丢与撤；规则覆盖认证过的用户时他仍放行；只观察与 monitor 不进内核；关闭后表被拆。变异检查 `docs/node-defense/mutate-fwbridge.sh`（root 下跑，不得有 SURVIVED）。

## ClientHello 指纹（DEF-601，`internal/tlsfp`、`kernel/defense_fp.go`）
- `internal/tlsfp` 是纯解析与哈希（无 I/O、无全局状态，输入不可信）：`ParseHandshake` 把 ClientHello 解成 `Hello`（记录层的 `ParseRecord` 自 1f64510f 起只在 `record_test.go` 里给测试向量用，生产里 REALITY 与标准库都直接给握手消息），`JA4()` 给 FoxIO 的 JA4（TCP/TLS：`a` 版本 + SNI + 套件数 + 扩展数 + ALPN 首尾，`b` 排序套件的 SHA-256 前 12 位，`c` 排序扩展（不含 SNI/ALPN）+ 原序签名算法的前 12 位；GREASE 一律忽略）。算法用 Chrome 公布的套件哈希 `8daaf6152771` 与完整指纹 `t13d1516h2_8daaf6152771_02713d6af862` 核对过。标准库的 TLS 入站拿不到原始字节，用 `FromClientHelloInfo` 还原，测试对每个客户端预设逐个核对它与原始字节解析结果一致。
- `Classify` 只认两类：`knownScanners`（nmap 7.94 真实探测向量里形状规则漏掉的 JA4，向量在 `testdata/*.hex`，由 `docs/node-defense/lab/capture-scanner-hello.sh` 在实验室抓取）和 `structural` 的两条形状规则（无 SNI 无 ALPN 且套件 ≥40 扩展 ≤3 的枚举；协商上限 ≤TLS 1.1 的无 SNI 无 ALPN hello）。**宁可漏掉，也不能把真实用户当成扫描器**：改规则或加指纹前，`TestClassifyNeverFlagsRealClients`（utls 的 Chrome/Firefox/Safari/iOS/Edge/360/QQ/Android/随机化预设各握手 25 次，带与不带 SNI）与 curl/openssl 向量必须仍然通过；表里每一项必须是形状规则漏掉的（测试守着）。masscan 不发 ClientHello（连上后等服务端说话），所以没有 TLS 指纹，靠内核层端口扫描判定。
- 接线：REALITY 在 `reality.Config.OnClientHello`（`handshake_server.go` 的 `readClientHello` 解出 hello 之后、版本协商之前，所以只会说 TLS ≤1.1 的探测也看得到；调用时持有镜像锁，回调不得 panic 或阻塞）；TLS 入站在 `withInboundWebALPN` 返回的配置里把 `withHelloObserver` 挂在 `GetConfigForClient` 前面（原有回调照常链式执行；trojan、vless、vmess、anytls 都经过它）。标准库在调用回调前就拒掉 SSLv3 的 hello，所以 TLS 入站看不到 SSLv3 探测（只留下 `tls_garbage`），REALITY 入站看得到。
- 命中发 `scanner_fp` 信号（场景编号 12，权重 15：单次不限制来源，第二次到 L2）。信号只进来源评分，不直接丢连接。防御总开关关闭时不解析也不计数；`fpInspected` 数被解析过的 hello（测试用，断言开关关着时为 0、开着时每个 hello 恰好一次）。观测里的 `recover` 是兜底，没法注入 panic，不在变异范围内。
- 变异检查 `docs/node-defense/mutate-fp.sh`（75 个：解析、JA4、分类、标准库适配、接线、面板评分与名称；面板侧的名字与常量对照用例在 `node/wire`）不得有 SURVIVED；等价变异体要换掉而不是留着。

## 灰名单规则的节点执行（DEF-602，`kernel/defense_grey.go`、`nodeapi/defrules` 的 Grey 操作）
- `defrules.Table` 把灰名单（级别 2 / 3）与丢弃规则（级别 4 / 5）分开存、分开查：`Current()` 只含丢弃规则，`Grey()` 只含灰名单；`Entries()`（给内核层）与熔断都只看丢弃规则。更长前缀的灰名单条目不能遮住更短前缀的丢弃规则，灰名单永远进不了内核丢弃集合。
- `denyBySourceRules` 先查丢弃规则（命中且该级为 enforce 才丢），放行后再 `greylistBySourceRules`：多个面板的表取最高级（同级时真处置压过只观察），守卫关着 / 熄火、该级 off、never-block 都不动；带 `ReasonObserve` 只计 `wouldGrey`；否则 `seedFloor` 把来源分数抬到该级门槛（`sourceDegradeFails` / `sourceTarpitScore`），**只抬不降、不累加**，认证成功过的来源不动，并记 `peak` 让最短停留期生效。之后的限制全部走已有的 L2 / L3 逻辑（只限制未认证连接、半衰期回落），灰名单自己不丢连接。
- `seedFloor` 自带 `recover`，守卫自己出 panic 时放行并计入熄火阈值；没命中的热路径零分配（`TestGreylistLookupAllocatesNothing`）。计数 `greyApplied` / `wouldGrey`（测试经 `defense_helpers_test.go` 的 `GreyStatsNow()` 读）。
- 规则包里有 Grey 操作时旧版节点整包拒收（见 module-node.md「外部情报灰名单」的发布顺序）。变异检查 `docs/node-defense/mutate-greylist.sh` 不得有 SURVIVED。

## 对抗与混沌套件（DEF-801 / DEF-802，`kernel/defense_adversarial_test.go`、`defense_chaos_test.go`）
- 对抗套件把设计 §7 的六种扫描行为经**真实入站**重放，断言只有两件事：来源被处置到哪一级（`levelOfSource`）、耗时量级（3 秒上界）。新增协议或改接入点时，在 `defense_adversarial_test.go` 里补一条对应的真实入站用例；不要用直接灌信号代替（`TestAdversarialMultiPortSweep` 是唯一例外，它走的是生产同一条失败漏斗）。每条攻击性用例都要有对照面：`TestAdversarialRealClientFromNoisyRangeStaysClean` 守「不抓错」，`TestAdversarialSharedNATProtectsRealUser` 守「`markGood` 不能被拿掉」——后者是取舍的钉子，改 NAT 相关逻辑前先看它。
- 混沌套件的统一手法：先造故障，再让真实客户端走一次完整往返（TLS + Trojan 认证 + 双向字节）。注入故障时只能用**配置、文件、时钟、内存上限**这几类手段，不要去换全局引擎（见下条）。空规则包是合法的「只同步 key」，不是坏包，别往坏包表里加。
- **测试夹具的全局引擎约束**：`withDefense` / `newTestGuard` 会换掉进程级 `defaultSourceGuard`，`newFWHarness().setCfg` 也走这条路；而生产入站 goroutine 直接读这个全局（`inbound_tls.go` 的 `withHandshakeDeadline`）。所以**入站一旦开始接客，就不得再调 `withDefense` / `setCfg`**——`-race` 会报「测试换全局 vs 入站读全局」。需要在同一用例里同时要防火墙桥接和防御层时，用 `newTestGuard(t, mutate)` 一次装好（`chaosEnforce` 里带 `KernelFW`），桥接读的就是这份配置。
- 读来源条目必须持分片锁：`entryOf` 只适合「确认条目存在」，拿到指针后在锁外读任何字段（`levelOf`、`hs`、`score`）都会与 `signal()` 竞争。用 `levelOfSource` / `handshakesOf` / `scoreOf` 这类持锁辅助。
- `mutate-guard.sh` 的 `runp8` 跑 `TestAdversarial|TestChaos` 全量（不加 `-short`）；改这两个套件或改引擎的处置路径后，整个脚本（现在 39 个变异体）必须零 SURVIVED。变异体被杀死不算完——若某个变异体暴露的是**断言缺口**（测试本不该通过却通过），先补断言再算通过。

