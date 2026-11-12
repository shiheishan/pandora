# Pandora 线上状态（一页，每次发布覆盖重写）

> 只写「现在是什么」，不写历史；历史在 `DEV-LEDGER.md`（11-12 之前的在 `ledger/archive/`）。线上机器用别名 `<AT-PANEL>`。
> 最后更新：2026-11-12（bb82ac98d 合回 main）

## 线上面板

| 项 | 值 |
|---|---|
| 二进制 SHA256 | `e8a63214c0c698a0…`（2026-11-11 19:15 上线） |
| 对应提交 | `bb82ac98d`（独立节点只卖给有生效订阅套餐的用户，基于 `a1dd908f`），已合进 main（合并提交 `3c688d27c`） |
| 库版本 | 139（`00139_subscription_permanent`） |
| 回滚件 | `<AT-PANEL>:/root/pandora-predeploy-20261111-node-shop2-bb82ac98/pandora.prev`（= `455abd76`，即 `a1dd908f`） |

## 发布规则（2026-11-11 起，阶段 0）

1. **只从 main 发布**：先合进 main，再用 `ops-local/release/build.sh <工作区>` 构建；它拒绝不在 main 上的提交，产出 `release.manifest`。
2. **线上前置检查**：每个部署脚本第一步跑 `<AT-PANEL>:/root/pandora-release/precheck.sh <发布目录>`：没有清单、哈希不符、线上库版本高于二进制认识的最大迁移，一律拒绝。
3. **迁移号**：合进 main 时才定号，紧接 main 的最大号；守卫 `panel/db/migrations/versions_test.go`。
4. 部署照旧拿 `/run/lock/pandora-deploy.lock`，换前核对线上哈希（`expected_old`）。

## 进行中

| 项 | 状态 |
|---|---|
| 独立节点绑订阅（`feat/node-bind-sub`，迁移原号 00140） | 后端已在分支上提交，前端没做；合并前改号 |
| 工单消息修订（主目录未提交，迁移 `00140_ticket_message_revisions`） | 和上一条撞号，合并前改号 |
| hy2 一系列（#1、#2、hop） | 本地分支，未发布 |
| CI | GitHub 账单未恢复，push 到 main 的触发已撤（`f1f201862`），门禁靠本机 |

## main 与线上的差别（`git diff bb82ac98d main`，2026-11-12 核对：`panel/internal`、`panel/frontend/src`、`panel/db` 只差 `versions_test.go` 与 `stack_pg_test.go` 两个测试文件）

- 业务 Go 代码与前端源码：**没有差别**（审计报告里按提交标题比出的「main 独有 7 项」，实际已用别的哈希摘上线，是误报）。
- 只多了运维脚本与测试：备份脚本 `--local-only` 与留存 3 份、nginx 模板里后台构建产物不套限速（线上 nginx 是另配的，模板改动不自动生效）、e2e 脚本去掉二次认证、迁移号守卫。
