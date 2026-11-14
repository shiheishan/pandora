# HY3：Hysteria2 的自有超集

> 本文为 2026-11-13 历史功能设计。2026-11-14 核实后的线格式、能力边界及客户端缺口见 [HY3 实现基线](../protocols/hy3.md)，统一入口见 [三协议规范](../protocols/README.md)。下述「不新开协议名」已被用户要求独立 `hy3` 产品类型取代：当前实现仍复用 `hysteria2` 入站，独立类型在面板暂为预留。旧设计不能作为完整客户端就绪声明。

用户 2026-11-13 定：HY3 做成比 HY2 更先进的新版本，只给我们自己的专属客户端用；五项能力（obfs2、portpool、fec、mp、tcp-fallback）全做。P0（能力协商、Brutal 封顶、自适应 Brutal）11-11 已做，11-13 合进 main。

## 总原则

- **不新开协议名**：节点仍是 `hysteria2`，HY3 是它的超集。不认 HY3 的客户端（sing-box、mihomo、官方 hysteria）连同一个节点，行为与纯 HY2 一样；能力只有「客户端 ∩ 服务端」都声明时才启用。
- **例外是 obfs2**：混淆在 QUIC 握手之前，没法协商。开了 obfs2 的入站只有专属客户端能连，订阅不给第三方客户端下发这类节点。
- **协商**：认证请求头 `Hysteria-Caps`（客户端能力）→ 认证响应头 `Hysteria-Caps`（生效能力 = 交集）。各能力的参数也放在认证请求 / 响应头里，名字都以 `Hysteria-` 开头，见下表。
- **线格式与编解码放在公开包 `pdnd/hy3wire`**（不在 `internal/` 下）：服务端用它，专属客户端（基于 mihomo / sing-box 的 Go 内核）直接 import，两边不会各写一份。服务端协议实现仍在 `internal/nativewire/hysteria2`（fork）和 `kernel/hysteria2.go`。
- **性能**：每项都有基准（`go test -bench`），改数据路径的过性能闸门（同机 A/B）。不开 HY3 能力的节点，数据路径与改前逐字节一致、不多一次分配。

## 五项能力

| 能力 | 解决什么 | 怎么做 | 开关 |
|---|---|---|---|
| `obfs2` | Salamander 只有异或：没有完整性校验，随机探测包会被当成 QUIC 包处理；重放客户端的 Initial 包能让服务端回包，等于确认这里有服务；包长特征和裸 QUIC 一样 | 每个 UDP 包用 XChaCha20-Poly1305 封装（24 字节随机 nonce + 16 字节标签，密钥由口令经 HKDF 派生）；校验不过的包直接丢，不回任何东西。明文头带秒级时间戳，长包头（握手）包查时间窗与 nonce 防重放。小包随机补长，打散长度分布 | 节点配置 `obfs.type = obfs2` + `obfs.password` |
| `portpool` | 跳跃端口写死在订阅里，订阅泄露就全部暴露；所有用户用同一组端口 | 认证响应 `Hysteria-PortPool` 下发**这个用户自己的**端口子集（按用户口令与节点密钥的 HMAC 从跳跃端口里选，最多 8 个）和换端口间隔。管理员改跳跃端口不用用户重拉订阅 | 需要配 `hop_ports`，`hy3_caps` 含 `portpool` |
| `fec` | 有损线路上 UDP（游戏、语音、视频通话）丢一个包就是卡一下；QUIC DATAGRAM 不重传 | 对代理 UDP 的 DATAGRAM 做分组异或校验：每 k 个数据包后发 1 个校验包，组内丢 1 个能当场恢复。数据包不等组满、立即发，不加延迟；组不满时 20ms 后补发校验包。k 由**接收方**在认证头里要（`Hysteria-FEC: k=8`），丢包多的一方要小 k | `hy3_caps` 含 `fec` |
| `mp` | Wi-Fi / 蜂窝切换时 QUIC 连接断，UDP 会话（通话、游戏）跟着断；弱网下单路径不稳 | 第一条连接认证后服务端回会话令牌 `Hysteria-Session`；客户端经另一条路径（另一张网卡、另一个端口）再连一次并带 `Hysteria-Join`，两条连接合成一组。UDP 会话归组所有：一条断了会话不断；冗余模式下下行同时从组内各连接发，上行按包号去重 | `hy3_caps` 含 `mp` |
| `tcp-fallback` | 运营商封 UDP 或 UDP 严重限速时 HY2 完全不通 | 同端口再听 TCP：TLS 1.3（与 QUIC 同一张证书）之后读到 HY3 前言，就把 QUIC 包按「2 字节长度 + 包」装在 TCP 流里，交给同一个服务端处理（认证、TCP、UDP、限速、计量全部照旧）。前言不对按普通 HTTPS 站点回 404 | `hy3_caps` 含 `tcp-fallback`；端口占用变为 TCP+UDP |

已有的 P0：`adaptive-cc`（按 RTT 自适应 Brutal）、`bandwidth_cap_mbps`（每用户 Brutal 总预算）——这两项在服务端生效，第三方客户端走 Brutal 时也受管。

## 认证头一览

| 方向 | 头 | 值 |
|---|---|---|
| 请求 | `Hysteria-Caps` | 客户端能力名，逗号分隔 |
| 请求 | `Hysteria-FEC` | `k=<2..32>`：客户端希望服务端下行用的组大小 |
| 请求 | `Hysteria-Join` | mp：要加入的会话令牌 |
| 响应 | `Hysteria-Caps` | 生效能力 |
| 响应 | `Hysteria-BW` | 服务端认可的 Brutal 目标（bps） |
| 响应 | `Hysteria-PortPool` | `ports=a,b,c;interval=30` |
| 响应 | `Hysteria-Session` | mp：会话令牌（base64url，16 字节） |
| 响应 | `Hysteria-FEC` | `k=<..>`：服务端希望客户端上行用的组大小 |

## 不做（这一轮）

- 不改订阅格式给专属客户端下发 HY3 参数：专属客户端用哪种订阅格式还没定，这一轮只保证**第三方格式里不出现 obfs2 节点**（下发了也连不上）。
- 不做 QUIC 原生多路径（quic-go 不支持）；mp 是应用层的多连接合组。
- 不做 Reed-Solomon 多丢包恢复：分组异或只恢复组内 1 个，够用再说。

## 验收

- 每项：单测 + 经真实 QUIC 客户端（测试里的 HY3 参考客户端，`hy3wire` + quic-go）的端到端用例；第三方客户端（upstream sing-quic hysteria2 客户端）连同一节点仍正常（不开 obfs2 时）。
- 编解码基准：obfs2 每包开销与 Salamander 对比；fec 编码 / 恢复每包开销。
- 性能闸门：obfs2 与 Salamander、fec 开与关的同机 A/B（远端测试机，`perf-gate`）。
