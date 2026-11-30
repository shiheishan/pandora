---
paths:
  - "panel/internal/module/node/service/ip_intel*"
  - "panel/internal/module/node/service/ip_lists*"
  - "panel/internal/module/node/service/usage*"
  - "panel/internal/module/node/service/ddns*"
  - "panel/internal/module/node/service/geo*"
  - "panel/internal/module/node/repo/ip_intel*"
  - "panel/internal/pkg/ipintel/**"
  - "panel/internal/pkg/geoip/**"
---

# 节点模块：IP 情报、前缀名单、使用关联与归属地库

> 从 `module-node.md` 拆出的小节，文字未改。其余规则在 `module-node.md`；完整原文见 `docs/rules-history/`。

## IP 情报（ASN 表与来源归类，迁移 00073；防御体系 DEF-301/302）
- 纯计算在 `internal/pkg/ipintel`（不碰网络与库）：`ParseIP2ASN` 解析 iptoasn 的 `ip2asn-combined`（五列制表符；AS0 丢弃；坏行比例上限 0.1%；区间重叠、超行数、空数据整份拒绝），`Table.Lookup` 二分查询（不可变、无锁），`CheckReplace` 骤降守卫（新表低于绝对下限，或相对旧表行数 / v4 覆盖地址数缩水超过 30% 就拒绝），`Classify` 把 ASN 表与 ip2region 合成 `Class`（kind、confidence、evidence 短码、是否国内）。
- 拉取与存取在 node service（`service/ip_intel.go`，repo `repo/ip_intel.go`）：定时任务 `node:ipintel_refresh` 每小时条件请求（ETag / Last-Modified，源没变回 304；内容 sha256 没变也不换）；下载 ≤ 64 MB、解压后 ≤ 256 MB；走 `safehttp` 的防 SSRF 拨号，只把总超时放宽到 3 分钟。合格才在事务里存成生效版，库里每个来源只留「生效 + 上一版」（`ip_intel_datasets`，gzip 原文 + sha256 + 规模），失败只写 `ip_intel_status`（失败次数、原因）与告警日志，**旧数据继续用**。
- 加载：`IPIntelTable` 每 5 分钟比对一次库里的生效版 sha256，别的进程换了就跟着换（web 与 worker 各自一份，共用库）；生效版读不出来（损坏、校验和不符、低于下限）依次退回上一版并在状态里标 `fell_back`；两版都坏就没有表，所有来源归 unknown，不报错。超过 48 小时没成功算 `stale`。
- 归类规则的底线：**宁可 unknown 也不乱猜**。只有 datacenter（国内起点 L4、海外起点 L2）和 scanner（L3）会被策略处置，所以云厂商清单与扫描器清单只收名字就是那家机构的 AS（按「词」匹配，短厂商词只认整词）；运营商骨干永远只判 isp / mobile / education，不判机房；名字带 IDC / 数据中心的运营商子网只给中等把握。enforce 级别的策略应只认高把握，并先过 DEF-305 的误判回放。
- 总览接口 `GET /v1/node-defense/overview` 的来源排行每行带 `class`，另有 `ip_intel`（数据集状态，读不到为 null）；页面「节点防御 › 总览」来源排行加了「网络」列和底栏状态。
- 测试与变异：`ipintel` 包表驱动 + 真实数据冒烟（设 `IPINTEL_REAL_FILE` 指向下载的 `ip2asn-combined.tsv.gz` 才跑）；service PG 测试用本地 httptest 数据源（拉取、条件请求、骤降、坏源、网络错误、大小上限、两版保留、跟随其它进程、回滚、校验和）；`docs/node-defense/mutate-intel.sh` 36 个变异体全杀死。

