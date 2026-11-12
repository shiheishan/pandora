# Pandora 线上状态（一页，每次发布覆盖重写）

> 只写「现在是什么」，不写历史；历史在 `DEV-LEDGER.md`（11-12 之前的在 `ledger/archive/`）。线上机器用别名 `<AT-PANEL>`。
> 最后更新：2026-11-12（00140、00141 已上线）

## 线上面板

| 项 | 值 |
|---|---|
| 二进制 SHA256 | `cdb7a956fa960e83…f981d9`（2026-11-12 06:48 CET 上线） |
| 对应提交 | 临时发布构建提交 `74dc9bd06`（只含 00140、00141；main 已恢复） |
| 库版本 | 141（`00140_ticket_message_revisions`、`00141_access_daily_slim`） |
| 回滚件 | `<AT-PANEL>:/root/pandora-deploy-74dc9bd0/pandora.prev`；数据库备份 `/var/backups/pandora/pandora-postgres-20261112T052117Z.dump.age`（本地 verify 通过） |

## 发布规则（2026-11-11 起，阶段 0）

1. **只从 main 发布**：先合进 main，再用 `ops-local/release/build.sh <工作区>` 构建；它拒绝不在 main 上的提交，产出 `release.manifest`。
2. **线上前置检查**：每个部署脚本第一步跑 `<AT-PANEL>:/root/pandora-release/precheck.sh <发布目录>`：没有清单、哈希不符、线上库版本高于二进制认识的最大迁移，一律拒绝。
3. **迁移号**：合进 main 时才定号，紧接 main 的最大号；守卫 `panel/db/migrations/versions_test.go`。
4. 部署照旧拿 `/run/lock/pandora-deploy.lock`，换前核对线上哈希（`expected_old`）。

## 进行中

| 项 | 状态 |
|---|---|
| 00142 node 历史分级压缩 | 已合入 main，未上线；等单独低峰发布 |
| 00143 独立节点绑定指定套餐 | 已合入 main，未上线 |
| 规则文件精简 | 会话超时，未完成 |
| CI | GitHub 账单未恢复，门禁靠本机 |

## main 与线上的差别（`git diff bb82ac98d main`，2026-11-12 核对：`panel/internal`、`panel/frontend/src`、`panel/db` 只差 `versions_test.go` 与 `stack_pg_test.go` 两个测试文件）

- 业务 Go 代码与前端源码：**没有差别**（审计报告里按提交标题比出的「main 独有 7 项」，实际已用别的哈希摘上线，是误报）。
- 只多了运维脚本与测试：备份脚本 `--local-only` 与留存 3 份、nginx 模板里后台构建产物不套限速（线上 nginx 是另配的，模板改动不自动生效）、e2e 脚本去掉二次认证、迁移号守卫。

## 本次上线验收（2026-11-12）

- serve / worker active；public/admin readyz 均 200；库版本 141；线上二进制哈希与制品一致。
- 00141 上线后访问留证新表首次报运行角色权限不足；已执行正式 `bootstrap.sh grants` 收敛权限，之后日志未再出现该错误。
- 备份本地加密文件、封条和摘要均在；`verify-backup.sh` 通过。异地 WebDAV 上传本次卡住后停止，未确认异地备份成功，按未完成记录。
- 00142 未上线，因此没有启用 `node:compact`，线上历史节点数据精度未因本次发布改变。
