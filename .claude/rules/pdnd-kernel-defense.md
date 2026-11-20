---
paths:
  - "pdnd/kernel/defense_*"
  - "pdnd/kernel/source_guard*"
  - "pdnd/kernel/probe_*"
  - "pdnd/kernel/accept_proxyproto*"
  - "pdnd/kernel/inbound_tls_ech*"
  - "pdnd/fwhelper/**"
  - "pdnd/internal/tlsfp/**"
  - "pdnd/defense_*"
---

# NativeCore 节点侧防御（pdnd/kernel）

> 从 `pdnd-kernel.md` 拆出的小节，文字未改。其余规则在 `pdnd-kernel.md`；完整原文见 `docs/rules-history/`。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 防御数据质量（基础设施折桶、PROXY protocol、子原因）→ `pdnd-kernel-defense-quality.md`（`defense_config*`、`accept_proxyproto*`、`defense_quality*`）
> - 面板规则执行点、灰名单规则的节点执行 → `pdnd-kernel-defense-rules.md`（`defense_rules*`、`defense_grey*`）
> - 内核层助手与桥接 → `pdnd-kernel-defense-fw.md`（`pdnd/fwhelper/**`、`defense_fw*`）
> - ClientHello 指纹 → `pdnd-kernel-defense-fp.md`（`pdnd/internal/tlsfp/**`、`defense_fp*`）
> - 对抗与混沌套件 → `pdnd-kernel-defense-tests.md`（`defense_adversarial*`、`defense_chaos*`、`defense_helpers*`）

## 认证失败的回落