## 前缀名单（Tor 出口、云厂商地址段，防御体系 DEF-307）
- 纯计算在 `internal/pkg/ipintel/lists.go`（`ParsePrefixList` / `ParseAWSRanges` / `ParseGCPRanges`、`PrefixSet`、`CheckListReplace`），拉取与存取在 `service/ip_lists.go`。**不是 ASN 表**：只回答「这个地址在不在名单里」，用来补 AS 名看不出来的机房和标出 Tor 出口，结果只进 `Classify` 的 `Input.Tor` / `Input.CloudList`，不直接生成封禁规则。
- 存取复用 `ip_intel_datasets / ip_intel_status`（`source` 为 `list_tor_exit / list_aws / list_gcp`，≤32 字符），没有新迁移；存的是规范化文本（`PrefixSet.Encode` 的 gzip），校验和是规范化明文的 SHA-256。`fetchConditional` 是 ASN 表与名单共用的条件请求。
- 分流 geosite 的 v2fly 域名表也存在这两张表（`source=geosite`，dlc.dat 原文 gzip，rows4 记分类数、rows6 记条目数），拉取与加载见 `.claude/rules/pdnd-node-panel.md`；它不是 IP 名单，不进 `IPListStatus`。
- 守卫：严格解析（一行坏数据整份拒绝）、前缀不宽于 IPv4 /8、IPv6 /16、条目上限、合并后区间数有下限（`defaultIPLists` 里 Tor 300、AWS 1000、GCP 60，改了要同步 `TestDefaultIPListSources` 与 RESEARCH 的实测数字）、相对旧版缩水云名单 30% / Tor 60%；每个名单独立，一个失败不影响别的，旧数据保持不动；只留生效版与上一版，读不出来退回上一版。新增名单只要往 `defaultIPLists` 加一项并给解析器。
- 分类优先级：内网 → 扫描器 → **Tor 出口（`KindTor`，高把握，不自动处置）** → 厂商机房 → ip2region 机房 → **云名单命中（机房，中等把握，证据 `list:aws`）** → 教育 → 通用机房词 …。任务 `node:iplists_refresh` 每 6 小时；总览接口 `ip_lists`（没有数据为 `[]`）。变异检查 `docs/node-defense/mutate-lists.sh`（61 个），改这条链路前后都要重跑，不得有 SURVIVED。

## 节点侧使用与扫描关联（V-73，迁移 00090，2026-11-04）
- 2026-11-12 起表与读接口（`DeviceHolders`、`AccountUsage`、`RuleFacts`）都在 usage 模块（`usage/service/profile.go`）；`ScannerSources`（从防御小时汇总挑扫描类来源，守卫 `TestScannerSourcesPG`）4.5b 起在 security（`service/defense_scanner_sources.go`），app 的 `guardNode` 把它传给 `usage.RuleFacts`，节点名经 `NodeLabels` 补。下面是口径，文件位置以 usage 为准。
- `node_usage_daily`（日、节点、订阅、设备键 HMAC 摘要；首次/最近在线、刷新次数）给 `node_alive_ips` 补上历史，保留 90 天（`UsageRetentionDays`，`RetentionTables` 末尾；表不是追加写，清理走普通分批 DELETE）。`IngestOnline` 在写完 alive 之后顺带写它，节奏同 `aliveRefresh`（2 分钟内不重写），失败只记警告不挡上报。一天按北京时间（`usageLoc`，和 guard 的每日拉取同口径）。
- 读接口在 `service/usage.go`，给防御中心用：`DeviceHolders(ip, days)`（现算该来源的设备键摘要去反查订阅，**只有 IP → 订阅这个方向**，摘要不能还原成 IP）、`AccountUsage(subIDs, days)`（每日设备数、节点数、流量〔`node_user_traffic_hourly`，北京时间分天〕，各节点分布）、`RuleFacts`（近 7 天：每订阅「一天 ≥10 个不同设备键」的天数、设备键被 ≥3 个订阅共用、扫描关联）。扫描关联 = 防御小时汇总里近 7 天出现过场景 9/11/12（多端口、内核端口扫描、扫描工具指纹）且 ≥3 条事件的来源，现算摘要去在线历史里找哪些订阅用过；握手失败、认证失败这类场景真用户也会触发，不用来关联账号（`TestAccountUsageAndRuleFactsPG` 钉住，做过变异：把场景 3 加进去会变红）。
- 设备键就是来源地址（IPv4 按地址、IPv6 按 /64），手机换网会增加，公司出口会被多个账号共用，所以这些信号都只是弱信号，规则分低且不算强证据。
- 服务器 DDNS 域名（11-05，迁移 00104，用户定家宽一律用域名）：`servers.ddns_host`（后台录入，节点通道不碰；库里 CHECK 小写域名至少两段）。自家基础设施防御豁免（security 的 `loadExemptions`、`ExemptionOverview`）经 node 的 `DefenseInfraAddrs`（`service/ddns.go` 的 `infraAddrs`，守卫 `defense_port_pg_test.go` 的 `TestInfraAddrsFollowDDNSPG`）：填了域名的按域名现解析（系统解析器、3 秒超时、进程内缓存 5 分钟，失败也缓存），解析不出来才退回库里记的 IP；没填的照旧。接入时回填的 `public_ipv4` 对家宽会过期，所以不再当家宽的依据。后台服务器编辑框多「动态域名」，详情侧栏显示。

