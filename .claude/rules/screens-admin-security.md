---
paths:
  - "panel/frontend/src/admin/screens/security/**"
---

# 后台 · 安全与运维

> 按路径拆出的小节（碰到对应源码才加载；改这些页面前先读对应文件）：
> - 日志（审计、访问日志、告警、网关历史、工作台）→ `screens-admin-security-logs.md`（`AuditTab*`、`AccessTab*`、`AccessTools*`、`AlertsTab*`、`GatewayHistory*`、`Workbench*`）
> - 风控、降级开关、首页防御概况 → `screens-admin-security-risk.md`（`RiskTab*`、`RingsView*`、`OverseasView*`、`SwitchesTab*`、`HomeOverview*`）
> - 溯源总览 → `screens-admin-security-trace.md`（`TraceTab*`、`trace*`）

- 11-10 第五批起模块叫「安全」，4 个页签：待处理 / 防御 / 名单 / 日志，分段与「高级」折叠见 screens-admin.md 第五批一条；本文件里的 `#/security/access`、`#/security/audit`、`#/security/trace`、`/security/switches`、`/security/risk` 等旧地址都由 `LEGACY_TABS` 改写到新地址（访问日志 `#/security/logs/access`、审计 `#/security/logs/audit`、来源排行 `#/security/logs/ranking`、风控分段 `#/security/todo/risk`（旧 `/security/risk` 落到待处理页的默认分段）、降级开关在 `#/security/protect/settings` 页下半），组件文件没动。原因（名单增删、设置保存）11-10 起选填。
- 「访问日志」是 audit_events 与订阅拉取日志的归并（安全事件流），不是 HTTP 访问日志：没有方法、路径、状态码与耗时，设计稿的列按契约换义；没有 total，只能按「这页满没满」翻更早。
- 这几张表都不在 SSE 监听里，「实时监控」是第一页 5 秒轮询（界面与代码注释都叫实时监控，不叫尾随）；只有降级开关按 `meta.topics` 接 `switches.changed`。
- 降级开关极性：`enabled` = 功能可用，设计稿的「开启『暂停…』」对应 `enabled=false`。进入降级时原因必填（数据库 CHECK，后端回 409 而不是 422），前端先拦；恢复时可选。
- 批量停用走 `suspended`（可恢复），已停用 / 已封禁 / 后台账号由后端跳过：结果按 `disabled` / `skipped` 汇总，一个都没停成时后端不写结论、前端缓存补丁也不写。
- 产品取舍：「订阅下发使用缓存」开关不做；字典不收 `ops.bulk_export` / `ops.reports` / `node.autoscale`（旧库残留的行按未知 code 显示、照后端极性可切）。
- 审计导出要 reauth，导出日期校验与后端 `auditExportRange` 同键同文案。
- 降级开关页没有顶部说明与只读横幅（说明在 `PAGE_HELP`）。没有关不掉的开关：00002 种的三个核心项（auth.login / subscription.renewal / client.config_sync）没有代码读取，迁移 00064 删去并取消 essential（10-21），`GET v1/switches` 每项只有 code、enabled、reason，按 code 升序。
