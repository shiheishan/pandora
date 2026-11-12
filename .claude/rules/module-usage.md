---
paths:
  - "panel/internal/module/usage/**"
---

# 用量模块：节点上报的流量与在线

2026-11-12（批 4.3）从 node 拆出，行为不变。表名沿用 node_ 前缀，不改名。

## 表与边界
- 属主表五张：`node_traffic_reports`（上报留档）、`node_traffic_hourly`（节点小时汇总）、`node_user_traffic_hourly`（节点 × 订阅小时汇总）、`node_alive_ips`（在线来源）、`node_usage_daily`（在线设备每日历史）。别的模块不读写这几张表。
- 依赖方向 node → usage → subscription。usage 不 import node：上报的类型（`TrafficReport` / `TrafficEntry` / `OnlineEntry`）、名单判定 `Membership` 都在 usage 自己定义，node 的会话层类型字段一一对应，入账时逐条转换。
- 构造 `usagesvc.New(repo, charger, keys)`：扣量端口 `TrafficCharger` 由 subscription 实现（`ChargeTraffic`、`SubscriptionIDsByNodeUIDs`），设备键 HMAC 由 `*crypto.Keys` 实现（`InfoHMACNodeDevice`，存量摘要靠它，不能改）。没有 `Use*` 注入，不进 `MissingPorts`。
- 不在 usage 的：机器指标 `node_metrics`（和心跳是同一条语句 `repo.RecordBeat`，拆开要多一条 SQL；4.4 随 fleet 走）、节点本周期用量 `nodes.traffic_used_bytes` 与超限、设备限制的策略与 strict 名单（Redis）、节点名、防御小时汇总。

## 入账
- 流量：node 的 `IngestTraffic` 编排——事务外 `usagesvc.PrepareTraffic`（编号 1–64 个 `[A-Za-z0-9._:-]`、条目 ≤5000、按规范顺序排好、算内容摘要），事务里读节点倍率 → `RecordTraffic`（留档 → 扣量 → 两张小时汇总一条语句）→ node 累加节点用量；40P01 / 40001 由 node 整笔重试。每份上报的 SQL 条数与拆分前相同。
- `RecordTraffic` 返回 `Replay`（同编号同摘要，什么都没写）或各节点实际字节 `NodeBytes`（合规条目含名单外，上行 + 下行饱和加法，只有 > 0 的）；同编号不同摘要记 ERROR 并回 `ErrTrafficReportConflict`，编号不合规回 `ErrTrafficReportInvalid`，会话层对这两种照样回 ack。
- 折算是纯函数（`tally.go`）：不合规（节点不在倍率表里、uid ≤ 0、单方向 > 30 GB，或同一 (节点, uid) 合并后超限）只留档计数；名单外留档、不扣；倍率 decimal 向零截断，每个 (节点, uid) 一次。
- 在线：node 先只留这台服务器上的节点、名单内的正 uid，`RecordOnline` 换订阅（找不到的丢）、只存设备键摘要（IPv4 按地址、IPv6 按 /64，`DeviceKey`；node 的防御层按同一个键归并来源），写在线来源与当天的每日历史；刷新粒度 `aliveRefresh` 2 分钟，每日历史写失败只记 Warn。不开事务。

## 读
- 节点列表 `NodeLiveStats(ids, onlineSince, trafficSince)`、设备计数 `OnlineDevices` / `DeviceCountsAbove` / `DeviceCounts`、看板 `OnlineSubscriptions`：窗口都由 node 按设备策略算好传进来。
- 订阅流量历史 `SubscriptionTraffic` 与路由 `GET /v1/subscriptions/:id/traffic`（后台，`RequireAuth`，`no-store`，路径与 JSON 沿用 node 时期；id 不是 UUID 回 404）：近 31 天按北京时间分天、近 72 小时按整点，补零连续。
- 报表：`TrafficBySubscription`、`TrafficQuality` 由 report 的 `Usage` 端口直接调；`TrafficByNode` 只有节点 id，report 仍经 node 取（node 补名称与展示名，多一次往返）。
- 防御画像：`DeviceHolders`、`AccountUsage`（节点只给 id，名字由 app 的 `guardNode` 经 node 的 `NodeLabels` 补，节点行不在的那项去掉）、`RuleFacts(scanners)`（扫描类来源由 node 的 `ScannerSources` 从防御小时汇总挑好传进来，回看 `ScannerLinkDays` 7 天）。

## 保留与压缩
- 任务名不变：`retention:node` 仍按 node 的 `RetentionTables` 逐表清，这五张表由 node 的 `PurgeRetention` 委托到 usage（留档与在线 31 天、小时汇总 400 天、每日历史 90 天）；`node:compact` 里 node 先降采样指标，再调 `CompactTraffic`（3 天前的留档清条目原文、63 天前的节点 × 订阅小时行按北京时间并成日行）。年龄下限在库函数里另有一道（迁移 00142），改数要同时改库函数。

## 测试
- usage 自己的 PG 测试（`helpers_pg_test.go` 的夹具，扣量用假实现）：流量历史、每日历史与来源反查、账号用量与规则事实；纯函数在 `tally_test.go`、`online_test.go`。
- 经 node 入口的完整链路（名单过滤、倍率、节点用量、保留与压缩）仍在 node 的 PG 测试里，夹具装真的 usage service。
