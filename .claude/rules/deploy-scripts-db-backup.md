---
paths:
  - "panel/deploy/backup-*"
  - "panel/deploy/verify-backup*"
  - "panel/deploy/restore-postgres*"
  - "panel/deploy/bootstrap.sh"
  - "panel/deploy/configure-app-role.sql"
  - "panel/deploy/postgresql-pandora.conf"
  - "panel/deploy/pg-revive*"
  - "panel/deploy/systemd/**"
---

# 部署脚本：数据库角色、加密备份与服务加固

- 数据库角色分权与迁移：
  - 角色划分：`pandora_owner`（建库与迁移属主）、`pandora_app`（业务运行时角色）。
  - 执行顺序：`bootstrap.sh roles` → `pandora migrate up`（通过 `pandora_cli` 注入 `PANDORA_DATABASE_MIGRATION_URL`，仅运行在清理环境变量后的子 shell 中）→ `bootstrap.sh grants`（运行 `configure-app-role.sql` 收敛权限）。升级前必须先全量转储（`pandora_pre_upgrade_dump`）。守卫：`db-roles_pg18_test.sh`。
- 加密备份与防篡改验证：
  - 备份三件套（`backup-postgres.sh`、`verify-backup.sh`、`restore-postgres.sh`）采用 age 私钥（`/etc/pandora/backup-age.key`）加密，备份包含由 HMAC 签名的本地封条（`.seal` 文件，`pandora backup seal-local`）。
  - 留存按个数（`deploy.env` 的 `PANDORA_BACKUP_RETENTION_COUNT`，默认 3，用户 2026-11-10 定，取代原来的按天 `RETENTION_DAYS`）；`backup-postgres.sh --local-only` 只做本地一份、不传异地、不跑异地 hook，给部署与改库前的备份用，异地一天只传定时单元那一次。既有主机的 `deploy.env` 要补 `PANDORA_BACKUP_RETENTION_COUNT`（安装器升级会补缺失的键），否则新脚本拒绝备份。
  - 运维连库函数 `pandora_pg` 在备份三件套中内联独立实现，以 postgres 超级用户直连回环 `127.0.0.1:POSTGRES_PORT`，口令通过 `PGPASSWORD` 传入，不依赖 `runuser`（以兼容 systemd 的 `SystemCallFilter=~@privileged` 限制）。守卫：`backup-scripts_mock_test.sh`、`backup-provenance_mock_test.sh`、`webdav-backup-hardening_mock_test.sh`。
- PostgreSQL 与 Redis 服务加固与调参：
  - PostgreSQL 配置：`postgresql-pandora.conf` 安装至 `/etc/postgresql/18/main/conf.d/pandora.conf`，检查 `include_dir = 'conf.d'` 生效后再应用。
  - systemd Drop-in 配置：写入 `pandora.conf` 限制内存与禁止换出（`MemorySwapMax=0`）；PostgreSQL 设置 `OOMPolicy=continue` 与崩溃拉起脚本 `ExecStopPost=+/opt/pandora/deploy/pg-revive.sh %i`（仅在被杀且无停止任务时拉起）。守卫：`pg-revive_mock_test.sh`。加固支持通过 `deploy.env` 中的 `PANDORA_SYSTEMD_HARDENING=0` 关闭。
  - Redis 依赖与配置：必须使用 Redis 6.0 及以上版本（`redis-server`），配置文件追加 `# >>> pandora` 块（`appendonly yes`、`maxmemory-policy noeviction`、`save ""` 等），并依据内核 IPv6 支持与 Redis 版本适配 `bind` 语法。守卫：`redis-hardening_versions_docker_test.sh`。

> 从 `deploy-scripts.md` 拆出，按路径单独加载，文字未改。