- ECH 只经 `applyInboundECH`（`inbound_tls_ech.go`）装进 base `tls.Config`，在 `loadInboundTLSConfig` 返回前与 AnyTLS 构造 base 时各调一次；之后 Web ALPN 派生配置 `Clone` 会带上它。不要在握手路径上改 `EncryptedClientHelloKeys`。REALITY（`internal/reality/**`）与 QUIC 类入站不接 ECH。
- Trojan / AnyTLS / Naive 认证不过、或不是本协议客户端，一律交给 `probe_fallback*.go`：配了 `fallback` 由回落站点应答，没配是中性 404；不回 407、不带 realm。
- HTTP 承载的回落里，CONNECT 不走 `httputil.ReverseProxy`：Go 1.26.9 起它对 CONNECT 一律走 ErrorHandler（CVE-2026-56866），回成节点合成的 502 就是指纹。改由 `probeFallbackConnect` 发 `CONNECT /`：只转请求头、不带请求体（探测方在 CONNECT 后面带的字节一个也不进回落站点），专用 Transport 关 keep-alive，回落站点回 2xx 也只转这一个响应、不建隧道。守卫 `probe_resistance_connect_test.go`（h2 与 http/1.1 都带走私字节）。
- 来源防御引擎 `source_guard.go`（进程级 `defaultSourceGuard`；信号模型 `defense_signal.go`；本地配置 `defense_config.go`，节点配置目录下的 `defense.json`，`WatchDefenseConfig` 热加载；设计与待办见 `docs/node-defense/`）：只对**认证之前**的 TCP 连接按来源处置，已认证连接与已建立会话完全不经过它（I1）。键同设备口径 `core.DeviceKey`：IPv4 单地址、IPv6 /64。**信号只在连接失败漏斗 `reportAdapterConnErrorAddr` 里发一处**（`emitSignal`，按 `base.ClassifyConnError` 与错误类型映射成 `Scenario`），适配器不要另写按 IP 的计数；分数 = 各场景权重之和（`scenarioWeights`），10 分钟半衰期，≥5 为 L1 观察、≥30 为 L2 降级、≥100 为 L3 拖延。接入点固定：`withHandshakeDeadline`（TLS 类）与 `RealityListener.startHandshake` 取握手名额（`acquireHandshake`，L2 并发 128→4）和 L3 拖延（`tarpit`，每来源与全局名额有上限，满了退回 L2 行为，拖延期间可被 Close 打断）、`probeFallback.serveConn` 与 REALITY 回落取回落名额（`acquireFallback`，L2 并发 32→2 加令牌桶 1/s 桶深 4）、`onlineDevices.enter` 的 `markGood`（认证成功过的来源 7 天内免限，也不拖延）。名额一律用栈上的 `guardSlot`（热路径 0 分配，`BenchmarkSourceGuardGoodHandshake`），握手结束或转入 dest 转发前就 `release`。UDP 来源只计数、不进表、不处置（I10）；状态只在内存，条目上限默认 65536（`max_sources`，有在途连接的条目不淘汰）。三态 off / monitor / enforce，总开关与各级别取较小者，monitor 只计「本来会处置」；缺省总开关 enforce、L2 enforce、L3 监控（DESIGN 里自动处置缺省 monitor 的阶段性取舍见 `defense_config.go`），坏配置文件保留上一份有效配置。内部 panic 一律 recover 放行连接（I2），累计 10 次整层熄火。重放命中必须用 `base.MarkReplay` 标记（类型 `replayedError`，仍归 auth），漏斗按类型而不是错误文本映射成 `replay_hit`；回落通道撞上字节上限（`relayProbeFallback` 的上下行、HTTP 回落的 `uploadCapNotifier` 与 `cappedReadCloser.onCap`）经 `noteFallbackAbuse` 记 `fallback_abuse`。级别有最短停留 `sourceMinDwell`（2 分钟）：被敌意信号确认过的级别在停留期内不下降，新信号续期。新增入站协议要走这些点并保证失败经漏斗上报，并在 `defense_scenarios_test.go` 里加一条经真实入站触发的用例。测试包默认把总开关关掉（`main_defense_test.go` 的 `TestMain`），守卫测试用 `withDefense` / `newTestGuard` 显式打开并换新引擎。守卫：`source_guard_test.go`（引擎）、`defense_signal_test.go`（场景映射、漏斗、配置解析与热加载）、`defense_scenarios_test.go`（每个场景经真实入站 / 适配器触发，含 UDP 适配器只观察）、`defense_protocol_scenarios_test.go`（hy3 拒绝处理器、fless 身份不一致、fraw 乱码请求各一条经适配器自己的失败点进漏斗并计分；重连风暴：EOF / 已关闭 / 取消 / 限额 / 上游失败不计分，已认证来源连续重置不被处置、不拖延、握手不被限）、`source_guard_wire_test.go`（真 Trojan 入站「扫描器刷到降级后真用户照常连通」、REALITY 握手名额与拖延、`withHandshakeDeadline`、`online_devices` 接入）；变异检查脚本是 `docs/node-defense/mutate-guard.sh`（变异体清单见 progress.md），改引擎前后都要重跑一遍，不得有 SURVIVED。别把失败计数条目的「空闲」阈值改回 1：一次失败后衰减略小于 1，条目会在两次探测之间被删，逐个来的扫描器永远累计不起来（`sourceIdleFails`）。上报窗口的桶里还带源端口比较摘要（`defense_port.go` 的 `portTrack`：相邻两次连接端口相同 / 只大 1～4 的对数，`agg.record` 的最后一个参数是端口；UDP 与多端口合成信号传 0 不采样；给 `core.DefenseBucket` 加字段要先过 `TestDefenseBucketFieldsAreWhitelisted` 的隐私评审）。
- 本机 Go 1.27.1 早于这批修复（h1 服务端 CONNECT 后不关连接，会接着服务流水线请求）：跑这组测试用 `GOTOOLCHAIN=go<go.mod 版本>`（现在是 go1.26.10），与 CI 同版本。
- Shadowsocks（经典 AEAD 与 2022）与 VMess 认证失败（含 salt / authID 重放、SS2022 的身份头查不到用户与时间戳超窗、请求头没读全）不立刻关，返回 `drainAfterReport`，上报之后由 `drainUntilPeerClose`（`replay_filter.go`）读到对端关（排空），关闭发 FIN 而不是带着未读字节的 RST。约束：
  - 读满 `drainMaxBytes`（16MB）即关；读缓冲 2KB（`TestDrainMemoryPerConn`）。
  - 全进程同时排空的上限 `drainMaxConcurrentDefault`（4096），名额满时踢最老的一条放新的进来，不拒新：拒新会让占满名额的一方把别的认证失败逼回 RST（`replay_filter_drain.go` 的 `drainRegistry`，守卫 `TestDrainFullEvictsOldestWithFIN`、`TestDrainRegistryCountUnderChurn`）。
  - 同一来源（IPv4 单个地址、IPv6 /64，`drainSource`）同时排空至多 `drainMaxPerSourceDefault`（16）条，同样踢本来源最老的；同源上限先于全局上限生效（`TestDrainPerSourceCap`、`TestDrainSourceKey`）。
  - 每条排空总时限在 [5, 10) 分钟里随机（`drainMaxDurationDefault` 加 `drainJitterDefault`），与对端行为无关，到点发 FIN 关（`TestDrainMaxDurationClosesWithFIN`）。
  - 各协议的排空用例：`TestShadowsocks*DrainsUntilPeerClose`、`TestSS2022TCP*DrainsUntilPeerClose`、`TestVMess*DrainsUntilPeerClose`。
