---
paths:
  - "panel/internal/module/security/**"
---

# 安全模块（security）

- 2026-11-12（批 4.5a）由 `module/guard` 整体改名，行为不变。只改了 Go 包路径与 app 里的变量名；表名 `guard_*`、接口路径 `/v1/guard/…`、审计代号、任务名、Redis 键、命令 `pandora admin guard-reset`、前端目录 `admin/screens/guard` 都不改（已落库、在队列里、前端与运维在用）。代码里指「边缘守卫」这块功能的名字（`Guard` 接口、`UseGuard`、`guardNode` 等）保留。
- 守卫、风险评分、蜜罐、行为判定、探测统计的规则在 `panel-http.md`；告警在 `module-notify.md`；后台页面在 `screens-admin-security.md`。

## 节点防御：表与边界（2026-11-12 批 4.5b 从 node 迁入，行为不变）
- 属主表 13 张 `node_defense_*`（清单见 `docs/architecture.md` 4.1；`node_defense_events`、`node_defense_batches` 已在 00122 删掉），表名不改。代码平铺在 `service/defense_*.go`、`repo/defense_*.go`、`handler/defense*.go`（15 条 `/v1/node-defense/…` 路由与幂等作用域不变）、`task/`（`node:defense_publish`、`node:defense_decide`、`node:crowdsec_sync`、`node:defense_alerts`、`node:defense_daily`，任务名、排期与选项不变）。审计代号 `node.defense_*`、签名私钥封存 AAD、实时 topic 都不改。
- 依赖方向 node → security，本模块不 import node。本模块定义 `DefenseNodes`（`defense_ports.go`，`UseDefenseNodes`，在 `MissingPorts` 里），node 的 `*Service` 实现（`node/service/defense_port.go`）：服务器名、节点名（含已删除，节点给 `name` 不给展示名）、权限组名与是否停用、服务器与它未删除节点所在的权限组（有效开关用）、ASN 表与摘要、ASN 与名单状态、灰名单名单的配置与数据、自家服务器地址（DDNS 由 node 解析）、`MarkConfigChanged`。每个事实一次批量读一条 SQL；名字找不到的行在本模块丢掉（与原来的内连接同效），排序在本模块按名字再按 id 字节做（与库的 C 排序一致）。
- node 定义 `Defense`（`UseDefense`，在 node 的 `MissingPorts` 里）由本模块实现：`IngestDefense`、`DefenseSettings` / `DefenseSettingsFor`、`CurrentDefenseBundle`（会话层建流与下发用）、`RecordAuthSources`（在线入账后 node 把留下的条目的地址按顺序摊平交来）、`PurgeDefenseRetention`（node 的 `retention:node` 任务把三张防御表委托过来）。会话层的协商与下发（`FeatureDefenseV1`、`session_defense.go`、`DefenseBackend` 等可选扩展）留在 node。
- 签名私钥的封存器（`UseDefenseSealer`，在 `MissingPorts` 里）与 node 的 ECH 封存器是 app 里同一个 sealer。来源分类用已有的 `IPClassifier`（node 的 `ClassifySource`）。告警发送端（`UseDefenseAlerts`）与登录佐证（`UseLoginCorroboration`）可选。灰名单：本模块 `UseGreylist` 校验配置并建 CrowdSec 客户端，公开名单由 node 的 `UseGreyLists` 并进前缀名单刷新（拉取守卫在 node）。
- 比搬家前多的往返（`node/service/defense_stmt_pg_test.go` 钉住，同样的数据与调用对比 182c5fd24）：按服务器取有效开关 1→2（建流对齐与开关下发时每台服务器一次，不在心跳上）、防御总览 29→31（服务器名、服务器与权限组；来源的入站是节点 id 时再 +1 取节点名）、规则页总览 17→18（服务器名）、分组设置有覆盖时 +1（权限组名）；改分组设置时查权限组在不在与取名合成一次，少一次。其余（入账 3、规则包签发 16 / 再编译 13、取当前包 1 等）不变；在线入账仍是 8。
- 测试：本模块的内部测试不能引用 node 的 service（node 引用了本包，会成环），节点侧端口用 `defense_env_pg_test.go` 的 `testNodes`：事实走 node repo 的真 SQL，ASN 表、灰名单数据由测试放入，配置纪元只数提交后的次数。node 一侧的端口实现与真实互接（含 SQL 条数）在 node 的 `defense_port_pg_test.go`、`defense_stmt_pg_test.go`。名字与排序原来由 SQL 的连表与 ORDER BY 保证，现在在本模块做，`TestWithServerNamesOrderAndDropPG`（服务器按名字、同名按 id、找不到名字的行丢掉）与 `TestDefenseGroupSettingsOrderPG`（权限组按小写名、同名按 id）守着，2026-11-12 变异过。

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

