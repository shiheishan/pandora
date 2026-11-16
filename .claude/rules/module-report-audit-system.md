---
paths:
  - "panel/internal/module/report/service/system*"
  - "panel/internal/module/report/service/diagnostics*"
---

# report：系统状态、健康补缺与诊断摘要

## 系统状态的运维看板类组件（G9，2026-11-04）
- 系统状态现在共 15 个组件（11-10 加 `task_queues`，见下「系统健康补缺」；11-11 加 `geo_db`「IP 归属地库」，见 module-node-ipintel.md「IP 归属地库分层兜底」），`node_access` 是节点访问留证健康（11-05，见 module-access 规则）。
- `GET` 系统状态在原来的 8 个组件之后多 4 个（`service/system_extra.go`），告警就在仪表盘「系统状态」卡里（非 ok 的排前面），不另发外部通知（用户 11-04 定「通知在面板里就行」；11-10 起 down 的组件另进后台告警中心，仍不发 Telegram，见下）：`disk`（根分区与备份目录所在分区取最紧的，≥80% 告警、≥90% 不可用）、`jobs`（用数据巡检最近一次的时间当后台定时作业的探针：>90 分钟告警、>6 小时不可用）、`subscription_pull`（订阅拉取日志最近一条 >12 小时告警，只告警不判不可用）、`tls_certs`（对官网、订阅域名分组、通信域名逐个 443 握手看叶子证书剩几天，<14 天告警、<3 天或连不上不可用；挡在前面的 CDN 证书也算，用户看到的就是它；进程内缓存 1 小时；域名清单由 app 的 `reportDomains` 适配 settings 与 subscription，最多 12 个）。读不到或没数据一律 `unknown`，不影响整体 `degraded`。
- 磁盘读数用 `statfs` 变量（测试替换，`system_extra_test.go` 的 `init` 让它默认读不到，别的用例不依赖跑测试那台机器的盘）。新增组件要同步前端 `dash/api.ts` 的 schema、`dash/system.ts` 的名字与指标、假后端 `dev/mock/admin/dash.ts`，以及 `service/system_alerts.go` 的 `componentNames`（告警标题用，`TestComponentNamesCoverAll` 守着）。

## 系统健康补缺（2026-11-10 第 4 批，迁移 00133）
- 共 14 个组件，第 11 个是 `task_queues`（`service/system_queues.go`，排在 `jobs` 之后）：可选端口 `Deps.Queues`（`TaskQueues`，app 的 `report_queues.go` 用 `asynq.Inspector` 读 critical / default / low 三个队列与 worker 心跳；Inspector 在 `buildServices` 建一份，worker 的队列指标共用，随 `services.close` 关）。没有 worker 或最老一条待处理等了 ≥30 分钟为 down；≥5 分钟、有队列暂停、有在等重试、当天（UTC）有失败为 warn；死信（archived，asynq 留 90 天）只展示不判定。
- `mail` / `telegram` 多 `failed_24h`、`sent_24h`、`oldest_wait_minutes`、`sent_p50_seconds`、`sent_p95_seconds`（notify 的 `DeliveryCountsByChannel(ctx, now)`，一条 SQL；等待与耗时排除营销模板 `marketingCodes()`，群发排最后是设计）：非营销最老一条排队 ≥2 小时 down、≥30 分钟 warn，有在重试 warn；失败数只展示（地址写错的永久失败也在里面）。
- `tls_certs` 先解析再握手（`probeHost`，测试替换），`metrics.hosts` 逐域名给 `host / addresses / days_left / error`；有域名解析不到为 down（原因「域名解析不到：…」），连不上照旧 warn。
- 自动进告警中心：serve 里 `RunSystemAlerts` 启动 1 分钟后、之后每 5 分钟现算一次系统状态（不走缓存），down 的组件经 notify 的 `RaiseSystemAlert` 落一条（来源 `system`、级别严重、去重键 `system:<组件>:<UTC 日>`，持续不可用只加次数），只进告警中心、不发 Telegram；warn 不报。放 serve 不放 worker：worker 停了正是要报的事。
- 自动收口（11-10）：同一轮里回到 ok / warn 的组件经 notify 的 `ResolveSystemAlerts` 把它还开着的 system 告警收口（`acked_at` 置上、正文加「（已自动恢复）」、去重键改成 `…:resolved:<秒>`，同一天再坏会新开一条），只推一次告警实时事件、不写审计；unknown 不算恢复。没有迁移。真实路径守卫 `internal/app/system_alert_path_pg_test.go`（真库里停掉 miniredis 再恢复）。

## 批 3 诊断摘要（2026-11-12，未部署）
- 新增管理员只读 `GET /v1/system/diagnostics`：report 的 `Diagnostics` 合并 serve 注入的 `RuntimeDiagnostics` 与现有系统状态聚合。每项带 section/key/label/value/unit/source/state；失败、未采集用 unknown，不用 0。
- app 的 `reportRuntime` 从既有 Prometheus registry 白名单聚合，绝不返回路由标签、地址、身份或任务正文。HTTP P50/P95/P99 是进程启动后累计 histogram 桶内插值；最高桶以外只给下界，不是最近一分钟的精确统计。活跃请求含 SSE；SSE 结束后才计入耗时。
- 前端沿用系统状态卡，增加诊断抽屉入口、重新采样和复制；不改布局。worker 增加短 TTL 的任务耗时快照和 asynq 调度条目逾期，节点增当前会话能力/计算代次/名单出队到匹配成功回执耗时与服务器生命周期聚合。没有协议采样时间戳的端到端流量上报延迟仍明确未采集，不拿接收时刻冒充。

- worker 快照还要求 At 不早于 Inspector 当前进程 Started，避免相同 host/pid 快速复用后读到上一进程样本；过期、未来时间或 JSON 坏掉都算覆盖缺失。

> 从 `module-report-audit.md` 拆出，按路径单独加载，文字未改。