- 节点可同时属于多个权限组（2026-11-05，用户定，对齐 Xboard 的 `server.group_ids`；迁移 00112）：表 `node_pool_members(node_id, pool_id)` 取代 `nodes.pool_id`（已删列与索引），`model.Node.PoolIDs`（`[]uuid.UUID`，gorm `serializer:json`，读库经 `repo.nodePoolIDsCol` 聚合、只读）；写走 `repo.SetNodePools`（先清后写，调用方在事务里）。`CreateNode` 的 `NodeInput.PoolIDs`、`PatchNode` 的 `NodePatch.PoolIDs`（`*[]uuid.UUID`：nil 不改，给了整体替换，空 = 清空）、批量修改的 `NodeBatchFields.PoolIDs` 都经 `nodeLockPools`（去重、按 id 升序、≤64 个、`LockAssignablePools` 全部要存在且未停用，否则 422 `pool_ids`）；在役节点不许清空（422 `pool_ids`）。接口一律 `pool_ids`（请求数组、`AdminNode.pool_ids`），列表行是 `pools:[{id,name,status}]`（按名称排序）。
  - 下发：`DeliveryNodes(poolIDs)` 用 `node_pool_members` 子查询，一个节点在多个所取的池里也只出一行；池的「仅限用户组」只看「节点所属 ∩ 套餐所取」的那些池——其中有不限组的池就对所有组开放，否则取各池名单并集（`deliveryNodesWhere` 的 `groupsExpr`）。名单 `Rosters`：节点的名单是它所属各池名单按 UID 去重的并集（`nodePoolRoster`，同一组池共用一份结果；单池仍共用池名单切片，只读）。防御开关的池覆盖按「这台服务器上各节点所属的池」合并（`effectiveDefenseQuery`）。`activationWarnings`、列表的 `Pooled/PoolActive/PoolBound/GrantedPlans` 都按「任一所属池」判。
  - 权限组就是 Xboard 的 server_group（低级、企业、试用、高级、软路由、boos 等基础组），不再拼「A + B + C」组合池；套餐绑的是这些基础组。boos 是管理员专用的权限组（管理员订阅本来就拿全部在线节点，见上一条）。「客户端」不做权限组：对应 Xboard 的节点标签 `tags`，极速系列节点打「客户端」标签，客户端订阅用 `?filter=客户端` 取（节点名子串或标签整串相等，见 `module-subscription.md`）。
  - 守卫：`delivery_multipool_pg_test.go`（线路只出一次、限组口径、名单并集）、`node_list_pg_test.go` 的 `TestNodeMultiPoolPG`。

