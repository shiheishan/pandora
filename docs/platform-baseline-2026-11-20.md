# Pandora 基线（P0，只读，2026-11-20）

口径：线上库只读（`pdq.sh`、`monitoring.pg_stat_statements`，统计自上次重置起累计）；前端用本机已构建的 `dist/admin`（旧构建）经静态服务器、无头 Chromium、清缓存、网络与 CPU 限速各 3 轮；Go 与前端行数数的是非测试源码。**不压测、不改线上。**

## 后端：线上库累计耗时前列

| 语句（节选） | 次数 | 累计 | 单次均值 | 说明 |
|---|---|---|---|---|
| `INSERT INTO access_daily` | 27.4 万 | 2288 s | 8.35 ms | 访问留证，节点上报链路，累计第一 |
| `WITH v AS MATERIALIZED (…reason_node_id…)` | 97.8 万 | 1531 s | 1.57 ms | 次数最多，单次不重 |
| `SELECT host(source), kind, confidence…`（来源分类缓存读） | 5.97 万 | 727 s | 12.2 ms | 防御来源分类批量读 |
| `UPDATE quota_balances` | 35.4 万 | 616 s | 1.74 ms | 计费扣量 |
| `INSERT INTO node_traffic_reports` | 36.9 万 | 389 s | 1.05 ms | |
| `COPY access_daily` / `COPY node_traffic_reports` | 18 / 18 | 218 s / 182 s | 12.1 s / 10.1 s | 来源未查，推测是备份或导出，未核实 |
| `WITH shared AS (… node_usage_d…)` 共享 IP 检测 | 945 | 172 s | 181.6 ms | 单次最重的周期查询 |
| 防御汇总 `sum(event_count) … count(DISTINCT source)` | 9329 | 200 s | 21.5 ms | |

规模：封禁规则 736 条，小时汇总 17.3 万行。IP 情报页的小时汇总关联已修（4.2 s → 80 ms，`bc3093680`，未发布）。

## 前端：首屏

- 入口页 `#root` 是空的，没有占位；脚本与样式载入、React 渲染完成前整屏空白。
- 冷启动（清缓存、`dist/admin`、未 gzip，传输 427 KB、3 个请求；主包 `index` 395 KB，`security` 216 KB、`nodes` 145 KB 按页分包）：
  - 快 4G + CPU 4 倍：根节点出内容 0.91–1.25 s（中位 1.0 s）。
  - 慢 4G + CPU 4 倍：2.20–2.30 s（中位 2.27 s）。
  - 这段时间整屏空白（没有首次内容绘制）。
- 已有：登录标志冷启动并行预取 Shell 与当前页分包、发版后旧标签页自动换新（`stale.ts`）、`placeholderData` 保留旧数据。

## 代码量（非测试）

- Go：`panel/internal` 19.0 万行，单文件都 ≤800 行（最大 757，`validate_kernel.go`）。
- 前端：TypeScript/TSX 8.9 万行，CSS 3.0 万行。

## IP 查询的调用点（P1 输入）

- 全面板与 IP 归属、分类相关的引用 136 处、27 个文件。集中在：`node/service/ip_intel.go`（25）、`ip_lists.go`（23）、`security/service/*`（块报告 13、评分 6、画像、回放、决策等 14 个文件）、`app/adapters.go`（6）、`pkg/defprofile`（10）、`pkg/qqwry`。
- 归属单位在 `app/adapters.go` 的 `ownerChain`（纯真优先、外部库补漏）；网络分类在 node 模块的 `Classify`，经 security 的 `IPClassifier` 端口给守卫与防御用。

## 没量的

后端接口 P95 与整页首屏的真实用户数据（线上只有高峰报告里的订阅 91 次拉取、面板 P95 115 ms）；Go 的 deadcode 与前端 knip 的当前报告未跑；`COPY` 的来源。
