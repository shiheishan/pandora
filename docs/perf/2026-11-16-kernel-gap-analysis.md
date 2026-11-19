# pdnd 与 Pandora 内核（mihomo 分支）对照表（2026-11-16，只读初表）

范围：只做目录、依赖、协议清单、代码规模的盘点，**没有逐协议读实现、没有跑对比**；下面凡标「待查」的都是还没证实的判断。
目的：回答「两边谁的实现更好、哪些该互相吸收」，先把事实摆平，再逐项决定。

## 1. 两边的角色与规模

| 项 | pdnd（节点端） | Pandora 内核（mihomo v1.19.33 分支） |
|---|---|---|
| 角色 | 服务端：入站、面板下发、计量、防御；另带一组出站（落地用） | 客户端：规则、路由、TUN、DNS、各协议出站，另有一组入站监听 |
| 协议代码 | `kernel/` 约 2.5 万行、213 个测试文件；`outbound/` 约 2.9 千行 | `adapter/outbound` 约 1.2 万行、`transport` 约 5.5 万行、`listener` 约 1.5 万行（上游自带，测试文件很少） |
| 三个自有协议 | hy3、fless、fraw 的唯一实现（`hy3wire`、`flesswire`、`frawwire`） | 经 `third_party/pandora` 手动同步的副本，没有自己的实现 |
| 底座库 | sagernet 系：sing 0.8.14、sing-quic 0.6.1、sing-vmess 0.2.8，REALITY 用 xtls；hy2 是仓库内 `internal/nativewire/hysteria2`（apernet quic-go） | metacubex 系：sing 0.5.8、sing-quic、sing-tun、quic-go 分支；另间接引入 sagernet sing 0.8.14 |

要点：**两边建在不同的库栈上**。同名协议的实现不是同一份代码的两个版本，不能直接互相替换，只能按能力逐项移植或对拍。

## 2. 协议覆盖对照（按是否只有一边有）

| 协议/能力 | pdnd 服务端 | mihomo 分支 | 备注 |
|---|---|---|---|
| hy3 / fless / fraw | 有（唯一实现） | 经副本原生出站 | 无「谁更好」问题，问题是副本同步 |
| hysteria2（含端口跳跃） | 有，`kernel/hysteria2*`、`*_hop*` | 有，出站与监听都有 | 两份独立实现。客户端侧已有同服务端对拍（见第 2.1 节）；服务端侧对拍见第 2.2 节 |
| hysteria2 masque、TCP 回落 | 有 | 有 masque 出站；回落待查 | 待查 |
| tuic、trojan、vless、vmess、ss、ss2022、anytls | 有（入站，含 vision、xhttp、mux、2022 全套 UDP） | 有（出站为主，监听也有） | 角色不同；服务端特性（回落、重放过滤、会话配额）多在 pdnd |
| shadowtls、mieru | 有 | 有 | 待查 |
| juicity、naive | 有（服务端） | 未发现 | 只在 pdnd |
| wireguard、ssh、snell、shadowquic、sudoku、trusttunnel、kcptun、mkcp、restls、openvpn、tailscale、zerotier | 未发现 | 有 | 只在 mihomo，客户端用不到的不必吸收 |
| 节点防御（防火墙、灰名单、指纹、端口占用）、按用户计量、面板下发 | 有 | 无 | 服务端专有，不适用客户端 |
| UDP GSO、重放过滤（布隆）、会话配额 | 有（`datagram_gso*`、`replay_filter*`） | transport 里有同名线索，待查是否同一用途 | 待查 |
| TUN、DNS、规则集、分流 | 无 | 有 | 客户端专有 |

## 2.1 已有实测：客户端协议性能对照（同日，`2026-11-16-client-protocol-comparison.md`）

客户端一律是 Pandora 内核，服务端一律是同一个 pdnd 进程，所以它比的是「mihomo 客户端上不同协议」，**不是**「pdnd 实现 vs mihomo 实现」。可直接引用的结论（3 轮中位数，1 核香港测试机，噪声约 10%）：

