# 服务端只读盘点：pdnd、新协议、节点防御、安全中心、性能（2026-11-20）

只读：没改代码、没动线上、没跑压测。事实来自 `STATUS.md`、`docs/node-defense/features.json`、`docs/kernel-roadmap-2026-11-16.md`、`docs/perf/` 报告、`docs/features/G-security.md`、代码目录，以及线上库只读查 `pg_stat_statements`（统计累计值，起点 11-14）。推测与未验证单独标出。目的是给用户一张「缺什么、哪里慢、先做哪些」的清单，由用户定范围。

## 1. 节点防御

| 项 | 事实 |
|---|---|
| 清单完成度 | `features.json` 40 项里 37 项通过；未过 3 项：DEF-803 金丝雀（香港再日本，观察一周，enforce L2/L3 再 L4，真实客户端与字节对账，回滚演练）、DEF-804 工业级收尾（72 小时浸泡、压力、热路径开销、内存预算）、DEF-805 独立审计与发版审查 |
| 线上状态 | 国内机房策略仍是「仅观察」；拦截报告开关关着；防御处置为拦截模式；「自己的机器」0 条 |
| 约束 | 清单规则写明 DEF-804 要在功能完成之后做；DEF-803 动线上节点，需用户明说 |
| 路线图口径 | 11-16 路线图写「防御本阶段不动，需要时再纳入」，现在用户要求纳入 |

缺口：三协议（hy3、fraw、fless）各一条「经真实适配器触发的防御场景」用例（11-20 对照文档已列，未做）；客户端断线重连风暴是否被当扫描（先测）；封国内机房「会被封」的来源里 4 个只靠 7 天自动豁免，转 enforce 前要处理（见 STATUS 第 13 行）。

## 2. pdnd 与新协议

| 项 | 事实 |
|---|---|
| 线上版本 | 48 台在线 `2026.11.13-487b1fdb`；炸鸡入口三台 `2026.11.19-d3a3b14f`；离线的日本 zou1、zou2 要补升级 |
| 三协议就绪 | hy3、fless、fraw 面板 stable，按 `proto_*_v1` 门禁投放；Fless 跨机器长期资源与独立互通验收未完成；Fraw 媒体模式不再作 UDP 首选 |
| Fraw UDP | 11-17 已改代码并实测达标（29 Mbps 丢包 0.4%～0.7%），**未合 main、未发布**；新旧混用时收益只在改过的一侧 |
| Fraw TCP | 单流约 91 Mbps，客户端每 GB CPU 是 tuic 的 4.2 倍；空闲 CPU 是 tuic 的约 10 倍。差距来自 SCTP 消息条数上限与逐包 sendto，已有诊断 |
| HY3 | 上行 CPU 约为原生 hysteria2 的 1.6 倍（原因未追）；TCP 回落服务端 62% CPU 在逐包 TLS 记录与系统调用 |
| 旧协议对拍 | 六个旧协议服务端 TCP 吞吐与 CPU 与 mihomo 持平；pdnd 内存小（33～40 MB 对 49～68 MB）；**唯一明确落后（11-16 测时）**：vless-reality-vision UDP 贵约 33%～42%，anytls UDP 约 21%；vless UDP 已于 11-16 改为按流复用上游 socket（服务端 CPU 约降 47%，已在 main），anytls 剖析见账本 11-20「vless/anytls UDP 追因」；空闲每分钟多约 100 ms CPU（含模拟面板心跳，不能直接当线上数字） |
| 测试覆盖（测试文件数） | kernel 230、internal 55、flesswire 27、node 22、outbound 20、panel 18、frawwire 18、core 12、hy3wire 6、route 3、clientinput 2、access 2、nettune 1。hy3wire 与 route、access 相对源码偏薄（推测，未核实源码量） |
| 超大文件 | 单文件 >30 KB 的源文件仅 5 个：面板 `app/wire.go`、`node/protocol/validate_kernel.go`，pdnd 的 `reality`、`realityquic` 里上游 fork（豁免）；面板两个要核对是否超 800 行上限 |
| 性能闸门 | 11-16 第一遍总评「退回」（5 退化、10 改善，疑似噪声），第二遍结果未出；STATUS 称本次发布未跑、本机无面板闸门环境 |

## 3. 面板与安全中心（线上库热点）

线上 `pg_stat_statements` 累计耗时前列（只读，调用次数与总耗时为 11-14 起累计）：

