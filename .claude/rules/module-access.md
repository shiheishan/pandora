---
paths:
  - "panel/internal/module/access/**"
  - "panel/internal/module/node/service/access.go"
---

# access 模块：节点访问留证入账

设计与分片见 `docs/pdnd-access-log.md`；节点端是 `pdnd/access`（记录器）与 `pdnd/node/access_report.go`（上报）。

- 原则：节点只如实上报事实，面板入账**不丢东西、不判断**；判断与报告以后在面板里基于入库数据做。
- 通道：`node.proto` 的 `AccessReport` / `AccessAck`，特性 `access_v1`。面板只有装配了入账端口（`nodeSvc.UseAccess`）才在会话里协商它；没协商的流发来的上报被忽略。
- 幂等键是（服务器，窗口起止），不是 report_id：节点重启后同一批窗口可能装进不同的 report_id。已登记过的窗口整个跳过。回 ack 的规则：入账成功或上报本身不合规（`ErrReportInvalid`）都回；临时失败不回，节点 2 分钟后按同一游标重发。
- 校验（`IngestAccess`）：整份不合规直接拒（窗口时间不对、长于 2 小时、比 35 天更旧、比面板快 10 分钟以上、超过 64 个窗口或 20000 个桶）；单个桶不合规（用户号、来源、连接数、目标、网络取值不对）跳过并计数，能修的（失败数超过连接数、首末颠倒、文本超长）修正不丢。
- 日汇总按窗口结束前一纳秒所在的 UTC 日归档，与节点端文件同口径；来源 IP 存完整地址（不并 /64），目标不合并。`node_uid` 是名单里的订阅整数号，换成账号走 subscription。
- 表：`access_windows`（去重，保留 35 天，须不短于节点本地 30 天）、`access_daily`（保留 90 天）、`access_gaps`、`access_status`。保留期清理与账号时间线读接口是切片 3、4，还没做。
- 守卫：`service/service_pg_test.go`（幂等、合并、归档日、无效桶、拒收、仅 stats），`node/service/session_access_test.go`（协商与 ack 规则）。