## 规则下发（签名规则包、决策引擎、国内机房策略，迁移 00075；防御体系 DEF-401~406）
- 面板决定封谁，节点只执行：显式规则表 `node_defense_rules`（L4 ≤24h、L5 ≤30d，没有永久规则；手工建的立刻生效；**自动只到 L4，L5 只能由人确认**，待确认的提议 7 天不确认作废；同前缀同级别的在途规则唯一）、策略表 `node_defense_policies`（现在只有 `cn_datacenter`：off / monitor / enforce，种子是 monitor；**切 enforce 按误判回放的四级风险确认**（见上一节），任何修改进审计，原因选填（3 级起开启必填））。类型与常量在 `service/defense_rules_types.go`，增删确认撤销在 `defense_rules.go`，决策在 `defense_decide.go`，编译签发在 `defense_compile.go`，签名密钥在 `defense_sign.go`（主密钥封存，封存器由 app 经 `UseDefenseSealer` 注入，AAD `node_defense_signing_key`，密钥丢了或主密钥换了不要静默重新生成，那会让所有节点拒收）。
- **编译 = 显式规则 + 策略前缀**：策略把国内机房（高把握）ASN 经 `ipintel.Table.Prefixes` 展开，豁免整段切掉；**每个候选封禁前缀都必须过 `FilterDenyPrefixes`，读豁免失败整次放弃、旧包保留**（宁可不封）。策略展开超过 `policyMaxPrefixes`（6 万）整个策略不下发（不下发半份；真实数据上展开 1259 条）；比 /12 宽的拆成 /12。内容哈希（规则含到期时间、策略模式与数据集版本、全部豁免前缀、签名密钥）相同且 6 小时内发过就不重发，超过 6 小时重发一次让节点上的剩余 TTL 重新对齐；内容变了才推进配置纪元，经会话 `SessionResponse.defense_rules`（`OutDefenseRules`，只发给协商了 defense_v1 的节点）下发。定时任务 `node:defense_publish`（1 分钟）与 `node:defense_decide`（5 分钟），注册在本模块 `task/`。
- 决策（`defprofile.Decide` 纯函数 + `DecideDefense`）：只有评分进 severe 才自动处置；共享出口类（固网 / 移动 / 教育网）与内网不自动处置；L4 有效期按这个来源 30 天内被封次数 10 分钟 → 1 小时 → 24 小时，封过 3 次以上再提议 L5。限额：总开关或 L4 关了整轮不跑、24 小时窗口内事件不足 20 条不画像、取前 200 个来源、一轮最多新建 50 条、在途规则总数 2000、与豁免重叠的跳过；先封分数高的。自动规则不带操作者，审计动作 `node.defense_rule.auto`。
- 接口：`GET /v1/node-defense/rules`；`POST /v1/node-defense/rules`、`POST /v1/node-defense/rules/:id/confirm`、`DELETE /v1/node-defense/rules/:id`、`PUT /v1/node-defense/policy` 都要重新认证与幂等键（scope `node_defense_rule_create / confirm / revoke`、`node_defense_policy_update`）。新增审计动作要同步进前端 `security/logic.ts` 的 `ACTION_NAMES` 与资源类型。页面「节点防御 › 拦截规则」（`defense/RulesTab.tsx`、`RulesModals.tsx`、`rules.ts`），mock 在 `dev/mock/admin/defense-rules.ts`，与 Go 的校验同口径。
- 保留：`node_defense_rules` 永久保留（用户 2026-11-09 定「主要数据永久保存」；原来撤销或到期满 30 天清理，已删）。变异检查 `docs/node-defense/mutate-rules-panel.sh`（117 个，3 个等价变异在脚本注释里说明；`i-v4-exclude-end` 靠 `TestPrefixSetPrefixesMatchesEncode` 开头的单地址边界断言杀死——没有它时展开会一路生成几十亿条前缀、测试进程被系统杀掉），改编译、规则、决策、前缀展开前后都要重跑，不得有 SURVIVED；真实数据展开数量用 `IPINTEL_REAL_FILE=… go test -run TestPolicyExpansionRealDataset -v`。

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

