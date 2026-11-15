---
paths:
  - "pdnd/internal/reality/**"
  - "pdnd/internal/realityquic/**"
  - "pdnd/internal/nativewire/shadowtls/**"
  - "pdnd/internal/nativewire/anytls/**"
  - "pdnd/internal/nativewire/hysteria2/**"
  - "pdnd/internal/nativewire/tuic/**"
---

# pdnd 里 fork 来的第三方代码

## 上游基点

基点 = 2026-09-22 初次导入（f1390b3）时的 fork 文件与上游逐个候选 diff（只比 fork 里有的文件，先把上游 import 路径换成本仓库路径），差异最小的那个；2026-10-08 核实。go.mod 里同名模块只给对照测试用，版本**不等于**基点（anytls 即是反例）。合上游时从这里的基点取「基点..目标」的 diff，合完更新本表并在提交说明写上目标 commit。

| fork 目录（pdnd/internal/） | 上游 | 基点 | 导入时相对基点的差异 |
|---|---|---|---|
| `reality` | github.com/XTLS/REALITY | commit 9234c772ba8f（2026-03-22，即 go.mod 的 `v0.0.0-20260322125925-9234c772ba8f`）；下一个提交 393f8de 把 `tls.go` 的 8192 缓冲改成 17KiB，fork 仍是 8192 | 164 行：删 `config.Show` 调试打印、`config.Clone()`、伪造 NewSessionTicket 的 `pskModeDHE` 判断、原生 REALITY 客户端字段、`QUICServer` 构造；独有 `handoff.go`、`quic_reality.go`、`reality_client.go` 等 |
| `realityquic` | github.com/apernet/quic-go 的 `v0.59.0-mod-rename` 分支（无 tag；master 停在 v0.51） | commit db4786c77a22（2026-02-17，即 go.mod 的 `v0.59.1-0.20260217092621-db4786c77a22`）；下一个提交 20e2c69 在 `connection.go` 多一行 `SetMaxDatagramSize`，fork 没有 | 114 行：约 20 个文件把 `crypto/tls` 换成 `internal/reality`、`connection.go` 的 `mtuDiscoverer != nil` 判断、`http3/transport.go` 改用 `standardTLSState`；独有 `http3/tls_state.go`、README |
| `nativewire/shadowtls` | github.com/SagerNet/sing-shadowtls | commit fcd445d33c11（2025-05-03，`v0.2.1-0.20250503051639-fcd445d33c11`，sing-box v1.13.14 同版本） | 0 行（逐字节一致） |
| `nativewire/anytls` | github.com/anytls/sing-anytls | **v0.0.11**（130d2e61b889）。go.mod 的对照客户端是 v0.0.13；v0.0.12 起上游把 `pipe/`、`skiplist/` 挪进 `internal/`，fork 仍是旧布局 | 9 行：`service.go` 口令查找加 `userAccess` 读写锁 |
| `nativewire/hysteria2` | github.com/SagerNet/sing-quic 的 `hysteria2/` | v0.6.1（907fec5e8e6b，2026-03-30；与 go.mod 一致） | 11 行：`service.go` 用户表读写锁、import 排序。2026-10-14 起只保留服务端：上游的 `client*.go` 与 `internal/protocol` 里只给客户端用的函数已删，合上游时这部分 diff 跳过 |
| `nativewire/tuic` | github.com/SagerNet/sing-quic 的 `tuic/` | v0.6.1（同上；单看 tuic 与相邻的 ec3b222、2afc335 并列，按 hysteria2 定） | 8 行：`service.go` 用户表读写锁 |

导入之后本仓库在基点之上的改动（合上游时要保住）：

- hysteria2 TCP 半关闭（2026-11-14）：新增 `stream_halfclose.go` 的 `serverConn.CloseWrite` 只发 FIN，`service.go` 的 Read 将包装前的 EOF 归一成 `io.EOF`，避免 core.Relay 把正常 FIN 当错误整流关闭；kernel/hysteria2 取消 NoHalfClose。完整 Close 仍中止读写。守卫 `kernel/hy3_halfclose_test.go` 经真实 NativeCore/SOCKS5/目标 TCP 半关闭后读取响应；合上游保住，不把 Full Close 替换为半关闭。

