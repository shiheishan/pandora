# 节点防御体系：可行性结论（2026-10-30）

**结论：GO，带 5 项调整（见下）。** 计划见 [DESIGN.md](DESIGN.md)，清单见 [features.json](features.json)，进度见 [progress.md](progress.md)。

## 已经有什么（不重做，复用）
- **节点内来源守卫**（`pdnd/kernel/source_guard.go`，b4c5f463，香港与日本已部署）：按来源降级未认证连接，认证成功过的来源免限。是本体系 L2 的雏形。
- **抗探测回落**：REALITY 转 dest、Trojan/AnyTLS/Naive 回落、握手 10 秒超时、回落总量上限、重放过滤、SS/VMess 排空。
- **订阅网关 node-guard**（`workspace/default/SubSieve/ops/node-guard`）：监控模式默认、人工确认、候选评分（源端口分布、节奏、同 UUID 多网络）、清单 TTL、never-block 名单、nft 预演再 `--apply`。**判定思路与评分信号直接沿用。**
- **云 IP 库**（SubSieve RS-P2）：数据源 metowolf 五家 + RIPEstat 四个 ASN + AWS，单源失败或条数骤降保留旧数据。**ASN/机房清单的数据管线沿用这套防骤降做法。**
- **面板 GeoIP**（`panel/internal/pkg/geoip`，ip2region）：给出国家/省/市/ISP 与网络性质（住宅、机房、教育网、移动）。**没有 ASN**，注释里明确说过「ASN 到性质需要另一份持续维护的映射表」。
- **面板用户行为画像**（`identity` 的 `UserProfile`、`AccessLog`、`IPClusters`）：主动防御一侧，本体系要与之汇总。
- **节点 ↔ 面板 gRPC 会话**（mTLS，`proto/pandora/node/v1/node.proto`）：已有 Hello.features 协商，加新消息不影响旧节点。

## 要调整的五件事
1. **节点只收集和执行，不做分析**（用户 10-30 定）。所以节点里不放 ASN 库；面板把 ASN / 机房策略编译成前缀表下发，节点用前缀树匹配。
2. **「封国内机房 ASN」必须有基础设施豁免**：自家中转入口（腾讯云广州三台、q7 转发）、面板、监控探针（Komari）、用户自己的中转机，都在国内机房 ASN 里。豁免来源 = Komari 资产清单 + 手工名单 + 「机房来源但认证成功过」的自学习。没有它，第一天就会把自己的中转封掉。
3. **端口扫描要封，但应用层看不到关闭端口的 SYN**：要发现扫描需要内核层（nft 动态集合限速，或 NFLOG）。节点主进程不应拿 `CAP_NET_ADMIN`，所以走**根权限小助手 + 路径单元**（与现有在线升级助手同一模式）。这一块必须先做 spike 再定方案。
4. **UDP 来源可伪造**：QUIC / Hysteria2 / TUIC / mKCP 的来源地址在握手校验前不可信，只能用于观察与降级，**不进入封禁**。TCP 在 accept 之后才计数，伪造 SYN 毒化不了。
5. **自动封禁默认关**：沿用 node-guard 的「监控模式默认、显式开启导出」。每一级处置都能单独在面板里切 `off / monitor / enforce`，先在香港跑监控一周再开。

## 最大的三个未知，与最便宜的验证
| 未知 | 最便宜的验证 | 对应特性 |
|---|---|---|
| 端口扫描检测用 nft 动态集合还是 NFLOG，在 1GB 机型上的开销与误报 | 日本机或香港机上写一份 nft 规则集 + 本机另一台发 nmap/masscan，量 CPU、命中、误报（只在测试窗口，非压测） | DEF-501 |
| ASN 数据源：iptoasn（公有领域）与 RouteViews pfx2as 哪个更新快、体积与许可合适 | 各下一份，比体积、前缀数、与 ip2region 的运营商一致率 | DEF-301 |
| 国内机房 ASN 清单的误封率（是否有用户经国内机房 IP 来） | 先在面板里用现有在线 IP 上报与访问日志回放：统计近 30 天认证成功的来源里有多少落在「国内机房」 | DEF-305 |