## 外部情报灰名单（防御体系 DEF-602，迁移 00077，`service/defense_greylist.go`、`pkg/crowdsec`）
- 语义：公开扫描器 / 滥用名单与 CrowdSec 拦截器的决定编成规则包里的 `Grey` 规则（操作 3），节点把命中的来源放在 L2 / L3，**只降级、不封禁**。上限 L3 在三处各守一次：`crowdsec.Map`、`defrules` 编码校验、节点执行；`TestMapNeverExceedsL3`、`TestGreylistNeverProducesDenyPG` 守着。不要为灰名单加 L4+ 的路径。
- 策略键 `greylist`（`node_defense_policies`，off / monitor / enforce，缺省 off）经已有的 `PUT /v1/node-defense/policy` 开关（请求体 `key` 缺省或 `cn_datacenter` 是国内机房，`greylist` 是灰名单，其他值 400）；切 enforce 不需要误判回放闸门。**旧版节点不认识 Grey 操作，会整包拒收**：先升级节点，再开 monitor（节点只数「本来会降级」，规则带 `ReasonObserve`），观察后才 enforce。off 时规则包里没有任何 Grey 规则。
- 来源与配置：`defense.greylist.lists`（名称小写字母数字下划线 1～24 位、https 地址、级别 2 或 3，最多 8 个，写在配置文件）；`defense.greylist.crowdsec.url`（配置文件）与拦截器密钥（只能走环境变量 `PANDORA_DEFENSE_GREYLIST_CROWDSEC_API_KEY` / `_FILE`，写进配置文件启动即拒）要么都配要么都不配；app 的 `wire.go` 先装本模块的 `UseGreylist`，配置不合法直接启动失败，再把名单交给 node 的 `UseGreyLists`。名单沿用 node 前缀名单的拉取、严格解析与缩水守卫（node 的 `defense_port.go`：`greyListMinRows=20`、`greyListMaxShrink=0.6`），名单名带 `grey_` 前缀，不参与 Tor / 云分类（`ListHits` 跳过 `Grey != 0`）。
- CrowdSec：`GET /v1/decisions/stream?startup=…&scopes=ip,range`，头 `X-Api-Key`；第一次、出错之后、每 6 小时（`crowdsecFullResync`）用 `startup=true` 拿全量，失败只记状态不清空已有集合；任务 `node:crowdsec_sync` 每分钟一次。映射：ban 且场景含 scan / prob / crawl / enumerat → L3，其余一律 L2；国家 / AS 范围、模拟决定、剩余 <60s、过宽范围（IPv4 <16、IPv6 <32）忽略；到期按 24h 封顶；内存集合上限 10 万。
- 编译：候选 = 公开名单（按配置顺序）+ CrowdSec，同前缀留高级别（平手留先到的），内网 / 非全局地址静默忽略，前缀下限 IPv4 /16、IPv6 /32；单包最多 `greyMaxRules=30000`，超出按（级别高、名单先列、地址）截断并在摘要里提示；每条候选都要过 `FilterDenyPrefixes`（自家服务器、人工豁免、最近认证成功的来源），读豁免失败整次放弃；规则 id 从 `2<<40` 起、TTL 12h（`greyRuleTTL`，每次编译重新断言）、原因 5 公开名单 / 6 CrowdSec。去重哈希含模式、前缀、级别与原因——改了名单级别或模式必须出新包（`TestGreylistPublishNotStalePG`）。
- `GreylistStatus` 给后台页用（策略、灰名单名单状态、CrowdSec 条数 / 丢弃数 / 最近同步 / 最近错误，不含密钥）；后台页面还没做（DEF-701）。
- 变异检查 `docs/node-defense/mutate-greylist.sh`（170 个，两个等价变异的理由写在脚本头）不得有 SURVIVED；改了灰名单的收集、编译、映射、客户端或线格式前后都要重跑。

