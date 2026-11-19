# Pandora 线上状态（一页，每次发布覆盖重写）

> 只写「现在是什么」，不写历史；历史在 `DEV-LEDGER.md`（11-12 之前的在 `ledger/archive/`）。线上机器用别名 `<AT-PANEL>`。
> 最后更新：2026-11-19 12:55 CET（面板 13233e39，库 159，含迁移 00159；炸鸡入口三台 pdnd 都是 2026.11.19-d3a3b14f）

## 线上面板

| 项 | 值 |
|---|---|
| 二进制 SHA256 | `803700144eeca2ea`（前 16 位，完整值见发布清单；上一版 `4dc653b9c21804eb`），两个运行进程 active，readyz 200，部署后日志无新增 error。 |
| 对应提交 | `13233e39`：Hello 自报的已应用摘要记进这台机器（修新接入机器一直「配置落后」），另含别的会话的 lint 小修 `e87fd1ad`。已部署、健康通过；业务验收：炸鸡入口四条机器记录全部「配置跟上」（金丝雀由落后 1 变为跟上 1）。此前 `8ec9c559`：按客户端网段看重传（心跳 `peer_loss`、表 00159、`GET /v1/servers/:id/peer-loss`、服务器详情「网络」段）＋ 安装脚本改调节点端 `net-tune`。已部署、健康通过；业务验收：接口 200、真站详情页「网络」段显示真实数据（无 JS 报错）、生成的安装脚本含 `net-tune`。未做：用户实测。此前 `c5f4631d` 链路节点地址优先服务器动态域名。 |
| 库版本 | 159（00159 `server_peer_loss_hourly`，保留 48 小时）；此前 158（00157 访问请求关联；00158 链式组 chain_groups/chain_members 与 servers.role）；此前 156（00156 `guard_gateway_history.user_id` 外键改 RESTRICT）；此前 153（00147–00149 分销；00150 分销商专属折扣列；00151 拦截报告开关与告警溯源列；00152 `guard_events (token_hash, at)` 部分索引；00153 `node_defense_own_sources`）；154（00154 `integrity_checks` 加确认三列）；155（`guard_gateway_history`及批次撤回/用户清理函数）；另有运维加的 `monitoring` schema 放 pg_stat_statements（不归迁移管） |
| 封国内机房 | 策略仍是「仅观察」；风险等级 3（观察 11 / 30 天）；会被封的（把握高的云厂商）来源 5 个：1 个是自家服务器，4 个只靠 7 天自动豁免：阿里云 123.57、华为云 124.70 天天连（不是我们的机器，用户 11-14 说明），阿里云 47.123、腾讯云 129.204 只连过 1 次；其余 23 个把握中的不在封禁范围里；「自己的机器」0 条 |
| 回滚件 | `<AT-PANEL>:/opt/pandora/bin/pandora.prev` 对应 `8ec9c559`，哈希前缀 `4dc653b9c21804eb`（同库版本 159，可直接换回）；再往前回 `c5f4631d` 要按 00159 Down 删表，升级前库备份 `/var/backups/pandora/pre-upgrade-20261119-120911.dump`，先问。 |
| 慢查询统计 | 11-14 起开着 pg_stat_statements：`/etc/postgresql/18/main/conf.d/pg-stat-statements.conf`（只这一行预加载，产品的 `postgresql-pandora.conf` 仍没装）＋ 库里 `monitoring.pg_stat_statements`；查：`sudo -u postgres psql -p 5440 -d pandora -c "SELECT calls, round(total_exec_time) ms, left(query,80) FROM monitoring.pg_stat_statements ORDER BY total_exec_time DESC LIMIT 20"`；撤销：`DROP EXTENSION pg_stat_statements; DROP SCHEMA monitoring;` 删文件后重启 postgresql@18-main |
| 拦截报告 | 已上线，**开关关着**（防御设置「拉取额度与自动封禁」卡里「名单拦下真实订阅时出拦截报告」）；防御处置方式是拦截模式 |
| 运维文件 | `configure-app-role.sql` 已同步8818063bb，`bootstrap.sh`与随包版本一致；其他10个运维文件漂移仅报告、未替换 |
| 分销 | 代码已上线并线上验收过（11-13）；后台订阅域名有「分销专用」组；**总开关已开**（11-13，统一 8 折、每日上限 200）；可在「分销商」里给单人设专属折扣（留空跟统一）；申请按账号每小时 5 次；门户测试账号留着一条已通过的分销商记录 |
| 节点端分发 | `/opt/pandora/pdnd-dist/` = `2026.11.19-d3a3b14f`（main d3a3b14f，serial 1795086359，amd64 `6a9f2164…`、arm64 `a5827f5a…`，已签名并核对；11-19 换上，含 `net-tune` 与网段重传上报）。炸鸡入口三台（203.0.113.112 金丝雀，203.0.113.131、203.0.113.105 于 11:50 UTC 重装）都已是这一版（重装脚本同金丝雀，回滚件 `/usr/local/bin/pandora-native.rollback-1119`，后两台未逐台核对）；其余服务器版本未动（面板会显示可升级，不会自动升）。ny-zhaji-any 轮换来的新入口机会自动装这一版。上一版 `pdnd-dist.bak-20261119b-63de4c1f`，再前 `pdnd-dist.bak-20261119` |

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

## 本次上线验收（2026-11-14 13:00 CET，8818063bb）

