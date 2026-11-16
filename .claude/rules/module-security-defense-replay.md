---
paths:
  - "panel/internal/module/security/service/defense_replay*"
  - "panel/internal/module/security/service/defense_risk*"
  - "panel/internal/module/security/service/defense_exempt*"
  - "panel/internal/module/security/service/defense_own*"
  - "panel/internal/module/security/service/defense_profile*"
  - "panel/internal/module/security/service/defense_scanner_sources*"
  - "panel/internal/module/security/repo/defense_exempt*"
  - "panel/internal/module/security/repo/defense_own*"
  - "panel/internal/module/security/repo/defense_profile*"
  - "panel/internal/module/security/repo/scanner_sources*"
  - "panel/internal/module/security/handler/defense_exempt*"
---

# 安全模块 · 节点防御：误判回放、豁免、来源画像与信号

## 误判回放与基础设施豁免（迁移 00074；防御体系 DEF-305/306）
- 目的：启用「封国内机房」之前，先知道通过认证的真用户里有多少来自机房网段，并保证自家基础设施永远不被自动规则封。代码在 `service/defense_replay.go`（记录、回放、门禁）、`service/defense_risk.go`（四级风险）、`service/defense_exempt.go`（豁免与过滤）、`service/defense_own.go`（自己的机器）、`repo/defense_exempt.go`、`repo/defense_own.go`。
- 记录：node 的 `IngestOnline` 成功后把本批留下的条目的地址交给 `RecordAuthSources`，对这些通过认证的来源按设备键（IPv4 /32、IPv6 /64）归类，**只有 datacenter / scanner 类才落库**（`node_defense_auth_sources`：来源、归类、国内与否、次数、首末时间，**不含用户、订阅、节点**），最近一次出现后留 30 天；单批至多 200 个新来源；记录失败不影响在线上报。观察起点（`node_defense_observation`）在第一次收到认证上报时记下，只写一次。
- 门禁（`ReplayReport.GateOK` / `GateReasons`）：观察满 30 天，并且最近 30 天认证成功过的**会被封的**国内来源**全部被自家服务器、人工豁免覆盖或标成自己的机器**；自动豁免不算（它只是运行期保护，不代表有人看过）。「会被封」只有一个口径 `policyBlocks`（`defense_compile.go`，策略编译的 `matchCNDatacenter` 也用它）：把握高的国内机房（云厂商）；把握中、低的（运营商 IDC 等）不在封禁范围里，回放照列（`Uncovered` 照算），但不进门禁、不抬风险（11-14 用户「按推荐改」，此前把它们也算进去、等级被抬高）。回放每个来源带 `Blockable` 与 `LearnedUntil`（自动豁免到期 = 最近一次认证 + 7 天）。
- 自动豁免到期即永久被封（11-14 读代码确认，未在线上开启验证）：面板的自动豁免与节点本机的「认证过」（`pdnd/kernel/source_guard.go` 的 `sourceGoodTTL`，只在内存）都是 7 天；策略规则在节点 accept 之后、握手之前丢包（`denyByRuleTables`），所以会被封的来源 7 天没认证、开启后再来就没机会认证续上，只能人工登记。前端在策略弹窗选「强制执行」时与回放卡底部列出 3 天内到期的（`exempt.ts` 的 `expiringLearned` / `EXPIRING_SOON_DAYS`），只提醒、不挡开启。7 天没改（用户 11-13 定「默认是 7 天豁免」）。
- 手动开启的四级风险（2026-11-13 用户定：门禁不再硬拦，「改成可以手动开，默认是 7 天豁免也可以按照层级来升级危险预警程度」；`service/defense_risk.go` 的 `riskOf` / `checkEnforceAck`）：4 危险 = 有会被封的来源连 7 天自动豁免都没有；3 警告 = 没开始观察或观察不满 30 天；2 注意 = 有会被封的来源只靠自动豁免；1 可以启用 = 门禁全过（都只看 `policyBlocks` 的来源，11-14 起）。「封国内机房」切 enforce 时服务端现算等级：1 级直接过；2 级起请求的 `ack_level` 必须等于现算等级，否则 409「现在的风险等级是 N 级（名称），请按这个等级重新确认」；3 级起原因必填（422 `fields.note`）；4 级还要 `confirm_text` =「确认开启」（422 `fields.confirm_text`）。审计 `node.defense_policy.update` 的 data 带 `risk_level` 与 `gate`。读回放失败：切换回 500，概览按 4 级显示。规则编译只看策略模式，不再读回放；灰名单策略不走这套确认。前端 `rules.ts` 的 `buildPolicyBody`、`exempt.ts` 的 `RISK_VIEW`，假后端 `defense-rules.ts` 的 `checkEnforceAck` 同口径。
- 「自己的机器」标记（迁移 00153 `node_defense_own_sources`，`service/defense_own.go`；用户原话「不算豁免做一个标记，因为可以避免是别人用我们机器干坏事」）：**不是豁免**——不进 `FilterDenyPrefixes`，封国内机房照样封；`loadExemptions` 把与标记重叠的 7 天自动豁免剔掉；只让回放里的该来源不算「还没登记」、不推高风险等级（`OwnMarked` 单独计数）。网段规则同人工豁免（/16、/48、只收公网，库里 CHECK + UNIQUE），文案把「豁免」说成「标记」；最多 500 条；`POST /v1/node-defense/own-sources`（幂等 `node_defense_own_create`）、`DELETE /v1/node-defense/own-sources/:id`（幂等 `node_defense_own_delete`，原因选填 ≤200），审计 `node.defense_own.create / delete`，资源类型 `node_defense_own_source`。
- 豁免三种：自家服务器（`servers` 表的公网 v4 / v6，经 node 的 `DefenseInfraAddrs` 实时推导、不入表）、人工（`node_defense_exemptions`，后台增删要重新认证与幂等键并写审计 `node.defense_exemption.create / delete`；IPv4 不比 /16 宽、IPv6 不比 /48 宽，库里有 CHECK；只收公网地址；同时有效最多 500 条；可设到期，最长一年）、自动（最近 7 天认证成功过的 datacenter 类来源，不续期就过期；scanner 类不自动豁免）。
- **规则编译的必经一步是 `FilterDenyPrefixes`**：候选封禁前缀与任一豁免重叠（含候选更宽、把豁免段包住）就整条剔掉并给原因；读豁免失败返回错误，调用方放弃这次编译（宁可不封，不能带着不完整的豁免去封）。测试里有「保留的前缀永不与豁免重叠」的性质检查。
- 资产来源：面板只知道 `servers` 表里的地址。Komari 探针里的其它机器（面板出口、探针、独立中转）面板连不到，要管理员从 Komari 资产里抄地址做人工豁免；目前没有自动同步。
- 接口：`GET /v1/node-defense/replay`（多 `own_marked`、`no_exemption`、`high_no_exemption`、`risk_level`，来源行多 `own_id`〔没标记为 null〕、`own_note`）、`GET|POST /v1/node-defense/exemptions`（GET 多 `own`）、`DELETE /v1/node-defense/exemptions/:id`、上面两条 own-sources；页面「安全 › 名单 › 节点豁免」（行尾「豁免」「自己的机器」/「取消标记」，「自己的机器」卡片）。变异检查 `docs/node-defense/mutate-exempt.sh`（42 个，全杀死）。