- reality：d3119d3（拒绝的握手转发到 dest）、eb24309（Vision 切原始 socket）、c6291f8、09317d5；新增 `coalesce_test.go`、`mlkem_handoff_test.go`（客户端只带 X25519MLKEM768 混合 key share 时 `ServerHandoff` 走完认证、协商结果是 X25519MLKEM768；Xray 的 chrome / firefox 指纹同时带普通 X25519，走不到这条分支。合上游时 `authenticateHandoff` 与 `handshake_server_tls13.go` 合成服务端握手的混合组分支要保住，改完跑它）。
- realityquic：只有 137dcf1、bad0abf 改注释与链接。
- shadowtls：f8173f0（认证前限时）；新增 `service_test.go`。
- anytls 2026-11-14 Fless 复用补强（开发中）：client.go 的认证/目标头写入响应请求取消，不让未入池认证卡住；ServiceConfig 增可选 MaxIncomingStreams / StreamHeaderTimeout，Session.MaxIncomingStreams 在创建子流 goroutine 之前判限额，超限关闭会话。0 保留原 AnyTLS 行为，Fless 显式启用256流/10秒目标头；不改AnyTLS帧和cmdFIN，Fless目标确认及半关闭封在子流内。会话池清理改为可取消ticker，Close等待清理任务退出，避免关闭后仍睡30秒；不改变会话回收间隔或wire。守卫 client_cancel_test.go、session/limit_test.go、session/client_lifecycle_test.go。
- anytls 11-15 数据竞争修复（`session/stream.go`、`client.go`）：上游 `CreateStream` 在流登记进会话之后才写 `dieHook`，`Read`/`Write` 无锁读 `dieErr`，会话并发关闭（`closeLocally`）时两处都是数据竞争（Fless 多子流 race 测试撞出）。改为 `dieMu` 保护死亡状态与钩子、`dieErr` 原子读，`setDieHook` 遇到已结束的流立即执行钩子。行为不变：对端 cmdFIN 先到时本地 `Close` 仍返回 `net.ErrClosed`（与上游一致，调用方按正常收尾处理）。合上游时保住；守卫 kernel `TestFless*` 的 race 运行。
- anytls：8da0e00（超 64KB 拆帧、控制帧 deadline）；其中 `stream.go` 的 FIN 与 dieHook 顺序、`util/version.go` 版本串是从 v0.0.13 手工同步的，不是整体升到 v0.0.13。ad189f58（`service.go` 子流目标地址读不出时回 cmdSYNACK 中性失败再关流，上游直接 return、流滞留到会话结束；失败文字与 kernel 的 `errAnyTLSStreamRefused` 同一句）；新增 `service_test.go`。
- hysteria2：0b8a840、d7991ac、c8b3871、b525f86、17f7af1、1acb247、5daa37c（UDP 热路径、增量用户表、`dgram` 分片、空闲回收）；新增 `idle.go`、`salamander_batch_*.go`。8350c9e（并发 /auth：`authenticated` 改 `atomic.Bool`，认证在 `connAccess` 内判定、只成功一次，之后的 /auth 照旧回 233 但不改 `authUser`，`loopMessages` 只起一个；回归用例 `kernel/quic_dualauth_test.go` 的 `TestHysteria2ConcurrentDualAuthKeepsFirstUser`，靠 -race 抓）。3e0b2ef（`MaxIncomingStreams` 由 1<<60 改为导出常量 `ServerMaxIncomingStreams` = 1024，挡认证前 http3 每流一个 goroutine 的放大；守卫 `kernel/quic_preauth_hy2_test.go`）。cb75d0f（认证前约束：`handleConnection` 不再调 `http3.Server.ServeQUICConn`，改用公开的 `NewRawServerConn` 自己收流——控制流与 SETTINGS 与原来一样，单向流照旧交 `HandleUnidirectionalStream`，双向流在 `serveStream` 里先 Peek 帧类型再走 `dispatchStream` / `HandleRequestStream`；认证前每条请求流读请求头限时 `ServiceOptions.PreAuthHeaderTimeout`（缺省 10 秒，超时只拒那条流，`ServeHTTP` 与 `dispatchStream` 进入后撤掉）、未认证连接按空闲关 `ServiceOptions.PreAuthIdleTimeout`（缺省 75 秒，取 nginx keepalive_timeout；没有在途请求才计时，有请求在途的不关；r5 起取代 r4 的「握手后 10 秒未认证即关」）、认证前在途请求上限 `preAuthMaxInflight`（32，多出的流 H3_REQUEST_REJECTED）、认证前 HEADERS 声明长度上限 `preAuthMaxHeaderBytes`（32KB，H3_EXCESSIVE_LOAD）；守卫 `preauth_test.go`、`preauth_idle_test.go`）。合上游时若上游改了 http3 的 `handleConn`，对照 `serveStream` 同步。
- hysteria2 HY3 超集（2026-11-11，`service.go` + 新增 `adaptive_brutal.go`、`internal/nativewire/hy3/caps.go`）：认证成功时若 `ServiceOptions.ServerCaps != 0`，在响应头写 `Hysteria-Caps`（客户端与服务端能力位交集，`hy3.Capability.String()`）与 `Hysteria-BW`（生效的 Brutal 目标 bps，0 不写）；`ServerCaps == 0` 时一个头都不写，响应与纯 HY2 完全一致。Brutal 分支的目标速率 `rx` 先夹到 `ServiceOptions.BrutalCapBPS`，再 `SetCongestionControl`。`AdaptiveBrutal` 开着时每条连接起 `brutalController`（1 秒 ticker，读 `(*quic.Conn).ConnectionStats()` 的 `SmoothedRTT`：前 2 秒只采基准 RTT；之后 RTT 超过基准 3 倍且多 20ms 以上就把目标乘 0.7，击穿到 `BrutalMinBPS` 为止；RTT 恢复后每 `BrutalProbeInterval` 在 `[minBPS, declared]` 内 +10% 试探；探测抬上去的目标再次触发降速时只回落到上次稳定值（`stable`），不再乘 0.7，一次探测最多回退到稳定点，避免探测把速率砍掉 23%）。**不用 `PacketsLost` 判**：2026-11-11 本机 netns 实测（虚报 10Gbps、线路 100Mbps）里它恒为 0，BrutalSender 不接丢包统计这条链，RTT 才是队列堆积的直接信号。控制器用 `s.quicConn.Context()` 结束，不用 `connDone`（后者只在 `closeWithError` 时关）。`BrutalCapBPS` 是**每用户总预算**，不是每连接上限：`BrutalCapBPS > 0` 时 Service 建 `brutal_budget.go` 的 `brutalBudget`，按该用户当前 Brutal 连接数平分（下限 `minBrutalShareBPS` = 1 Mbps），连接加入 / 离开都重算并重建已有连接的 sender；份额只降不升，回升走原来的试探周期。没有它时同一用户开 N 条连接就是 N 倍 cap（2026-11-11 实测单连接 cap=50 生效、两条连接各 50）。合上游时保住 `ServeHTTP` 里 `writeHY3Headers` 与 Brutal 分支的夹取顺序。
- hysteria2 HY3 五项能力（2026-11-13，用户定；设计 `docs/features/hy3.md`，线格式在公开包 `pdnd/hy3wire`，本目录只放服务端落点，文件都是新增的 `hy3_*.go`）：
  - obfs2（`hy3_obfs2.go`）：`ServiceOptions.Obfs2Password`，与 Salamander 互斥，开了能力位自动带 obfs2。`salamander_batch_linux.go` 的批量混淆层泛化成 `batchObfsConn` + `packetObfs` 接口（Salamander 与 obfs2 共用，照常 recvmmsg + GSO；GSO 段不补长；`open` 返回负数的包长度置 0，quic-go 当空包丢）；没有批量接口时 obfs2 用 `hy3wire.NewObfs2Conn`。握手包（长包头）查时间窗与 nonce（`hy3wire.ReplayGuard`）。
  - DATAGRAM 出口（`hy3_link.go`）：`udpPacketConn` 不再直接 `quicConn.SendDatagram`，经 `datagramLink`——`connLink`（每连接一份；协商了 fec 经 `hy3wire.FECEncoder`，单包上限扣 `FECOverhead`；`dgram.Limit` 从每会话挪到每连接）或 `mpGroup`。会话表改成 `udpTable`（原 `udpAccess`/`udpClosed`/`udpConnMap` 三个字段），会话组成员共用组的表，`closeUDPSessions` 在组里只退组、最后一个成员走了才 `closeAll`（连接结束会调两次，都安全）；`handleUDPMessage` 遇到组内别的成员刚建好的同号会话就用它；冗余模式每会话一个 `hy3wire.DupFilter`。上行 `loopMessages` 协商了 fec 先过 `FECDecoder`。
  - 协商（`hy3_negotiate.go` 的 `negotiateHY3`）在 `ServeHTTP` 写完 HY3 头、`WriteHeader` 之前调，按交集装 fec / portpool（`ServiceOptions.PortPool`、`PortPoolInterval`，进程随机密钥挑子集）/ mp（`mpRegistry.join`：令牌对、同一用户、未满 4 个才并入，否则另开一组）。
  - tcp-fallback（`hy3_tcpfallback.go`）：`ServeTCPFallback(pc)` 在同一个 Service 上再起一个 `quic.Transport`（不开重置、不回版本协商），`Close` 一并关。TCP 接客、TLS 与前言在 kernel `hysteria2_tcpfallback.go`。
  - masque 模式（2026-11-14，`hy3_masque.go`，线格式判定在 `hy3wire/masque.go`）：`ServiceOptions.MASQUEMode`（Off 缺省 / Only / Auto）。开了时 `handleConnection` 给 `http3.Server` 开 `EnableDatagrams`（SETTINGS 声明 H3_DATAGRAM），`ServeHTTP` 开头把扩展 CONNECT + `:protocol=connect-udp` 交 `serveMASQUE`：`Proxy-Authorization`（Bearer 口令或 Basic 的口令部分）查同一张用户表，等对端 SETTINGS 带 H3_DATAGRAM（3 秒），接管请求流，`masqueConn` 收发 Context ID 0 的 HTTP Datagram，交 `handler.NewPacketConnectionEx`；任何不合格都交伪装站。DATAGRAM 只能一个读者，所以连接级互斥：masque 认证置 `authenticated` + `masque`（之后 hy2 /auth 走已认证分支、不起 `loopMessages`），hy2 认证过的连接不接 CONNECT-UDP；Only 模式下 hy2 /auth 交伪装站。没头部余量时（内核下行 `buf.As`）用池化缓冲拼 Context ID，不用栈数组（经接口传下去会逃逸）。守卫 `hy3_masque_test.go`（真 http3 客户端：Bearer / Basic 往返、拒绝走伪装站、未开时不声明 H3_DATAGRAM、Only 拒 hy2、masque 连接再 /auth 后数据报仍归请求流）与 `BenchmarkMASQUEEcho`（有无余量每包分配相同）。
  - 合上游时：`packet.go` 的 `sendMessage` / `writePacket` 保住经 `link` 发、`service_packet.go` 保住 FEC 解码与会话组表，`service.go` 保住 `handleConnection` 的收尾 defer 与 `negotiateHY3` 的位置。守卫：`hy3_obfs2_linux_test.go`、`hy3wire/*_test.go`、kernel `hysteria2_obfs2_test.go`、`hysteria2_hy3_caps_test.go`、`hysteria2_tcpfallback_test.go`。