- 部署、健康、本批业务均通过；用户亲自确认待做。起服后serve/worker未见新增error，自动回滚保险已取消。
- 七七云网关历史27438条（九类计数见账本），独立「安全 → 日志 → 网关历史」；重复校验新增0、已存在27438。回环129条原样保留标记，不参与实时风控与来源排行。
- 四种订阅入口×Clash/sing-box两种格式共8次200，64235/48454字节，与改前一致。SubSieve active/enabled、其他机场不动、七七云专用feed disabled。
- 真站后台展开证据/回环筛选、1280/375无横向溢出；真站截图超时未产出（本机mock双尺寸截图已产出）。旧独立判定/规则线索匿名，不猜用户；源库保留，镜像订单/流量/重置和profile_events不迁。

## 本批上线验收（2026-11-14 13:21 CET，599ad095c）

- 无迁移，生产库仍155；发布前 dry-run pending=0，部署、grants、起服与30秒日志检查通过。自动回滚保险15分钟，真实业务验收后已取消。
- 网关历史页增加全档汇总：来源已记录 24,446、回环 129、私有/内网 0、来源未记录 2,863、已关联记录 22,013、未关联记录 5,425、关联账号（去重）747。汇总不随筛选/分页/空结果改变。
- 未关联分类：全部 5,425；回环 46；私有 0；未记录 2,690；来源已记录但未关联 2,689。真站页面筛选与空结果状态通过，1280/375 无横向溢出。
- 真实订阅四入口×两UA 8次200，正文64253/48347字节；归档总数27438、分类与回环画像验收通过；serve/worker/SubSieve active，safe-change保险已取消。
- 已知未做：真站截图仍未产出；用户亲自确认待做。生产聚合EXPLAIN约44ms，不加缓存或索引。

## 本批关联溯源验收（2026-11-14 15:45 CET，477518ea3）

- 纯真库文件存在且启动无告警；真实 IP 画像返回纯真归属单位与 geo。历史 IP画像新增 `gateway_history` 轻量引用（最多100条），账号画像同样返回网关历史引用；不解封全表证据、不参与当前风控。
- 真实接口核对：IP画像字段含 `gateway_history`，历史样本返回归属单位「中国–台湾–台中市 中华电信」、geo 与18个当前画像账号；账号画像字段含 `gateway_history`。历史案件/快照仍是归档证据，不假绑当前案件。
- 历史页真实 IP 提供 IP 画像入口；已关联账号进入账号画像；回环 IP 仍不提供真实溯源入口。画像内展示「七七云网关历史」卡片，历史账号可跳转。
- 部署无迁移（库155），二进制 `f10ff8472711ac59c2c76a3b21cef977ee723d8c4cd9a4ca2aa3c64f9db8aaca`，serve/worker/SubSieve active，真实订阅回归保持8次200；归档27438/唯一27438/去重账号747。自动保险已取消。
- Go真库与前端完整门禁通过。真实点击已复核：历史行首条真实IP（203.0.113.125）→ IP画像；画像显示纯真归属「中国–台湾–台中市 中华电信」、当前账号和「七七云网关历史」；IP画像账号首行 → 账号画像；账号画像显示「七七云网关历史」卡片。

## 本批 UI 体验与排障编号验收（2026-11-15 06:36 CET，c659a7100）

- 正式构建：前端逐文件嵌入一致，Go vet、web 测试、迁移往返 6 项 PASS/0 SKIP；线上无迁移，库 155；`DEPLOY_OK`，新二进制 SHA256 `2553a62c…`，旧程序留在 `pandora.prev`。
- 部署后 serve/worker active，两个 readyz 通过；脚本等待 30 秒检查应用日志，无新增 ERROR。日志中既有访问留证告警仍存在，不是本批引入。
- 真实订阅四入口×Clash/sing-box 两种 UA 共 8 次 200，Clash 正文 64253 字节、sing-box 正文 48347 字节；网关历史 27438 条、汇总与未关联/回环保护断言通过。
- 用户亲自确认、真站截图仍待做；自动化真实业务验收已完成。

## 既有业务验收（2026-11-13，分销）

- 门禁（本机，Go 1.26.10）：全仓连真库 108 个包过；迁移包在共用测试库上失败（推测被别的会话迁过），build.sh 用一次性库重跑往返 6 项全过、0 跳过；lint 0、depguard 无漂移；前端 `npm run check` 210 文件 2449 用例全过。
- 部署：dry-run 通过后正式跑，`DEPLOY_OK new=11b2cfc84ab6c69b db=149`，停服到起服约 1 分钟；30 秒内应用日志无新增 error，之后 serve、worker 也是 0 条。
- 上线后：serve、worker active；门户、后台 readyz 200；库 149，新表新列都在；现有订阅与订单没有被标成分销（0 / 0 / 0）。
- 真实路径（门户测试账号，公网域名）：登录 200、我的套餐 1 份、订阅链接 1 条、分销入口接口 200（`enabled: false`）；Clash Verge UA 拉订阅 200（74 个节点，与上次上线相同）、sing-box UA 200，两者都带私有 DoH 地址。
- 部署后 8 分钟内订阅拉取 ok 5 次；`revoked` 30 次全来自一张 11-08 吊销的旧链接，按小时看上线前后都在每小时 60–90 次，不是这次引起的。
- 分销线上验收（同日稍后）：测试账号开 1 份分销订阅，三种客户端 UA 从专用域名拉取都 200、不外露站点信息、首拉激活；销毁退回、销毁后 404；余额扣回归零、总开关关回。细节见 DEV-LEDGER 批 9。