## 灰名单计数与后台页（防御体系 DEF-701，迁移 00078）
- 节点上报 `grey_applied`（灰名单命中后真的抬了分数的次数）与 `would_grey`（灰名单策略在 monitor 时「本来会降级」的次数）：proto `DefenseStats` 字段 20 / 21 → `core.DefenseStats` → `node_defense_status` 两列（节点自本次启动起的累计值，每次整行覆盖）→ 规则页 `nodes[].grey_applied / would_grey`。monitor 阶段靠 `would_grey` 判断灰名单会不会误降级真实用户，不要删。
- 节点上报内核层（root 助手 + nft）状态 `kernel_fw` 与端口扫描标记累计数 `kernel_fw_scan_flags`：proto `DefenseStats` 字段 22 / 23 → `core.DefenseStats` → `node_defense_status` 两列（迁移 00082）→ 总览 `servers[].kernel_fw / kernel_fw_scan_flags`。状态码是节点与面板之间的契约，定义在 `pdnd/kernel/defense_fw_run.go` 的 `FWState*`（off / idle / ok / truncated / helper_error / no_helper / no_snapshot，由 `fwBridge.state` 按严重程度归类：写不了文件 > 助手应用失败 > 放行名单被截断 > 还没有快照），面板入库时 `kernelFWCode` 只认这些码、其余存成 `unknown`（节点自报，不把任意文字写进库），空串 = 旧节点没报，页面显示「—」。前端文案在 `screens/defense/logic.ts` 的 `kernelFWView`，新增状态码要三处同改（节点常量、面板白名单、前端文案）；`defense_fw_state_test.go` 对每个码有用例，变异过 6 个。
- `GET /v1/node-defense/rules` 多了 `greylist`（`mode / revision / note / updated_at / rules / lists[] / crowdsec{}`，来自 `GreylistStatus`，不含密钥）；`rules` = 规则包总数 − 手工 − 自动 − 策略，不会为负。`PUT /v1/node-defense/policy` 请求体的 `key` 缺省是国内机房策略，`greylist` 是灰名单策略（前端 `buildPolicyBody(form, current, 'greylist')`）。
- 页面「节点防御 › 拦截规则」多了「外部情报灰名单」卡片（模式标签、一句话摘要、CrowdSec 同步状态、名单状态表）与节点表的「灰名单 降级 / 本来会降级」列；弹窗 `RulesModals.tsx` 的 `PolicyDialog` 国内机房与灰名单共用，灰名单没有误判回放门禁，但提示「先升级节点再开」。mock 在 `dev/mock/admin/defense-rules.ts`（`greyPolicy`），`tests/mock-admin-defense-rules.test.ts` 守着与 Go 同口径。

