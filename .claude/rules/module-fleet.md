---
paths:
  - "panel/internal/module/fleet/**"
---

# 机队模块：节点 CA、在线升级、节点端发布包

2026-11-12（批 4.4）从 node 拆出不常用的那几块（用户「只拆不常用的那几块」），行为不变。表名不改。

## 表与边界
- 属主表两张：`node_ca`（节点 CA，私钥封存 AAD `pandora/node-ca/key/v1`，存量密文靠它，不能改）、`server_upgrades`（在线升级任务，迁移 00060）。pdnd 发布包与安装脚本不碰表。
- 依赖方向 node → fleet，fleet 不 import node。fleet 经自己定义的 `Servers` 端口（`UseServers`，node 的 `*Service` 实现，在 fleet 的 `MissingPorts` 里）取：`UpgradeServers`（一条 SQL 批量读服务器事实：id、是否 ready、版本、摘要）、`UpgradeSession`（会话里的升级事实）、`SendUpgrade`（经会话排 `Command.upgrade`）、`ServerChanged`（推 `nodes.changed`）、`InstallBaseURL`（下载地址，与安装命令同一个 `installTarget`）。分发目录 `UsePdndDist` 是配置值，不算端口。
- node 经它定义的 `Fleet` 端口（`UseFleet`，在 node 的 `MissingPorts` 里）调 fleet：`ServerUpgradeViews`（后台服务器列表与详情的升级视图）、`RecordUpgradeReport`、`SucceedUpgradeBySHA`（Hello 对账）、`WatchUpgrades`。
- 留在 node 的（和节点表写在同一条 SQL 里，拆开要多往返）：`servers`、`server_instances`、`server_instance_nodes`、`node_metrics`、心跳与节点通道；接入身份与安装令牌（建连校验身份那条 SQL 连着服务器表，令牌与身份同一事务写）。node 签证书、认证书用 fleet 的 `CA`、`ParseNodeCSR`、`IssueClientCert`、`ServerIDFromCert`。升级能力位 `FeatureUpgradeV1` 与 `SessionUpgradeInfo` 的采集在 node 的会话层（Hello 时取）。
- 不改的名字：任务 `node:upgrade_watch`（任务仍在 node/task，调 node 的 `WatchUpgrades` 委托 fleet）、审计 `server.upgrade_requested`、提交后键 `node:upgrade_dispatch`、实时 topic `nodes.changed`、路由 `POST /v1/servers/upgrade`（fleet handler 的 `RegisterAdmin`）与 `/pdnd/install.sh`、`/pdnd/bin/:name`、`/pdnd/sha256/:name`（`RegisterRoot`）。forbidigo 白名单是 `internal/module/fleet/handler/pdnd_dist.go`。

## 在线升级（规格 `.claude/briefs/upgrade-spec.md`）
- 信任根在节点：面板不验签，只检查 `pdnd-manifest.json` 与 `.sig` 在分发目录里、清单能解析（schema 1、版本、serial、只认 linux-amd64 / arm64、文件名固定），且托管的二进制摘要与清单一致（`service/pdnd_manifest.go` 的 `PdndTarget`，小文件按 size+mtime 缓存）。下载地址 = 安装脚本同一个 origin + `/pdnd/bin/<file>`。签名文件只看结构（key_id 16 位小写 hex、sig 解码 64 字节）。
- 能不能升按 `upgrades.go` 的 `upgradeBlock` 依次判：未结束任务 → 发布包原因 → 非 ready → 没在线会话 → 会话没协商 `upgrade_v1` → 架构不在清单（取 Hello 自报的 arch，不用后台可改的 `servers.architecture`）→ 摘要已是目标 → `build_serial` 不比目标新。原因码与后台 `infra.ts` 的 `UPGRADE_REASON_TEXT` 同一张表，加码两边一起改。`build_serial` 与 arch 只在会话状态里，不落库。
- `RequestUpgrades`：去重后 1..50 台（`UpgradeBatchMax`，前端 `UPGRADE_BATCH_MAX` 同值）；没装配分发 503、发布包不可用整单 409；一个事务里逐台判、批量插 sent（部分唯一索引 `server_upgrades_open_key` 挡同台第二条未结束任务，冲突的回 `in_progress`）、审计 `server.upgrade_requested`（`server_set`，带建成的 server_ids、目标版本与 serial、请求数与拒绝数）；提交后经会话排 `Command.upgrade`，排上才写 `sent_at`，没排上当场 failed + `not_connected`。
- 状态只在带旧状态条件的 UPDATE 里改，影响 0 行当作别处已处理：staged 只从 sent；failed 与 rolled_back 都从 sent / staged / succeeded / timed_out（超时只是面板猜测，以节点回报为准）；Hello 自报摘要等于目标 → succeeded（未结束的，或这台最近一次已超时的；更早的超时不翻）。
- 回报：Hello 带的 `last_upgrade` 与流上的 `UpgradeReport` 都走 node 的 `RecordUpgradeReport`：node 先规整（原因码 `cleanText`、detail 截到 1024 字节），fleet 落库时原因码为空记 `unknown`、详情为空存 NULL。`RecordHello` 先记 `last_upgrade`，记不上返回 `ErrUpgradeOutcomeUnrecorded`、建流失败不发 Welcome（节点留着结局文件重连再报）；流上的回报记不上只能记日志（节点发出即删），是已知限制。下发后流在送达前断了的任务停在 sent，要等期限超时才能重发。
- 期限 = 建任务时刻 + 180 秒确认窗 + 10 分钟；`node:upgrade_watch`（每分钟）把过期未结束的标为 timed_out（每轮 500 条，SKIP LOCKED）。每次状态变化推 `nodes.changed`。
- 后台服务器 DTO 带 `binary_sha256`、`upgrade{available,target_version,reason}`、`last_upgrade`（DTO 在 node/handler；node 的 `Server` 上 `Upgrade` / `LastUpgrade` 两个字段是 fleet 的 `ServerUpgradeOption` / `ServerUpgradeJob`，由 `ServerUpgradeViews` 一次批量填）；目标版本不另开接口。`server_upgrades` 暂无保留期清理。

## 测试
- fleet 自己的：CA 生成与签发（`ca_test.go`）、CA 存取（`ca_store_pg_test.go`，真库）、发布包与安装脚本、`upgradeBlock` 与视图的纯函数、下载地址（假 `Servers`）。
- 经 node 入口的完整链路（发起升级、回报、Hello 对账、超时巡检、服务器列表）在 node 的 `upgrades_pg_test.go`，夹具 `withFleet` 装真的 fleet；SQL 条数钉在 `fleet_stmt_pg_test.go`（发起 5、回报 1、Hello 4、列表 5、巡检 1，与拆分前相同）。