| 查询 | 调用 | 总耗时 | 平均 | 备注 |
|---|---|---|---|---|
| 写 `access_daily`（节点访问留证） | 27.1 万 | 2272 s | 8.4 ms | 总耗时第一；另有 18 次 COPY 共 218 s（单次约 12 s，推测是每日备份或导出，未核实） |
| 订阅/证书状态物化 CTE（`WITH v AS MATERIALIZED`） | 96.8 万 | 1513 s | 1.6 ms | 调用最多 |
| 防御来源画像查询（`SELECT host(source) … hits`） | 5.9 万 | 717 s | 12.1 ms | 平均最慢的一类高频读 |
| 更新 `quota_balances` | 35.1 万 | 610 s | 1.7 ms | |
| 写 `node_traffic_reports` | 36.5 万 | 385 s | 1.1 ms | 另有 COPY 18 次共 182 s |
| 防御小时汇总 `hour_start … count(DISTINCT source)` | 9222 | 197 s | 21.3 ms | |
| 共享 IP 检测（`WITH shared AS … node_usage_daily`） | 936 | 169 s | 180.9 ms | 单次最重 |

另见 STATUS：奥地利面板机 CPU 常被同机其他面板挤满，慢 SQL 先看 `/proc/pressure/cpu` 再下结论（记忆与 pandora-online 技能同口径）。压缩任务 `node_metrics`、`node_traffic_reports` 每天 04:14 UTC 跑。

安全中心功能清单（`G-security.md`）：已上线项很多；计划但未做：管理员 2FA、DoH 取消分类 B 批；「AI 画像」只是占位（用户 11-12 定保留）。Cloudflare 托管质询的真站走查未做；人机验证真服务商端到端未跑。分销账号在订阅级判定后仍是「建议封禁」，是否误判待用户看；`127.0.*.*` 来源登录 150 次待查。

## 4. 性能（现状与缺口）

- 容量回归：路线图 S5「10 万连接级」要作为发版固定项，**当前闸门是否含该场景未核实**。
- 闸门：`panel/tests/perf/gate/` 场景约 30 分钟一轮；STATUS 记录近几次发布均未跑闸门（用户定「不跑，直接发」）。
- 热路径体量：最耗时的是节点上报写入链路（`access_daily`、`node_traffic_reports`、`quota_balances`、`node_traffic_hourly`），均为「调用多、单次不重」，优化空间在合批与索引而非单条查询（推测，需 EXPLAIN 与闸门证据）。

## 5. 缺什么（汇总）

1. 防御：三项未过；三协议防御场景用例；封国内机房转 enforce 前的豁免处理。
2. 协议：Fraw UDP 改动未合 main；Fless 跨机与独立互通；HY3 上行 CPU 与回落批量写；vless/anytls UDP 落后 mihomo；Fraw TCP 与空闲耗电差距。
3. 节点端版本：48 台停在 `2026.11.13-487b1fdb`，与 main 差一批（含 net-tune、网段重传、Fraw UDP）；升级必须用户明说，先金丝雀。
4. 安全中心：2FA、DoH 分类 B 批、分销判定误判待看、真站目测与人机验证端到端。
5. 性能：闸门第二遍结果；闸门含不含 10 万连接；留证写入链路合批评估。

## 6. 建议分批（待用户定，不是已授权）

每批开工前写清目标数字与终止条件，达标就停。

| 批 | 内容 | 终止条件（建议） | 是否碰线上 |
|---|---|---|---|
| A 性能基线与收口 | 补跑闸门第二遍；确认 5 项退化真假；对 `access_daily`、`quota_balances`、画像查询做 EXPLAIN 与同机对照 | 候选与基线噪声内持平，或每个退化项有改前改后数 | 只读线上 |
| B 防御补测 | 三协议各一条经真实适配器的防御用例；重连风暴不被当扫描 | 6 条用例过，红绿各做一次 | 否 |
| C 协议优化 | 合 Fraw UDP 改动进 main；vless/anytls UDP 追因；HY3 回落批量写 | 同机 A/B 有数，不退化 | 否（合 main 与发布另问） |
| D 防御金丝雀与浸泡 | DEF-803、804、805 | 清单 40/40，72 小时无泄漏 | **是**，须用户明说 |
| E 安全中心收尾 | 分销判定误判、127.0.* 来源、2FA 评估 | 按用户定的范围 | 视项而定 |
| F 节点端分批升级 | 金丝雀一台观察 24 小时，再逐台 | 真实客户端验收通过 | **是**，须用户明说 |

先做 A 与 B（都不碰线上节点），再让用户决定 C、D、F 的顺序。

## 7. 本次没做

没跑性能测试；没核对 hy3wire、route、access 的源码覆盖率；没核对面板两个大文件的行数；没读 Android 端；`access_daily` COPY 的来源没查。