## 节点防御告警（防御体系 DEF-702，`service/defense_alerts.go`、迁移 00079）
- 评估任务 `node:defense_alerts` 每分钟跑：读 `node_defense_status`（每台服务器最近一份上报）与 `node_defense_hourly` 的每小时合计，产出四类告警——断路器触发、规则包被拒收（扣掉断路器拦下的）、防御层熄火、来源事件激增（上一整点小时 ≥1000 条且 ≥ 前 24 小时每小时平均的 10 倍，平均为 0 时只看绝对下限；前 24 小时至少 6 个有数据的小时才评估）。上报超过 15 分钟的节点视为失联，前三条不再触发。
- 判定是纯函数 `defenseAlerts(rows, hours, now)`，`EvaluateDefenseAlerts` 只负责读库与发送；一条发送失败不挡其他条，返回第一个错误。没装配 `UseDefenseAlerts` 时什么都不做（不读库）。
- 去重键 `breaker|rejected:<服务器>:<节点启动 id>:<累计数>`、`tripped:<服务器>:<节点启动 id>`、`surge:<小时>`：状态不变不重发，节点重启或计数增加是新的一次。键长度上界（服务器 UUID + 64 位启动 id + 计数）要留在 notify 的 150 字以内，加字段前先算。
- 投递走 notify 的 `NotifyAdminsDefense`（模板 `admin.defense_alert`，迁移 00079 种子与 `registry.go` 逐字一致）：没有后台开关，配了管理员群组就发；变量只有 title / server / detail / advice，都按字数截断（60 / 80 / 300 / 300），不关某个用户（`writeAdminNotice` 的白名单里已加这个模板）。
- 处置写在 `panel/deploy/RUNBOOK.md` 第 18 章（含回滚到仅观察或关闭的四步）。变异检查 `docs/node-defense/mutate-alerts.sh`（47 个）不得有 SURVIVED。内核层助手故障目前没有上报字段，评估不到，手册里写明靠 systemd 自查。

## 防御开关与修改原因（防御体系 DEF-701-a，迁移 00080）
- `node_defense_settings` 是单行表（`id boolean CHECK (id)`），存总开关与 L2–L5 的期望档位 + 修订号 + `updated_by` + `note`。`note` 是**最近一次修改的原因**，选填（11-10 后台重做第五批起；此前必填）、trim 后最多 200 个 rune（`defenseRuleNoteMax`，与规则备注、策略原因同口径），没填存空串，后台显示「还没有记录原因」。
- `PUT /v1/node-defense/settings`（幂等 + `node_defense_settings`）整份替换五项并带 `note`；任一取值非法或原因超长都整份 422 并按字段指出，**在碰库之前**（handler 测试断言这一点）。内容没变时既不推进修订号也不写审计——原因只在真改动时有意义。
- 审计数据用 `reason` 键而不是 `note`：`audit/repo.selectRecords` 把 `data->>'reason'` 当「原因」列直接显示，`note` 只进展开详情。策略更新（`defense_rules.go`）与开关更新（`defense_settings.go`）都写 `reason`，改这两处时别写回 `note`。历史策略审计行是旧的 `note` 键，列表里看不到原因，只能展开。
- 前端 `defense/SettingsTab.tsx` 的「修改原因」卡片与 `logic.ts` 的 `buildSettingsBody(f, note)` 一一对应（`{ok, body} | {ok, errors}`，形状同 `buildPolicyBody`）；本地校验不过就不开确认框，直接在字段上报错。`NOTE_MAX` 在 `logic.ts` 定义，`rules.ts` 重新导出供既有引用。mock 在 `dev/mock/admin/defense.ts`，会把原因写进 `recordAdminAudit(..., reason)`。