- tuic：74d7256、c8b3871、b525f86、1acb247、5daa37c；新增 `idle.go`。1281aac（认证前不放大：`MaxIncomingStreams` / `MaxIncomingUniStreams` 由 1<<60 改为 1024；认证完成前单向流在 `loopUniStreams` 里逐条只读 2 字节头、认证流当场校验、Packet / Dissociate 流暂存到认证后再起 goroutine，双向流认证后才 Accept；单向流头按字节读、不再借 32KB 缓冲）；新增 `preauth_test.go`。同一提交顺带消掉上游的并发认证 panic（两条认证流各起 goroutine、都过「未认证」检查，第二次 `close(authDone)` 即 panic；回归用例 `kernel/quic_dualauth_test.go` 的 `TestTUICConcurrentDualAuthDoesNotPanic`）。91b6eec 加认证前暂存上限 `preAuthMaxParkedUniStreams`（64，超出即关连接；读完 FIN 的暂存流不再占流额度，不设上限会涨到认证超时）。 9b28a93（认证失败「unknown user」不再带 UUID：用户 UUID 就是口令；守卫 `authlog_test.go`）。合上游时 `service.go` 的 `loopUniStreams`、`handleUniStream`、`loopStreams` 冲突要保住这几点。
- hysteria2 / tuic 从 sing-quic 摘的上游修复（10-21，基点仍是 v0.6.1，不整体升 0.7）：7db04f8d（两边 `serverConn.Close` 关流后设过去的写截止，解开被流控卡住的 Write）、55132c73（tuic `writePacket` 的 udpStream 分支：会话 ctx 结束时设写截止）、2afc335e（hysteria2 `salamander.go` 两处 `password` 封住容量）。以后整体升到 0.7.x 时这三处与上游一致，冲突取上游。暂不整体升的原因：quic-go mod.6 起 conn 带 `syscall.Conn` 就用 fd 直接 sendmsg，绕过 `salamander_batch_linux.go` 的混淆写（`SyscallConn()` 正是给读侧批量用的），没有公开钩子；上游给出发送钩子或出漏洞时再升（TASKS #18）。
- hysteria2：`NewService` 在开 DATAGRAM 时设 `AssumePeerMaxDatagramFrameSize`（常量 `assumedPeerMaxDatagramFrameSize` = 1200；11-11，随 quic-go 升 mod.5，取自 apernet/hysteria 697203f，sing-quic v0.6.1 没有）：兼容不发 max_datagram_frame_size 的官方 hysteria 客户端（v2.8.2 起）。合上游时保住这一行；守卫 `kernel/quic_omit_datagram_hy2_test.go`。
- hysteria2：`Service.listen` 自建 `quic.Transport`（11-11，照 sing-quic 主线 5a4e02e1e 的 ListenWithOptions，v0.6.1 用的是 `qtls.Listen`）：开混淆时 `DisableVersionNegotiationPackets`、不设无状态重置（对随机探测一字不回）；不开混淆时用进程随机的 `StatelessResetKey`（失效连接立刻收到 reset 重连）。`Close` 同时关 listener 与 transport。整体升 0.7.x 时取上游写法；守卫 `kernel/quic_hy2_transport_test.go`。
- hysteria2：`salamander_batch_linux.go` 的底层从 `*net.UDPConn` 收敛为 `batchUDPConn` 接口（11-11，hop 第二批）：裸 UDP socket 经 `udpBatchConn` 补 recvmmsg，kernel 的跳跃聚合连接直接用自己的 ReadBatch；混淆层仍只暴露自己的方法，不透出未混淆的收发。

