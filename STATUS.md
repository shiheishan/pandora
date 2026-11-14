# Pandora 线上状态（一页，每次发布覆盖重写）

> 只写「现在是什么」，不写历史；历史在 `DEV-LEDGER.md`（11-12 之前的在 `ledger/archive/`）。线上机器用别名 `<AT-PANEL>`。
> 最后更新：2026-11-14（cfa70501 已上线，库 153）

## 线上面板

| 项 | 值 |
|---|---|
| 二进制 SHA256 | `5c481a60c5ed9bf7…`（2026-11-14 02:29 CET 上线） |
| 对应提交 | main `cfa705019`（6e651f9b 之上加「封国内机房」四级风险手动开启与「自己的机器」标记 `80e602c95`，加前端嵌入） |
| 库版本 | 153（00147–00149 分销；00150 分销商专属折扣列；00151 拦截报告开关与告警溯源列；00152 `guard_events (token_hash, at)` 部分索引；00153 `node_defense_own_sources`） |
| 封国内机房 | 策略仍是「仅观察」；线上风险等级 3（观察 11 / 30 天，27 个未登记来源都还有 7 天自动豁免）；「自己的机器」0 条 |
| 回滚件 | 程序 `<AT-PANEL>:/opt/pandora/bin/pandora.prev`（= `115a450ac2fc5d85…`，6e651f9b，认库到 152；00153 只加一张空表，旧程序不读它，可直接换回，要彻底退回再跑 00153 Down）；升级前备份 `/var/backups/pandora/pre-upgrade-20261114-022918.dump`（库 152） |
| 拦截报告 | 已上线，**开关关着**（防御设置「拉取额度与自动封禁」卡里「名单拦下真实订阅时出拦截报告」）；防御处置方式是拦截模式 |
| 运维文件 | `configure-app-role.sql`、`bootstrap.sh` 随包同步到 696f1aff 的版本 |
| 分销 | 代码已上线并线上验收过（11-13）；后台订阅域名有「分销专用」组；**总开关已开**（11-13，统一 8 折、每日上限 200）；可在「分销商」里给单人设专属折扣（留空跟统一）；申请按账号每小时 5 次；门户测试账号留着一条已通过的分销商记录 |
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

## 本次上线验收（2026-11-13 16:53，696f1aff）

- 门禁（本机，Go 1.26.10）：全仓连真库 108 个包过；迁移包在共用测试库上失败（推测被别的会话迁过），build.sh 用一次性库重跑往返 6 项全过、0 跳过；lint 0、depguard 无漂移；前端 `npm run check` 210 文件 2449 用例全过。
- 部署：dry-run 通过后正式跑，`DEPLOY_OK new=11b2cfc84ab6c69b db=149`，停服到起服约 1 分钟；30 秒内应用日志无新增 error，之后 serve、worker 也是 0 条。
- 上线后：serve、worker active；门户、后台 readyz 200；库 149，新表新列都在；现有订阅与订单没有被标成分销（0 / 0 / 0）。
- 真实路径（门户测试账号，公网域名）：登录 200、我的套餐 1 份、订阅链接 1 条、分销入口接口 200（`enabled: false`）；Clash Verge UA 拉订阅 200（74 个节点，与上次上线相同）、sing-box UA 200，两者都带私有 DoH 地址。
- 部署后 8 分钟内订阅拉取 ok 5 次；`revoked` 30 次全来自一张 11-08 吊销的旧链接，按小时看上线前后都在每小时 60–90 次，不是这次引起的。
- 分销线上验收（同日稍后）：测试账号开 1 份分销订阅，三种客户端 UA 从专用域名拉取都 200、不外露站点信息、首拉激活；销毁退回、销毁后 404；余额扣回归零、总开关关回。细节见 DEV-LEDGER 批 9。
