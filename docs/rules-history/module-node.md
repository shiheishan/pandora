# module-node：搬出的历史理由与实现细节

> 2026-11-16 规则瘦身时从 `.claude/rules/module-node.md` 原样搬出，含被精简条目的完整原文；一字未改。
> 当前约束以规则文件为准，这里只作背景，不自动加载。

# 节点模块：编排、下发与会话
- 独立节点商品（`node_products`、`node_product_prices`）2026-11-12 迁到 catalog（表、后台上架改价下架、`node.product_*` 审计都在那边，见 `module-catalog.md`「独立节点商品」；门户商品列表、买家资格与取价在 order）。node 只剩两件事：`nodes.allow_standalone_sale`（独立售卖开关，默认 false，迁移 00114）；给 catalog 提供节点事实（实现它的 `SaleNodes`，`service/sale_nodes.go`）：`SaleNodeFacts`（一条 SQL，展示名、是否退役或删除、售卖开关，含已删除的节点，`repo.SaleNodeFacts`）、`LockSaleNode`（上架时锁节点行，与改开关、退役互斥）。node 不读 catalog 的表。
- 独立节点授权（`node_grants`）2026-11-12 迁到 subscription（表、授权的增改收回、门户「我的独立节点」与改放、购买履约、到期任务都在那边，见 `module-subscription.md`「独立节点授权」）。node 这边只剩：
  - 线路（`withGrantedNodes` 按 `q.SubscriptionID`）与名单（`Rosters` → `withGrantedUsers` 按订阅 id）经端口 `NodeGrants`（`UseNodeGrants`，subscription 实现，在 `MissingPorts` 里）读有效授权；只有授权绑的那一份有这个节点。没装配时当没有授权（只少并上，不多放行；`service/grant_nodes.go`）。节点不在任何池时授权也进名单（`poolRosters` 的 `withEntries`）。守卫 `TestGrantDeliveryPG`（名单不并授权会变红，2026-11-12 验证过）。
  - 给 subscription 提供节点事实（实现它的 `GrantNodes`）：`GrantNodeNames`（含已删除的节点，`repo.NodeDisplayNames`）、`GrantNode`（只认没删除的）、`MarkUsersChanged`、`BumpUsersEpoch`。

## 名单与线路资格
- 后台节点列表 `QueryNodes` 一页固定 10 条 SQL（一页 + 在线、指标、身份、套餐用量等批量读），与行数无关；守卫 `service/node_list_stmt_pg_test.go`（2 台与 6 台服务器条数相同，并钉住条数；逐行查会变红，2026-11-13 批 6.2 验证过）。加列先看能不能并进已有的批量读。
- 管理员订阅拿全部在线节点（2026-10-29，DEV-LEDGER 目标 2）：`ServingSubscription.Admin` 为真时 `poolRosters` 把它放进每一个池（不看套餐绑池、池的用户组限定，限速不套用套餐版本、设备数只认订阅上的覆盖，`adminDeviceLimit`），线路侧 `NodeQuery.Admin` 取全部池里满足 `DeliverableNodeCond` 的节点（`loadAdminDeliverableNodes`，池的用户组限定清空）；账号仍要 active、订阅仍要生效且未到期，只有「流量用尽移出名单」对管理员豁免（SQL 在 subscription 的 `repo.ServingSubscriptions`）。管理员身份归 auth：subscription 经 `AdminDirectory` 端口（`UseAdmins`，auth 的 `AdminIDs` 实现）每次现取，node 不碰 auth；`GrantAdmin`/`RevokeAdmin` 在事务里经 identity 的 `NotifyRosterChanged` 登记提交后推进名单纪元。测试在 `service/admin_delivery_pg_test.go`（名单含所有池、普通用户不变、缓存不串、撤销立即回收）。

