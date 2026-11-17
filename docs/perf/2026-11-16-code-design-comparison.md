# pdnd 与 Pandora 内核（mihomo 分支）代码设计对照：性能与消耗（2026-11-16）

范围：只读源码，重点读了 **hysteria2 数据通路、双向转发（Relay）、UDP 收发路径**，其余只做了关键词盘点。
每条结论标明依据；没读到的、没实测的写「待证」。实测数据见同目录 `2026-11-16-client-protocol-comparison.md`，hysteria2 服务端对拍实测另出。

## 1. 结构上的根本差别

| 方面 | pdnd | mihomo 分支 |
|---|---|---|
| 底层 wire 库 | 仓库内自带 fork：`internal/nativewire/hysteria2`（约 4300 行，上游 sagernet sing-quic 的拷贝，加了 Pandora 改动）、tuic、anytls、shadowtls | 直接用 metacubex 的 `sing-quic`（hysteria2 约 2100 行）与 quic-go 分支，**未改** |
| 上游同步 | 不跟上游，自己维护（README 要求发布清单跟踪上游版本、协议与 race 证据） | 跟 mihomo 上游，Pandora 只加 `adapter/outbound/pandora*.go` 等少量文件 |
| 转发 | 自己写的统一 `core.Relay`（约 480 行 + splice） | sing 的 `N.Relay`，没有 Pandora 改动 |
| 度量与控制 | 每用户计量、限速、设备数、防御、面板下发，全在转发里 | 每连接统计 tracker、规则匹配、DNS |
| 设计目标 | 单机承载 10 万级连接（代码注释里有 10 万连接实测） | 客户端，通常几十到几百条连接 |

## 2. hysteria2 路径：有证据的差异

| 点 | pdnd | mihomo（sing-quic） | 依据 |
|---|---|---|---|
| Salamander 混淆与批量收发 | 混淆层自己实现 quic-go 认的批量接口，走 recvmmsg 与 GSO；注释称上游包装「开混淆每 Gbps 要多花约一核」 | 混淆是普通 `net.PacketConn` 包装，只有逐包 `ReadFrom`/`WriteTo` | pdnd `salamander_batch_linux.go` 头注释；mihomo `salamander.go` 的类型定义。**「多花一核」是 pdnd 作者的数，我没有复测** |
| UDP 数据报大小 | 向 quic-go 查真实 DATAGRAM 上限（扣 ACK 位），装得下就不分片 | 固定分片逻辑，`packet.go` 里有 `DatagramTooLargeError` 与分片路径；固定值是否为 1197 字节我没核到 | pdnd `dgram/` 的 README；mihomo `packet.go` |
| 用户表并发 | fork 里给用户表加了同步发布，热更新用户不和鉴权读竞争 | 上游原样 | pdnd README |
| 带宽控制 | Brutal 按用户汇总预算、按连接数平分（`brutal_budget.go`），防「开 N 条连接绕过上限」 | 上游有 Brutal/BBR 选择，无按用户汇总 | 两边文件；mihomo 侧是节点客户端，不需要 |
| UDP 会话空闲回收 | 有（`idle.go`） | 待查 | |
| 监听 socket 缓冲 | 起监听后检查 quic-go 实际拿到的 UDP 缓冲，太小告警 | 无此检查 | pdnd `quic_socket_linux.go` |
| TCP 回落、obfs2、masque、端口跳跃 | pdnd 自有（`hy3_tcpfallback.go`、`hy3_obfs2.go`、`hysteria2_hop*`） | 有 masque 出站、跳跃；其余没有 | 文件清单 |

读出的设计含义：**服务端侧 pdnd 在批量收发、GSO、缓冲上做得更多**，这些是服务端高吞吐场景才有收益；mihomo 作客户端用上游实现是合理的，不需要吸收。两边在 hysteria2 上的实际差距要靠对拍实测确认，不靠读码下结论。

## 3. 转发（Relay）：有证据的差异

pdnd `core/relay.go` 头注释记录了统一转发的原因与做法（来自 10 万连接实测）：

- 每连接 2 个 goroutine（原先 3 个）；缓冲按需借还：空闲连接不占缓冲，TLS 这类有状态源只占 2KB 小缓冲，读满才换 32KB；
- 两端都是裸 TCP 时改走 splice（Linux，字节不进用户态），包括 Vision 直通切换瞬间；
- 流量每搬一块就原子累加，不等连接结束；半关闭与空闲超时有明确规则；
- 同时修了「上行结束后对上游 CloseWrite 断言失败、下行一直阻塞、连接/fd 泄漏」的问题。

mihomo 的 `tunnel/connection.go` 调用 sing 的 `N.Relay`；该实现我没读，**只能确认它不是 Pandora 改过的代码**。对客户端（连接数少）这些优化的收益小，不建议吸收。

## 4. 关键词盘点（仅作线索，文件数不等于质量）

| 线索 | pdnd 含该关键词的非测试文件数 | mihomo 分支 |
|---|---|---|
| recvmmsg / sendmmsg / 批量 | 15 | 0 |
| UDP GSO | 23 | 3 |
| 原子计数 | 44 | 15 |
| sync.Pool / 缓冲池 | 26 | 56 |
| splice / 零拷贝 | 38 | 55 |
| 日志调用 | 21 | 75 |

pdnd 有 Go 内存软上限自动设置（`runtime_tuning.go`，按 10 万连接实测活跃堆定的）；mihomo 分支没有。mihomo 日志调用远多于 pdnd：客户端默认日志级别下的开销、Android 上的耗电影响，我没测。

## 5. 对「合并」问题的结论（基于读码，待实测验证）

1. 两边优化方向不同：pdnd 向「单机多连接、高吞吐、可计量」优化，mihomo 向「规则丰富、协议多」。把 pdnd 的服务端优化搬进客户端基本没有收益。
2. 值得吸收的方向集中在**两边都会碰到的路径**：hysteria2、tuic 的 UDP 数据报大小逻辑、监听缓冲检查，以及客户端侧的出站拨号与 UDP 路径。要不要吸收由对拍数据决定。
3. 三个自有协议的副本同步是代码层面最该先解决的重复（见 `2026-11-16-kernel-gap-analysis.md` 第 4 节 D）。

## 6. 没覆盖

没读：tuic、vless、trojan、ss 等其余协议的数据通路；mihomo 的 UDP NAT 表、`tunnel` 的统计与规则匹配开销；pdnd 的 `kernel/datagram_*`（UDP 转发路径）的细节；GC/内存的实测对比。
