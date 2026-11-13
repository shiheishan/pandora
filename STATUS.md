# Pandora 线上状态（一页，每次发布覆盖重写）

> 只写「现在是什么」，不写历史；历史在 `DEV-LEDGER.md`（11-12 之前的在 `ledger/archive/`）。线上机器用别名 `<AT-PANEL>`。
> 最后更新：2026-11-13（d4c42691 已上线，库 146）

## 线上面板

| 项 | 值 |
|---|---|
| 二进制 SHA256 | `686734c86c7bc27a…`（2026-11-13 09:51 CET 上线） |
| 对应提交 | main `d4c426917`（批 5–8 与 00142–00146；版本号注入为 `d4c426917`，诊断摘要能看到「版本」「构建提交」） |
| 库版本 | 146（00142 节点历史分级压缩、00143 独立节点绑套餐、00144 退役节点运行状态收口、00145 工单分类、00146 两步验证） |
| 回滚件 | 程序 `<AT-PANEL>:/opt/pandora/bin/pandora.prev`（= `cdb7a956…`，只认到库 141）；升级前备份 `/var/backups/pandora/pre-upgrade-20261113-094736.dump`；库要回退须先按 RUNBOOK 恢复这份备份再换回旧程序 |
| 运维文件 | `/opt/pandora/deploy/configure-app-role.sql` 已同步到 main 的版本（登记 00142 的两个清理函数），旧版留 `.bak-20261113` |
| 节点端分发 | `/opt/pandora/pdnd-dist/` = `2026.11.13-487b1fdb`（serial 1794561412，amd64 `c513b56d…`、arm64 `6ae78bc8…`，已签名并用内置公钥核对）；上一版 29ca5a42 留在 `pdnd-dist.bak-20261113-29ca5a42` |

## 发布规则（2026-11-11 起，阶段 0）

1. **只从 main 发布**：先合进 main，再用 `ops-local/release/build.sh <工作区>` 构建；它拒绝不在 main 上的提交，产出 `release.manifest`。
2. **一条命令部署**：`<AT-PANEL>:/root/pandora-release/deploy.sh <发布目录> <旧哈希前 16 位>`，先 `--dry-run`；第一步跑 precheck。
3. **迁移号**：合进 main 时才定号，紧接 main 的最大号；守卫 `panel/db/migrations/versions_test.go`。
4. **部署时用的运维文件随包走**（11-13 起）：`configure-app-role.sql`、`bootstrap.sh` 由 build.sh 从发布提交里取出带进包，deploy.sh 在 migrate 之后、grants 之前换上（失败一起换回）。其余运维文件（备份脚本、单元、nginx 模板）只在 dry-run 与正式跑时列出漂移、不自动换，要人工核对。当前已知漂移：`backup-postgres.sh` 线上是旧版（按天留存），仓库新版要 deploy.env 加 `PANDORA_BACKUP_RETENTION_COUNT`，不能直接覆盖；`/opt/pandora/deploy/systemd/` 下的单元副本旧，但 `/etc/systemd/system/` 里实际生效的已含日志轮转修复。

## 进行中

| 项 | 状态 |
|---|---|
| pdnd HTTPS 长轮询死锁 | 已修复并全量升级：48 台在线服务器都是 `2026.11.13-487b1fdb`（线上 29ca5a42 + 本修复 + B13，分支 `rel-pdnd-1113`）。离线的 日本zou1（29ca5a42）、日本zou2（1b84d0e1）没升，上线后要补点升级 |
| 性能闸门 | 本次发布未跑（用户定「不跑，直接发」），本机无面板闸门环境 |
| CI | GitHub 账单未恢复，门禁靠本机 |
| 本地 main | 11-13 已推送（覆盖远端 main：远端原有的 4 个 HY3 提交按用户定挪到分支 `hy3/superset-p0`，旧 main 顶留 `archive/main-20261113`；HY3 单独、暂不用） |
| 00142 分级压缩 | 每天 04:14 UTC（奥地利 05:14）跑，第一次在 11-14；函数与运行角色执行权已核对。压缩前：`node_metrics` 1,367,875 行 / 289 MB，`node_traffic_reports` 353 MB |

## 本次上线验收（2026-11-13）

- 第一次部署：迁移 141 → 146 跑完后 grants 失败（线上 `configure-app-role.sql` 是 11-08 的旧版，不认 00142 的 `trim_node_traffic_reports`），deploy.sh 自动换回旧程序、起服、readyz 正常，库停在 146；旧程序在 146 上照常服务、日志无新增 error。约 09:47–09:48 停服约 1 分钟。
- 同步 `configure-app-role.sql`（与线上旧版只差登记 `thin_node_metrics`、`trim_node_traffic_reports` 两个函数）后重跑：`DEPLOY_OK new=686734c86c7bc27a db=146`，约 09:50–09:51 再停服约 1 分钟。
- 上线后：线上二进制哈希与制品一致、二进制里有注入的提交号；serve / worker / feed active；库 146；serve、worker 日志无新增 error（4 条 warn 是上线前就有的「访问留证上报里有不合规的桶」，当天上线前已有 862 条）。
- 真实路径（门户测试账号，公网域名）：登录 200、我的套餐 4 份、订阅链接 4 条、拉订阅 200（74 个节点行，上线前 75；推测差的一个是下面这台离线节点，未核对）。
- 节点：2 分钟内上报指标的服务器 47（上线前 48），差的一台见「进行中」第一条。