| 对比 | 结论 | 对本表的含义 |
|---|---|---|
| hysteria2 原生 vs HY3（走 UDP，修复后，1 轮） | 吞吐持平（430 对 411～458 Mbps）；客户端每 GB CPU 下行持平，上行 HY3 约 1.6 倍（原因推测，未追） | pdnd 的 hy3 服务端路径与 mihomo 客户端配合没有明显劣势；上行 1.6 倍是待追缺口 |
| hysteria2 原生 vs tuic 原生 | 吞吐、每 GB CPU 基本相同（约 440～450 Mbps，约 1.1 万 ms/GB） | 两者在 mihomo 客户端上表现相当，服务端是 pdnd |
| vless-reality-vision 原生 vs Fless | 吞吐都约 1 Gbps；Fless 客户端每 GB CPU 多约 20%，服务端多 35～50% | Fless 比成熟原生协议重一点，不是数量级差距 |
| Fraw | TCP 100～180 Mbps，UDP 约 6 Mbps，空闲媒体模式每秒约 500 次唤醒 | 已知重型协议，空闲省电见 `2026-11-16-fraw-idle-power-plan.md` |

没覆盖：原生 anytls（mihomo 客户端鉴权不通，未测成）；手机真实耗电。

## 2.2 hysteria2 服务端对拍实测（同日，pdnd vs mihomo 自带服务端）

同一台 1 核香港测试机做服务端，同一个 Pandora 内核客户端（另一台 1 核机），同一套 hysteria2 配置；只换服务端进程。3 轮中位数（括号为跨轮范围），每个服务端各跑两个客户端配置（A/B，互为重复）。原始数据在维护者本机测试目录，不入库。

| 项 | pdnd | mihomo 服务端 | 结论 |
|---|---|---|---|
| TCP 下行 | 417 Mbps（384–437）/ 417 | 449 / 458 Mbps | mihomo 略高约 8%，接近噪声（约 10%） |
| TCP 上行 | 371 / 380 Mbps | 361 / 355 Mbps | 持平 |
| 4 流下行 | 427 / 415 Mbps | 452 / 453 Mbps | 同下行 |
| UDP 29 Mbps 丢包 | 0.09% / 0.00% | 2.17% / 1.41% | **pdnd 明显更好** |
| UDP 服务端 CPU/GB | 约 8.1 万 ms | 约 9.0 万 ms | pdnd 少约 10% |
| TCP 服务端 CPU/GB | 下行约 1.2 万、上行约 1.45 万 ms | 下行约 1.2 万、上行约 1.5 万 ms | 持平 |
| 空闲服务端 CPU | 约 134 ms/分 | 约 50–55 ms/分 | mihomo 低（pdnd 带面板心跳与计量，口径不同，**不是同口径对比**） |
| 客户端 | 两边客户端 CPU/GB、内存基本相同 | | 客户端侧无差别 |

读法：单机 TCP 吞吐两边同量级，没有「pdnd 服务端更快」的证据；pdnd 的优势在 UDP 丢包与 UDP 路径 CPU，这和批量收发、GSO、缓冲检查的设计方向一致。空闲 CPU 不可直接比较。

## 3. 初步判断（待证实）

1. 整体合并代码没有收益：角色不同、库栈不同，合并会同时拖大两边。
2. 重叠只有「同名通用协议」。其中真正可能互相补的是 hysteria2、tuic、shadowsocks 这类两边都有完整实现的，要逐项对拍：特性清单、边界处理、测试覆盖、性能。pdnd 一侧测试密度明显更高（213 对 42 个测试文件，但量不同，仅作参考）。
3. 三协议副本是目前最大的维护风险：手动同步，两边容易漂移。优先把它改成按版本直接依赖。
4. 客户端用不到的 mihomo 协议（wireguard、ssh 等）不需要吸收进 pdnd；pdnd 的 juicity、naive 若客户端要用，才需要给 mihomo 分支加出站。

## 4. 建议的逐项对拍清单（下一步，需用户选）

| 项 | 对拍内容 | 产出 |
|---|---|---|
| A hysteria2 | 特性（混淆、跳跃、masque、回落、UDP 分片、重连）、测试、同机性能 | 缺口表 + 谁吸收谁 |
| B tuic | 同上 | 同上 |
| C shadowsocks / ss2022 | UDP 路径、重放、特性 | 同上 |
| D 副本同步 | `third_party` 改依赖的可行性：go.mod 版本冲突、replace、构建 | 方案与风险 |
| E juicity / naive | 客户端是否需要 | 决定要不要加出站 |

不做：没有证据前不改任何代码、不动线上、不推送。