## 来源画像（防御体系 DEF-303/304）
- 纯计算在 `internal/pkg/defprofile`：`Extract` 从小时汇总取特征，`Profile` 加网络归类与面板佐证得出 0–100 分、档位（low / watch / elevated / high / severe，**仅建议，不直接处置**）和证据列表；每一分一条带短码的证据，分数 = 证据之和（夹取后），阶梯类证据每类只取最高档。分值与阈值是常量集中在 `score.go`，改动要同步 `profile_test.go` 的边界表。
- 行为只用节点今天上报的信号（场景、次数、小时、服务器、入站、级别、认证标记）；TLS 指纹属 DEF-601；源端口规律（DEF-308）见文末「源端口规律摘要」。
- 联合佐证：节点见过认证成功 −60；同一 IPv4 最近 30 天有 1–4 个账号用过面板 −30（5 个以上当共享出口不降分，留 0 分说明）；IPv6 /64 来源不查（审计按完整 IP 存）。面板侧佐证经窄接口 `LoginCorroboration`（本模块只拿账号个数），装配在 `app/defense_adapters.go`，用审计 `TraceIPs`；读失败或没装配只是少这类证据，不报错。
- `Service.ProfileSources` 批量读（小时汇总 30 天，入站数取小时汇总最近 3 天的 `count(DISTINCT inbound)`，各一条 SQL；IPv6 来源键是带 /64 掩码的 inet，查询要写 /64 前缀），一次最多 200 个；总览来源排行每行带 `risk`，点行看全部证据。变异检查 `docs/node-defense/mutate-profile.sh`（83 个，全杀死）。

