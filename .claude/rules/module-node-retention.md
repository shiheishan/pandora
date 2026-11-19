---
paths:
  - "panel/internal/module/node/service/retention*"
  - "panel/internal/module/node/service/compact*"
  - "panel/internal/module/node/service/metrics*"
  - "panel/internal/module/node/repo/retention*"
  - "panel/internal/module/node/repo/compact*"
  - "panel/internal/module/node/repo/bootstrap_retention*"
  - "panel/internal/module/node/repo/metrics*"
  - "panel/internal/module/node/repo/traffic*"
  - "panel/internal/module/node/task/**"
---

# 节点模块：保留期、分级压缩、订阅流量历史

## 保留期
- 任务 `retention:node`（`task/task.go`）按 `service/retention.go` 的 `RetentionTables` 逐表分批清：流量上报、指标、在线设备 31 天，小时汇总 400 天，安装令牌 30 天（用量五张表从 4.3 起由 `PurgeRetention` 委托 usage 清，表顺序与任务名不变；`node:compact` 先降采样指标再调 `usage.CompactTraffic`）；防御小时汇总 365 天、批次号水位 3 天、认证来源回放 30 天（这三张表 4.5b 起由 `PurgeRetention` 委托 security 的 `PurgeDefenseRetention` 清，表顺序不变），防御按天汇总与规则历史永久保留（见 `module-security.md`）。
- 安装令牌（`bootstrap_tokens`）只删没用过、且过期或作废满 30 天的（`repo/bootstrap_retention.go`，也排除被身份引用的）；用过的跟身份走，永远不删（`server_identities.enroll_token_id` 以 RESTRICT 引用）。
- 库里 `bootstrap_tokens_guard`（迁移 00037）对 DELETE 只放行同一类行，30 天写死在函数体里：改保留期要同时改 `BootstrapTokenRetentionDays` 并另写迁移改函数。
- 截止时刻在库里按 `now()` 算（`make_interval`），不用进程时钟，免得面板时钟快于库时被 guard 拒掉整批。

## 分级压缩（11-10，迁移 00142，用户定：保留期不变，越旧压得越狠，不漏关键信息）
- 任务 `node:compact`（每天 04:14，排在保留期清理之后）调 `service/compact.go` 的 `CompactHistory`，三步都可重复执行，每天把保留期内够年龄的时间段全走一遍（漏跑的天自动补上）；出错或超时停在当前位置，已做的不回退。守卫 `service/compact_pg_test.go`。
- 指标 `node_metrics`：2 天内原样（产品只读最近 24 小时）；2～7 天按 5 分钟一桶、7 天以上按 1 小时一桶，每桶留第一个点（锚点）和「与锚点相比超出容差」的点里变化最大的 3 / 6 个，其余删掉——一小时都一样就只剩锚点。规则与两层的年龄下限在库函数 `thin_node_metrics(from, to, tier)` 里（SECURITY DEFINER，已登记白名单），Go 传得更早也会被收回；改 `MetricsRawDays` / `MetricsFineDays` 要同时改函数。量度是和锚点比而不是和前一个点比，所以重复执行结果不变；每桶有上限是因为多实例服务器的两台机器交替上报，点与点之间一直在跳。
- `node_metrics_recorded_at_idx` 已删：按时间段取数靠主键 `(server_id, recorded_at)` 的跳扫（PG 18），`purge_node_metrics` 不再排序。不要加回来，也不要换成 BRIN（降采样后旧页被新行复用，BRIN 会失效）。
- 流量留档 `node_traffic_reports`：3 天后没有问题的上报（`invalid_count = 0 AND unlisted_count = 0`）把 `entries` 清成 `[]`（库函数 `trim_node_traffic_reports`），行、合计、条数、摘要都在，`(server_id, report_id)` 去重与质量统计不受影响；有问题的上报原文留到保留期满。所以 `entry_count > 0` 而 `entries = []` 表示原文已清，不是数据坏了。清空后的行不再提前删：它是防重放扣费的去重记录，缩短去重期是钱上的决定，要用户定。`id` 列已删，主键就是 `(server_id, report_id)`（约束名仍是 `node_traffic_reports_server_report_key`）。
- 节点 × 订阅小时汇总 `node_user_traffic_hourly`：63 天以前的按北京时间并成每天一行，落在当天零点（UTC 16:00）那一行（`repo/compact.go` 的 `RollupUserTrafficDay`，一条语句）。63 天 = 按小时读它的最远距离（流量排行 30 天区间 + 快照最早 31 天前）再留余量；更早的只有按北京时间分天的读取，合并后结果不变。新加按小时读这张表、且回看超过 63 天的功能，要先改 `UserHourlyDetailDays`。
- 删掉之后再拿这枚令牌来登记，拒绝原因从 `token_expired` 变成 `token_unknown`（行已不在）；面板与节点端都不该依赖这两个原因的区别。
## 订阅流量历史（2026-11-10，后台用户详情「流量」页签）
- 2026-11-12 起路由、handler 与 service 都移到 usage 模块（`usage/handler/traffic_history.go`、`usage/service/history.go`，路径与 JSON 不变）；下面的口径照旧。
- `GET /v1/subscriptions/:id/traffic`（usage handler `traffic_history.go`，只读，`RequireAuth`，`Cache-Control: no-store`）：读 `node_user_traffic_hourly`（已是每小时汇总，不扫原始上报）。回 `{daily:[{day,upload,download,billed}], hourly:[{at,upload,download,billed}]}`：`daily` 固定近 `TrafficHistoryDays`=31 天、按北京时间（`usageLoc`，同 `AccountUsage` 与 guard 每日拉取）切天、`day` 是日期串；`hourly` 固定近 `TrafficHistoryHours`=72 个整点（UTC，RFC 3339）；两个序列都连续升序、没有流量的桶补 0（`service/traffic_history.go` 补零，repo 只回有数据的桶）。upload / download 是实际字节，billed 是乘过节点倍率后扣进配额的字节。订阅不存在或没有流量时全 0、不报错（node 不读订阅表，属主是 subscription，所以不校验订阅是否存在）。
- 与 subscription 的 `subscription_usage_daily`（按站点时区切日的扣量，给用户端「用量」曲线）是两份数据：这里按节点入账汇总、北京时间切天，口径不同，不互相对账。保留期见「保留期」一节（小时汇总 400 天，窗口 31 天内不受影响）。
- 守卫：`service/traffic_history_pg_test.go`（合并节点、排除别的订阅与窗口外、补零连续、北京时间切天；把按日 SQL 的时区改成 UTC 边界用例会变红，2026-11-10 验证过）。

> 从 `module-node.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-node.md`。
- 客户端网段重传 `server_peer_loss_hourly`（迁移 00159）：按 (服务器, 小时, 网段) 累加心跳增量，保留 48 小时（`PeerLossRetention`），在 `compact` 里随指标一起清。读接口 `GET /v1/servers/:id/peer-loss?hours=`（只读）给整机重传、前 5 网段与「去掉它们后」的重传率。