## 防御开关按权限组覆盖（防御体系 DEF-701-b，迁移 00081）
- 「节点组」在本项目里落地为权限组（`node_pool_members`）：服务器表没有分组字段，而一台服务器上常挂多个池的节点。一台服务器挂多个池时逐级取最保守的一档（与 pdnd 的 `defense_panel.go`「多面板取最保守」同一规则），实现在 `repo.EffectiveDefense` 那一条 SQL 的 `min` 聚合里，不要在 Go 里再写一遍；服务器挂了哪些池由 node 的 `DefenseServerPools` 给（未删除的服务器与节点），以 JSON 参数传进这条 SQL。
- 所有开关行（全局 `node_defense_settings` 与每个 `node_defense_group_settings`）共用序列 `node_defense_settings_push_seq`，`push_revision` 只增不减。**节点的 `applied_revision` 认的是 `push_revision`，不是 `revision`**：`revision` 只是后台显示的「第 N 版」。加 / 改 / 撤覆盖都必须经 `BumpDefenseGroupRevision`（它同时推进全局那一行的 `push_revision`），否则撤覆盖会让有效修订号倒退、会话层的「只发更大的」把真实变化挡掉。
- 下发改成按服务器（node 的会话层）：`SessionBackend` 若实现 `DefenseSettingsForBackend` 就用 `DefenseSettingsFor(ctx, serverID)`；只实现旧的 `DefenseSettingsBackend` 时退回全局（对没覆盖的服务器是正确答案）。新增下发路径时别绕开这个接口。
- 接口 `GET/PUT /v1/node-defense/groups`、`DELETE /v1/node-defense/groups/:pool_id`：读要登录，写与撤都要 `Idempotency` + 原因（选填，≤200 字；撤销没有请求体时按空处理）。前端调 `DELETE` 也必须带幂等键，漏了会被 400 挡下（曾经就是这样显示的「撤销没反应」）。
- 总览的 `servers[]` 带 `pools` / `desired_mode` / `desired_levels`（这台服务器覆盖后的有效档位），前端 `serverSync` 用 `desiredFor` 判断「待应用」，不要退回全局开关比较。

## 用户详情防御视图与写操作的原因（防御体系 DEF-701-c；原因 11-10 起选填）
- `Service.UserDefense(ctx, ips)`（`service/defense_user_view.go`）回答「这个账号用过的 IP 在节点上被怎么判过」：来源键 IPv4 /32、IPv6 /64（`defenseSourceKey`），去重、上限 `UserDefenseMaxIPs`=50，每条带画像（复用 `ProfileSources`）、归类（`IPClassifier`，即 node 的 `ClassifySource`）、生效中规则（级别 + 到期）、30 天事件合计与最近出现。被封与高分排前。任何一段读失败都降级成「没有数据」并记日志，不让画像请求失败。
- **按 IP 查，不按用户查**：返回的只有 IP 上的事实，不含任何账号身份。别往里加「这个 IP 上还有哪些账号」——共享出口背后是别人；只保留「N 个账号登录过」这种计数（画像里已有的 `panel_shared` 就是这条线）。
- identity 侧只经 `OpsDefense` 窄接口（`app/adapters.go` 的 `opsDefenseAdapter`）调用，`UserProfile.Defense` 原样透传；没装配时 `sources` 是空数组而不是 null（前端 schema 要求数组）。
- 事件合计的坑：库里的 `host(source)` 对 IPv6 **不带掩码**，而来源键是 `/64`。`repo.DefenseSourceTotals` 回的键要用 `sourceTotalsKey` 转回前缀地址再查，否则 IPv6 的 `events` 永远是 0。这一条曾经真的错过一次（SQL 里还多打过一个逗号，整条查询静默失败）。
- 前端在 `admin/screens/users/RiskTab.tsx`（「最近使用的 IP」之后）与 `users/defense.ts`（展示口径：`defenseKindText` / `defenseRiskText` / `defenseRuleText` / `defenseUntilText`）。到期时间是**往前**算的，`core/format.ts` 的 `relativeTime` 只往后看，不要混用。归类与档位的名字要与 `screens/defense` 一致（两处各留一份映射，别跨页 import）。
- **写操作都收原因，但选填**（11-10 后台重做第五批，用户定「原因只在涉钱处必填」；此前按设计文档 §6「配置误操作」必填）：开关、池覆盖、策略、新建规则、确认 L5、驳回 / 撤销规则、增 / 删豁免，全部 `requireDefenseReason`（`defense_rules_types.go`：trim 后 ≤200 rune，空串放行）或同口径的内联校验，原因进审计的 `reason` 键（审计列表「原因」列读的就是它，没填就是空串，审计照写）。新增任何影响真实流量的写接口时照这个办：`Idempotency` + 原因字段 + 审计。
- 「没改动就不写审计」不算违反上一条：开关、池覆盖、策略在内容与现状相同时直接回现值、不推进修订号。判据是「有没有改动」，不是「有没有带原因」。
- 删豁免的审计同时带 `added_note`（当初登记的备注）与 `reason`（这次删的原因），两个键别合并。