## 源端口规律摘要（防御体系 DEF-308，迁移 00076）
- 节点在每个上报桶里多带三个计数（proto `DefenseBucket` 字段 10–12，可选；旧节点不报、旧面板忽略）：相邻两次失败连接的源端口比较了几对 `port_pairs`、其中相同 `port_same`、只大了 1～4 的 `port_seq`。只记比较结果，不记端口，摘要大小不随连接数增长。UDP 来源可伪造、不采样。
- 入账（`mergeDefenseBuckets`）不信任节点：n 个连接至多 n−1 对，same 不超过 pairs，seq 不超过 pairs−same，同键合并时各桶先各自夹再相加；库里 `node_defense_hourly` 有 `port_same + port_seq ≤ port_pairs` 的 CHECK。摘要只进小时汇总（`port_pairs / port_same / port_seq`），没有原始事件行表（00122 起）。
- 画像（`defprofile/score.go`）：窗口内累计后，固定端口（≥8 对且相同占 ≥80%，+15，证据 `port_fixed`）；固定不成立时顺序递增（≥20 对且占 ≥80%，+8，证据 `port_sequential`）。顺序门槛更高、分更小：Windows 与部分 Linux 客户端重连时也是顺序递增，只当佐证，认证成功过的来源照样 −60。采样的是走完 TCP 握手后失败的连接，纯 SYN 扫描到不了这里（那由 P5 的 nft 路径看）。证据文字由面板生成，前端不需要认识新证据码。
- 变异检查 `docs/node-defense/mutate-ports.sh`（68 个，全杀死）：改节点比较、入账规整、小时汇总或评分前后都要重跑，不得有 SURVIVED。

## 内核层端口扫描信号 syn_scan（防御体系 DEF-503）
- 场景编号 11 `syn_scan`（proto `DEFENSE_SCENARIO_SYN_SCAN`，只追加）：节点读 root 助手导出的 `scanners.json`，每个新被内核标记的来源发一条（一次标记 = 一条事件，不随被丢的包数增长）。面板侧要同步四处：`service.DefenseScenarioNames`、`defprofile.ScenarioSynScan`、前端 `logic.ts` 的标签与 mock，node 的 `wire/defense_scenarios_test.go` 钉住线格式、名字对照与画像常量三方一致（新增场景漏改任何一处都会失败）。
- 画像：有 `syn_scan` 记 80 分（证据 `syn_scan`，`synScanPoints`），单独就到 severe，即自动 L4 的门槛；认证成功过的来源仍 −60（总览来源排行本来就不含认证过的来源）、面板登录佐证 −30，共享出口类网络仍由 `defprofile.Decide` 拦下不自动处置。80 分刻意等于 severe 的下限：改门槛或分值要同步 `TestSynScanAloneIsSevere`。
- 决策入口：`DecideDefense` 原本只对「窗口内事件数 ≥ 20」的来源做画像；含 `syn_scan` 的来源不受这个门槛限制（`hasScenario`），否则一次标记永远进不了决策。`TestSynScanTriggersL4WithoutEventThresholdPG` 钉住。
- 变异检查 `docs/node-defense/mutate-fwbridge.sh` 里 `p-*` 开头的几条覆盖面板侧。

## ClientHello 指纹信号 scanner_fp（防御体系 DEF-601）
- 场景编号 12 `scanner_fp`（proto `DEFENSE_SCENARIO_SCANNER_FP`，只追加）：节点上 ClientHello 命中已知扫描工具指纹时发（规则与指纹表在 `pdnd/internal/tlsfp`，见 `pdnd-kernel.md`）。面板要同步的还是同样四处：`service.DefenseScenarioNames`、`defprofile.ScenarioScannerFP`、前端 `logic.ts` 标签与 mock，node 的 `wire/defense_scenarios_test.go` 三方对齐。
- 画像：有 `scanner_fp` 记 25 分（`scannerFPPoints`，证据 `scanner_fp`），单独只到 watch，不到自动处置档；次数不放大分值（一轮 nmap 会发几十个 ClientHello）；与握手层探测、多端口等叠加才往上走（三类叠加已到 severe）。它不计入 `probe_traffic`。指纹只说明「用了这类工具」，不说明这个来源做了什么，所以刻意比 `syn_scan` 的 80 分低得多。
- 变异检查 `docs/node-defense/mutate-fp.sh` 里 `n-*` 开头的几条覆盖面板侧。

> 从 `module-security.md` 拆出，按路径单独加载，文字未改。