## 共同约束

- 保持上游的文件划分，不按本仓库习惯拆分、合并或重命名文件：为了能对照上游、合上游。`internal/reality` 与 `internal/realityquic` 因此整目录豁免 800 行规则（pdnd 根 `linelimit_test.go` 的 `lineLimitExemptDirs`）；目录改名或删除要同步那张表。
- 许可证文件原样保留：`internal/reality` 的 `LICENSE`（MPL-2.0，fork 自 XTLS/REALITY）与 `LICENSE-Go`（它本身基于 Go crypto/tls）两份并存；`internal/realityquic` 保留 apernet/quic-go 的 MIT `LICENSE`；`internal/nativewire/shadowtls` 保留 sing-shadowtls 的 GPL-3.0 `LICENSE`，连同上游的 README、Makefile 不动；`anytls`、`hysteria2`、`tuic` 各自目录下的 `LICENSE` 同样保留。
- govulncheck 看不到 fork：上游（或 crypto/tls、quic-go）出公告时，要人工到对应目录查同样的代码（对照表见 deps-upgrade skill 第 1 节）。

## realityquic（fork 自 apernet/quic-go）

- 存在的理由是把 TLS 事件接到 `internal/reality` 而不是标准库 crypto/tls。
- 从上游同步时只改 Go import 路径与 `go:generate` 的包路径；指向上游 issue / PR / wiki 的网页链接保持指向 quic-go 原项目（细节见目录内 README）。
- 目录内不带测试；升级后要重跑 `kernel` 的 `TestNativeRealityH3RoundTrip`。