## IP 归属地库分层兜底（2026-11-11，只用于展示，不进判定）
- `internal/pkg/geoip` 的 `Resolver.Lookup` 先查 ip2region，缺项再用外部 MMDB 兜底库（`External`，DB-IP Lite 城市 + ASN）补：国家、省、城市、运营商各自缺才补，已有的一个字不动；ip2region 已给中文国家时不混入外部库的英文省市；补来的运营商是 AS 组织名（英文），按名字重判网络性质。IPv6 没有 xdb 或海外 IPv4 缺城市时靠它。风控判定仍只认 `ipintel`，`Classify` 的 `Input.GeoRegion`（ip2region 的省）只用来纠正「ASN 表记 CN、ip2region 记香港 / 澳门 / 台湾」：港澳台一律不算国内（阿里云香港、腾讯云香港）。
- 归属单位（`guard` 画像的 `owner`）分层在 `app/adapters.go` 的 `ownerChain`：纯真库优先（IPv4），没有结果再用外部库的 AS 组织名；画像 `geo`（country / region / city / isp / display）来自 `guardGeo` 包的 `Resolver`，`GET /v1/guard/profile/ip` 只增字段。
- 热换：`Resolver` 每 5 分钟（`reloadInterval`，由 Lookup 里抢到 CAS 的那次查询做，不另起 goroutine）比对 xdb 与 MMDB 文件的大小和修改时间，变了就换新并清缓存；xdb 搜索器必须在 `ipv4SearchMu` / `ipv6SearchMu` 锁内取（换库在同一把锁里替换并关闭旧的）；MMDB 换库在写锁内关闭旧 reader，查询持读锁。新文件打不开保留旧库。更新脚本 `deploy/update-geoip.sh` 每月原子替换文件（见 `deploy-scripts.md`、RUNBOOK 第 20 章）。
- 配置 `geoip.city_db` / `geoip.asn_db`（缺省 `/opt/pandora/geoip/dbip-{city,asn}-lite.mmdb`），缺文件只记 Info。系统状态新增组件 `geo_db`「IP 归属地库」（第 15 个，`report/service/system_geo.go`）：库日期 = xdb 文件头第 4–7 字节生成时间 / MMDB 构建时间 / 纯真库末条记录里的日期；自动更新的库超过 90 天告警，纯真库只显示（`Informational`）。
- 守卫：`geoip/external_test.go`（合并规则、缓存、换库；设 `GEOIP_REAL_CITY_DB` / `GEOIP_REAL_ASN_DB` 才跑真实文件冒烟与 rename 原子替换）、`ipintel/classify_test.go` 的港澳台用例、`deploy/update-geoip_mock_test.sh`。授权与署名见 `docs/third-party-data.md`。

## 国家归属多数表决（2026-11-22，用户定）
- `geoip/arbitrate.go`：纯真（`qqwry.LookupArea`，国内只写省市、海外国名连写地名，`CountryKey` 按国名前缀与省市词归成 ISO 键，港澳台并入 CN）、ip2region、外部 DB-IP 各投一票。规则：两个其他库一致 → 压过纯真；纯真与任一其他库一致 → 纯真赢；否则平票，**以其他库为准**（ip2region 优先于外部库）；其他库都没票才用纯真。装配 `Resolver.UseQQWry`（wire.go，只在纯真文件存在时）；没接纯真时不改任何结果、不多查外部库。
- 只改国家与地区（改判时地区取外部库的英文省城，其余清空）；运营商 `ISP` 与画像的「归属单位」（`ownerChain`，纯真优先，中科院、学校等精准文字）一律不动。分歧时 `Location.CountryNote` 记各路结论与表决结果（一致时为空），暂未进 API。
- `ipintel.Classify` 的 `Domestic`：归属地（表决后）国家明确不是中国时不算国内，压过 ASN 注册国（阿里云美国段 ASN 为 CN）。只会把国内降为非国内、不会新增国内；国内机房策略（enforce 的前提）因此对这类海外段不再命中，上线前用误判回放核对。守卫 `geoip/arbitrate_test.go`、`ipintel` 的 `TestClassifyDomesticFollowsGeoCountry`。
