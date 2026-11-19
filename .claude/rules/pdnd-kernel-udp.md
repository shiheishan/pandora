---
paths:
  - "pdnd/kernel/datagram_*"
  - "pdnd/kernel/hysteria2*"
  - "pdnd/kernel/hy2*"
  - "pdnd/kernel/tuic*"
  - "pdnd/kernel/quic_*"
  - "pdnd/kernel/udp_*"
  - "pdnd/internal/udprecv/**"
---

# hy2 / TUIC 的 UDP 收发效率与跳跃包装

> 从 `pdnd-kernel.md` 拆出的小节，文字未改。其余规则在 `pdnd-kernel.md`；完整原文见 `docs/rules-history/`。

> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - Hysteria2 跳跃包装生命周期 → `pdnd-kernel-udp-hop.md`（`pdnd/kernel/hysteria2_hop*`）
> - 空闲 UDP 会话的下行收包（冷态 / 热态、存货表、名额）→ `pdnd-kernel-udp-downlink.md`（`pdnd/kernel/datagram_*`、`pdnd/internal/udprecv/**`）

## Hysteria2 / TUIC 的 UDP 收发效率

QUIC 栈是 sagernet/quic-go（经 sing-quic 与 `internal/nativewire` 的 hy2 / TUIC fork），不 fork quic-go：整份 fork 要给 `connection.go`（3000 多行）加 800 行豁免，需用户授权；本地实验里「同步发送」「ACK 抽稀」对 TCP 没有收益（见 w9quic 报告）。效率改动都在 quic-go 的公开接口之外：

