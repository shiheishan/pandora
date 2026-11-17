---
paths:
  - "pdnd/kernel/hy3*"
  - "pdnd/kernel/fless*"
  - "pdnd/kernel/fraw*"
  - "pdnd/kernel/hysteria2.go"
  - "pdnd/kernel/stream_uot*"
  - "pdnd/flesswire/**"
  - "pdnd/frawwire/**"
  - "pdnd/internal/streamframe/**"
---

# NativeCore 数据面：HY3 / HY2 TCP 半关闭、Fless / Fraw 接线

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
- Fraw 客户端出站建会话（`outbound/fraw.go`，11-17）：建会话（信令→ICE→DTLS→SCTP，冷启动实测约 3.4 s）在同一次等待里最多重试 3 次（单次 8 s、总 20 s），等待中的连接排队，全部失败才一起拿 `errFrawConnect`，失败原因经 `Options.Logf` 交宿主（去掉端点地址，不含密钥）。`Warm()`（`outbound.Warmer`）由宿主在节点被选中时调用，后台建好会话，预热出的会话空闲回收放宽到 5 分钟（普通 1 分钟）；没被选中的节点不预热。守卫 `outbound/fraw_warm_test.go`。

- Fraw / ICE 的 UDP socket 缓冲（11-17，`internal/udpbatch/net.go`）：`udpbatch.Net` 建出的每个 UDP socket 把收发缓冲放大到 4 MiB（尽力而为，受系统 `rmem_max` 约束，放不大不报错）。225 ms RTT 实测：默认 208 KB 缓冲下 SCTP 在途数据冲满缓冲，每次传输都有 UDP RcvbufErrors，单流下载只有 10–20 Mbps；放大后无丢包，100+ Mbps，与 HY3 同量级。SCTP 接收窗口（1 MiB）、MinCwnd 等参数在放大缓冲后没有额外收益，不动。守卫 `internal/udpbatch/net_buffer_linux_test.go`。
- ICE UDP 发送微合批与 GSO（11-17，`internal/udpbatch/batch_linux.go`、`gso_linux.go`）：发送协程刚发过（200µs 内）而队里不足 8 个报文时，让出两次再等 30µs 凑批；空闲时不等，延迟不变。此前 1 核机上 sendmmsg 每批约 1 个包（生产者与发送协程交替运行）。在此之上同目的、等长的相邻报文并成一条 `UDP_SEGMENT` 消息（最多 32 段，更短的只能当最后一段），内核或网卡不支持（EIO/EINVAL/EOPNOTSUPP/ENOPROTOOPT/EMSGSIZE）时第一次失败即永久退回普通 sendmmsg。开关：`PDND_UDP_MICROBATCH=0`、`PDND_UDP_GSO=0`、`PDND_UDP_BATCH=0`。收包侧 GRO 没做。守卫 `gso_linux_test.go`。
- 节点出站 UDP 中继 socket（`outbound/direct.go`、`hostnet`）也调 `udpbatch.EnlargeBuffers`：默认约 200 KB 缓冲在读协程被延迟几十毫秒时溢出，29 Mbps UDP 丢包 80% 的主要原因。受 `rmem_max` 约束时，有权限（root）就用 `SO_RCVBUFFORCE/SO_SNDBUFFORCE` 强制设到 4 MiB（`buffer_linux.go`），仍放不大就记一条 Warn 日志（只记一次，含实际大小）。守卫 `net_buffer_linux_test.go`。

> 从 `pdnd-kernel.md` 拆出，按路径单独加载，文字未改。
