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
- hy2 / TUIC 与 Shadowsocks（经典与 2022）每用户在途 UDP 会话上限 `udpSessionsPerUser`（1024，`udp_session_quota.go`），挡 fd 与 udp_mem 被单个用户耗尽；超出拒新不踢旧，走 OnConnError 的 limit 分类。
  - Juicity 每个 UDP 目标一条路由（一个上游 socket），按同一上限计；路由没有上行也没有下行 `juicityUDPIdleTimeout`（5 分钟）即回收、归还名额（`juicity_udp.go`，守卫 `TestJuicityUDPRouteIdleReclaim`）。
  - AnyTLS 的 UoT 一个目标算一个会话，该用户在同一入站上的全部 UoT 流共用名额；超额或发往某个目标失败只丢那个包、经 onDrop 记一条，不关流；目标空闲 `uotUpstreamIdleTimeout`（5 分钟）回收（`uot_bridge.go`）。名额与该目标的 socket、读 goroutine、读缓冲同时释放：只有把目标移出表的一方归还名额，读 goroutine 靠 done 退出，客户端不读下行时也不滞留。守卫 `TestUOTTargetsBoundedByUserUDPQuota`、`TestUOTQuotaSharedAcrossStreamsOfOneUser`、`TestUOTReclaimedTargetsReleaseReaderWhenConsumerStalls`、`TestUOTIdleTargetsReclaimed`。
- Hysteria2 认证前的约束在 `internal/nativewire/hysteria2/service.go`（fork 改动明细见 pdnd-forks 规则文件）：认证前每条请求流读请求头限时 10 秒（`DefaultPreAuthHeaderTimeout`，超时只拒那条流，不关连接）；未认证且没有在途请求的连接空闲 75 秒关（`DefaultPreAuthIdleTimeout`，取 nginx keepalive_timeout，有请求在途不计时）；认证前在途请求至多 32 条（`preAuthMaxInflight`，多出的 H3_REQUEST_REJECTED）；HEADERS 声明长度超过 32KB 拒（`preAuthMaxHeaderBytes`，H3_EXCESSIVE_LOAD）。没有「握手后 10 秒未认证即关」：那样会误杀伪装站点的正常长连接（`TestPreAuthActiveMasqueradeConnSurvives`）。其余守卫 `preauth_test.go`、`preauth_idle_test.go`。
- `internal/nativewire` 的 hy2 / TUIC 服务端在 QUIC 连接断开时关掉其上全部 UDP 会话（`closeUDPSessions`）：会话 ctx 来自服务而非连接，不关要等 udpTimeout（5 分钟）才收尾，期间占着上游 socket、在线设备与会话名额（`TestOnlineDevicesWiringUDP` 守着）；置 `udpClosed` 与拷列表在同一把 `udpAccess` 里，之后到的包不再建会话（TUIC quic 中继模式会在单向流 goroutine 里建，`TestNoUDPSessionAfterClose`）。
- 内核里直接用包级 `slog.*` 的日志（缓冲告警、关停、panic）靠 main 的 `installLogger` 把进程 logger 设成 slog 默认才是 `level=` 格式、受 log_level 约束；标准库 log 包转进来的输出按 WARN 记，log_level=warn 时不被吞（`logger_test.go`）。能拿到注入 logger 的地方优先用注入的。
- 包装 quic-go 的监听 socket 时必须保留批量与 GSO：任何只实现 `net.PacketConn` 的包装都会让 quic-go 退回逐包 ReadFrom / WriteTo（每 Gbps 多约一核）。测量口径与 harness 见 w9quic 报告（回环、私网目标放开）；生产默认拦私网时走 outbound 的带检查批量接口，GSO 消息同样逐条过 guard。