## 订阅线路缓存
- `DeliverableNodes` 的结果按（套餐版本, 用户组）在进程内缓存 5 秒（`service/delivery_cache.go`：expirable LRU 1024 个键 + singleflight 合并同键并发未命中，出错不缓存）。订阅 id、用户 id 不进键，现算也不能依赖它们；要加新输入就得同时改键。管理员那份全节点线路单独一个键 `adminDeliveryKey`（所有管理员共用），与「<版本>/<组>」的键不会相撞；缺了它管理员的全节点列表会被缓存给同版本的普通用户（`TestAdminDeliveryCacheDoesNotLeakPG` 守着）。
- 失效：本进程推进下发纪元时（`epoch.go` 的 `bumpErr`）整份清空，后台改了线路下一次拉取就是新的；心跳失联等别的变化最多晚 5 秒进订阅。缓存第一次用到时才建（库的清理 goroutine 停不掉）。不是安全边界：能不能连看节点名单（纪元推送），订阅与账号资格由拉取路径每次现查。
- 独立节点授权（`node_grants`）并进订阅线路时排在套餐线路**前面**（`withGrantedNodes`，用户 2026-11-11 定：独立节点排最前），套餐线路里与授权同一条的不重复；守卫 `TestGrantDeliveryPG` 里不排序的顺序断言（原 `TestNodeGrantsPG`，改回把授权追加在后面会变红，2026-11-11 验证过）。

## 生效路由与配置文档
- 单个节点的文档生成失败只跳过该节点（`assembleServerConfigs` 返回跳过集合），同批其余服务器与节点照发；不要改回整批失败。被跳过的节点不在下发的文档里，节点端会停掉它的入站直到配置修好。ERROR 只在下发路径记（`ServerConfigs`，供配置纪元与建流对齐）；只读路径（节点列表、`ConfigLaggingCount`）调 `serverConfigsWithSkips` 不记日志：列表把这些节点显示为 failed（「面板生成配置失败：…」），落后计数算上它们。

## 同机端口（先到先得）
- 「是不是面板机」的判断地址由 `portCheckAddrs` 给（节点对外地址加服务器的公网、私网 IP 与主机名）：服务器主机名是 localhost 或 localhost.localdomain（廉价机的默认名）时不参与，否则 443 这类面板端口会把任何这样的机器误判成面板机而被拒（2026-11-08 香港hkt独立1 的 325、757 就是这样被拒的）；节点自己的对外地址写 localhost 仍判为面板机。守卫：`TestPortCheckAddrsIgnoresLocalHostname`。

## 服务状态与运行态
- **一拍心跳一条语句**（2026-11-10）：`RecordHeartbeat(ctx, serverID, nodes, metrics, at)` 把服务器心跳、实例心跳、这台机器自己的节点状态、`nodes` 上合并的状态、机器指标点交给 `repo.RecordBeat`（`repo/beat.go`），各是同一条语句里的一个写 CTE，一次往返、一次提交；原来是 5 条各自提交的语句。写 CTE 看同一份快照、互不依赖；任何一项失败整拍都不落，下一拍再写。守卫 `service/heartbeat_stmt_pg_test.go` 用 `reqstats` 钉住每拍 1 条 SQL，往心跳里加东西要加进这条语句，不要另发一条。起因是线上慢 SQL 一半来自心跳；线上慢的主因是主机 CPU 被同机其他服务占满，各类语句耗时分布一样，合并只减少暴露次数。

## 流量上报
- 2026-11-12（批 4.3）起留档、扣量、小时汇总与在线来源都属 usage 模块（`module-usage.md`），node 只编排：入口 `IngestTraffic`（`service/traffic_ingest.go`）事务外 `usagesvc.PrepareTraffic`，事务里读节点倍率 → `usage.RecordTraffic` → `repo.AddNodeUsage` 累加节点本周期用量、新超限推纪元。`report_id` 必填，`UNIQUE(server_id, report_id)` 去重；同 id 不同摘要不入账并回 `usagesvc.ErrTrafficReportConflict`（仍 ack，防死循环）。
- 在线 `IngestOnline` 只按服务器、名单过滤后交 `usage.RecordOnline`，再把留下的条目的地址经 `Defense` 端口交给 security 记认证来源（`RecordAuthSources`）；节点列表在线与流量、设备计数、看板在线数、按节点流量都经 `Usage` 端口（`service/usage_port.go`，`UseUsage`，进 `MissingPorts`）读，窗口由 node 按设备策略算好传过去。node 的测试环境经 `withUsage`（`traffic_helpers_pg_test.go`）装真的 usage service。