## nativewire/shadowtls（fork 自 sagernet/sing-shadowtls）

- 唯一生产调用方是 `kernel/shadowtls.go`，只走 v3；v1/v2 与客户端只留给测试与对拍，不对外暴露。
- 本仓库加的改动是认证判定前限时（`ServiceConfig.HandshakeTimeout`）。限时原则：认证判定之前等对端的步骤按 HandshakeTimeout 超时；回落到诱饵、以及对外看起来就是诱饵会话的中继（v2 握手中继、v3 等首个 HMAC 帧）一律不限时——真站点不会 10 秒掐断空闲 TLS 会话，掐了就是指纹。守卫在 `service_test.go`（`TestServiceDecoyRelayOutlivesHandshakeTimeout` 等）。
- `DefaultHandshakeTimeout` 只是兜底，口径以 kernel 显式传入的 `inboundHandshakeTimeout` 为准。

## anytls、hysteria2、tuic（nativewire 下的另三个 fork）

- 边界与 `dgram/` 等自研包的区别见 `internal/nativewire/README.md`；生产调用方是 `kernel/` 里对应的适配器。
- 共同的本仓库改动是用户表的同步发布（热更新用户与认证读不竞争）；hysteria2 / tuic 的 UDP 路径改动多，合上游时冲突主要在 `packet.go`、`service_packet.go`。
- 改完要跑 `internal/nativewire/...`、`-tags interop` 的 AnyTLS 组（`TestAnyTLSNativeClientTCPAndUOTUDP`），hysteria2 / tuic 还要在 Linux 测试机上复测 UDP。
- 这几个目录不进 lint 与死代码检查：`pdnd/.golangci.yml` 的 `exclusions.paths`、`pdnd/.deadcode-ignore` 与本文件头的 `paths:` 各有一份同样的清单，新 fork 一个目录三处一起加。
