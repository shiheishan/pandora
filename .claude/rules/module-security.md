---
paths:
  - "panel/internal/module/security/**"
---

# 安全模块（security）

- 2026-11-12（批 4.5a）由 `module/guard` 整体改名，行为不变。只改了 Go 包路径与 app 里的变量名；表名 `guard_*`、接口路径 `/v1/guard/…`、审计代号、任务名、Redis 键、命令 `pandora admin guard-reset`、前端目录 `admin/screens/guard` 都不改（已落库、在队列里、前端与运维在用）。代码里指「边缘守卫」这块功能的名字（`Guard` 接口、`UseGuard`、`guardNode` 等）保留。
- 守卫、风险评分、蜜罐、行为判定、探测统计的规则在 `panel-http.md`；告警在 `module-notify.md`；后台页面在 `screens-admin-security.md`。
- 4.5b 计划把 node 里的节点防御（`node_defense_*` 15 张表）迁进本模块，往节点推规则包留在 node 的会话层；做完在这里补边界。