## 并发与单进程假设
- 全量名单按 `UsersChunkSize`（500 人，一块编码后不到 32 KB）分块，发送循环逐块现转现发（`grpc/control_convert.go` 的 `usersFullChunks`），不要改回先转整份再发：gRPC 发送缓冲 32 KB 以上直接占 1 MB 一档，合批对齐后几百条流同时发全量，块大或整份先转就是几百 MB 的瞬时内存（10-14 闸门量到，守卫 `TestUsersFullChunkFitsSendBuffer`）。增量上限是另一个常量 `UsersDeltaMax`（5000），增量不分块。

## 在线升级、节点 CA、节点端发布包
- 2026-11-12（批 4.4）拆到 fleet（`node_ca`、`server_upgrades`、`/pdnd/…` 与 `POST /v1/servers/upgrade`），规则见 `module-fleet.md`。node 这边：实现 fleet 的 `Servers` 端口（`service/fleet_port.go`：服务器事实、会话升级事实与下发、`nodes.changed`、下载地址），经 `Fleet` 端口（`UseFleet`，在 `MissingPorts` 里）调升级视图、回报（先规整原因码与 detail 再交 fleet）、Hello 对账与超时巡检；任务 `node:upgrade_watch` 仍在 `task/task.go`。

## 分级压缩（11-10，迁移 00142，用户定：保留期不变，越旧压得越狠，不漏关键信息）
- 实测（11-10，线上导出到本机）：指标每天 17.5 万点 → 2～7 天层每天 2.56 万点；留档 3 天前的行均 842 → 171 字节；小时汇总按日合并 24.8 万行 → 5.4 万行。压缩只是不再长那么快：已有文件不会自己缩小，删掉的空间由新数据复用。

## 节点防御（2026-11-12 批 4.5b 起在 security）
- 两个端口在 `service/defense_port.go`：node 定义 `Defense`（`UseDefense`，进 `MissingPorts`）由 security 实现；node 的 `*Service` 实现 security 的 `DefenseNodes`（服务器、节点、权限组事实走 `repo/defense_facts.go` 的批量读，各一条 SQL；ASN 表与名单状态；自家地址；`MarkConfigChanged`）。测试：`defense_port_pg_test.go`（端口实现、DDNS、灰名单拉取守卫、在线入账交出的地址），`defense_stmt_pg_test.go`（装真的 security 量各路径 SQL 条数，与搬家前对比）；流量环境里的 `fakeDefense` 是给不测防御的用例的空实现。

## 节点端：只换分流不重建入站（2026-11-03）
- `pdnd/node/config_apply.go` 的 `applyConfigOnce`：节点已在服务、节点类型没变、新旧配置去掉分流键（`outbounds`、`routes`、`final`）后规范序列化相同（`routingOnlyChange`）→ 只调内核 `SetRouting` 热换分流，不重建入站（在线连接不断、用户表不动、不重装名单）。`Core` 接口新增 `SetRouting`（`ScopedCore` 加前缀转给内核；内核原来就有，整份 `Build` 校验通过才换，被拒时旧分流原样保留）。其余任何键变了（端口、协议参数、证书、限速等）仍整代重建。
- 分流被拒走原有的坏版本台账（旧配置继续服务、按退避重试，重试不会重建入站）。动机：2026-11-03 实测在后台改一条路由，节点日志出现「入站已就绪」（入站被重建），在线用户会瞬间重连。守卫：`node/config_routing_hot_test.go`。