- DATAGRAM 分片按连接的实际上限（`nativewire/dgram`）：用必然超长的缓冲调 `SendDatagram` 问上限（只比长度、不发包），缓存 1 秒；实际只用上限减 `AckMargin`（64）。不留余量时贴上限的 DATAGRAM 碰上带 ACK 的包装不下，quic-go 试 10 次就丢（`TestLimitSizedDatagramsSurviveBidirectionalTraffic` 去掉余量即红）。不要改回上游固定的 1197。
- 上行 UDP 转发（`datagram_udp.go` 的 `hy2BatchWriter`）：同一目标、等长的连续包合成一条 UDP_SEGMENT（GSO）消息，经 `WriteBatch` 的 OOB 交给内核；iovec 直接指向各包不复制。私网拦截仍逐消息判定（一条 GSO 消息同一目标），被拒（EIO / EINVAL 等）时本会话关 GSO、从失败那条起逐条重发。只在 Linux，回归测试 `datagram_gso_linux_test.go`。
- Salamander 混淆在 Linux 上走 `batchSalamanderConn`：自己实现 quic-go 认的 `OOBCapablePacketConn` 与 `ReadBatch`，quic-go 才会照常 recvmmsg 批量收、GSO 发；GSO 写时逐段加盐、段长改为原段长 + 8。它不内嵌 `*net.UDPConn`，未混淆的收发方法一个都不透出。它的 `SyscallConn()` 只是给 quic-go 读侧批量用的：sagernet/quic-go 从 `-sing-box-mod.6` 起见到 `syscall.Conn` 就直接对 fd 发包，会绕过混淆发明文 QUIC，所以 quic-go 最高到 mod.5（11-11 从 mod.4 升，mod.5 只加 DATAGRAM 参数字段）、sing-quic 停在 v0.6.1（用户 10-21 定，详见 pdnd-forks 规则文件 hysteria2 / tuic 那条）；守卫是 Linux CI 的 `TestHysteria2SalamanderBulkTCPAndUDP`，darwin 测不出来。
- hy2 服务端设 `AssumePeerMaxDatagramFrameSize`（1200，同上游 hysteria 697203f）：官方客户端 v2.8.2 起握手不发 max_datagram_frame_size（v2.11+ 仅关 Chrome 模仿时），不设则当对端不支持 DATAGRAM、UDP 下行全断。TUIC 不设。守卫 `kernel/quic_omit_datagram_hy2_test.go`（客户端设 `OmitMaxDatagramFrameSize`，去掉服务端这行即红）。
- hy2 抗探测（调研 #3/#4）：开混淆的入站关版本协商包、不发无状态重置，对随机 UDP 探测一字不回；不开混淆的入站发无状态重置（进程随机密钥，重启后旧连接收不到 reset，等空闲超时，与上游一致）。守卫 `kernel/quic_hy2_transport_test.go`。
- hy2 / TUIC 入站起来后检查 UDP 收发缓冲（`quic_socket_linux.go`）：pdnd 无 CAP_NET_ADMIN，受 `net.core.rmem_max / wmem_max` 限制拿不到 quic-go 要的 8MB，不足一半就 Warn 一次并提示 sysctl。上限由面板的节点安装脚本写进 `/etc/sysctl.d/90-pandora-native.conf`（16MB，面板 `panel/internal/module/node/service/pdnd_install.sh.tmpl` 的系统参数段），手工安装见 `release/README.md`；不要给 unit 加 CAP_NET_ADMIN。
  网络质量参数（bbr、缓冲、队列）2026-11-19 起不在安装脚本里用 shell 补了，改由节点端 `pandora-native net-tune`（`pdnd/net_tune_cmd.go`、`pdnd/nettune`）做，安装脚本在系统参数段末尾调用它（失败只告警）：只有当前拥塞控制是 cubic / reno（还没有 bbr）才调——先 `modprobe tcp_bbr`，内核没有就不动；拥塞控制换 bbr、默认队列在 pfifo_fast / pfifo / bfifo / fq_codel 时换 fq、`tcp_slow_start_after_idle=0`、`tcp_mtu_probing` 至少 1、`tcp_fastopen` 至少 3、`tcp_rmem` / `tcp_wmem` 与 `rmem_max` / `wmem_max` 的上限按内存分档（≥4GB 64MB、≥1GB 16MB、更小 4MB）只调大不调小、`somaxconn` / `netdev_max_backlog` / `tcp_max_syn_backlog` 只调大、keepalive 与 `tcp_fin_timeout` 收紧。已经是 bbr（含别人配好的）、bbr2 等别的拥塞控制、或读不到（容器）整段不动。只写 `net.*` 键，不碰 `vm.*`、透明大页、句柄上限。持久化在 `/etc/sysctl.d/99-pandora-net.conf` 与 `/etc/modules-load.d/pandora-bbr.conf`，旧值存 `/var/lib/pandora-native/net-backup.json`，`net-restore` 原样还原；`net-tune --check` 只看不改，`--force` 已开 bbr 也重写。守卫：`nettune` 包测试与 `net_tune_cmd_test.go`、安装脚本 `TestInstallScriptCallsNetTune`。设计稿 `docs/features/pdnd-host-net-tuning.md`。
- 多面板共用一个 NativeCore 时，各面板经 `core.ScopedCore`（`pdnd/core/scoped.go`）拿视图，入站 tag 加面板专属前缀，所以内核里按 tag 记账的流量、在线、用户名单互不串；内核本身不感知面板，端口登记表仍是进程级、先到先得。规则见 pdnd-node-panel 的「多面板」一节。
- UDP 转发的出站 socket（`newHy2UDPUpstream`）固定申请 `hy2UDPSocketBuffer`（106496，内核记账与读回 212992，即常见发行版的 rmem_default、官方 hysteria 与 sing-box 不调时的大小）。rmem_max 8MB 档下申请 4MB 让 hy2 UDP 下行输官方 hysteria 5–6 个百分点，只改这一项即拉平；持续过载时大缓冲只多收注定在 QUIC 发送侧被丢的包。数据与理由写在常量注释里，改值要带同口径的复测数据。上游 socket 每会话一个，固定申请也让每会话的 udp_mem 记账不随机器的 rmem_default 膨胀。默认拦私网时经 `outbound.UDPBatchConn` 调缓冲，不拿裸 socket。
- 空闲的 hy2 / TUIC UDP 会话不常驻收发缓冲；下行收包的细则在 `pdnd-kernel-udp-downlink.md`，改 `datagram_*` 前先读。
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
