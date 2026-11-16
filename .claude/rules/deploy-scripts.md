---
paths:
  - "panel/deploy/**"
---

# 部署脚本与模板
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 边缘 nginx 规约、Cloudflare 真实 IP 信任表 → `deploy-scripts-nginx.md`（`deploy/nginx-pandora.conf`、`render-nginx*`、`update-cloudflare-realip*`）
> - 数据库角色与迁移、加密备份、PostgreSQL / Redis 加固 → `deploy-scripts-db-backup.md`（`deploy/backup-*`、`verify-backup*`、`restore-postgres*`、`bootstrap.sh`、`configure-app-role.sql`、`postgresql-pandora.conf`、`pg-revive*`、`systemd/**`）

- 部署参数不硬编码：脚本与模板不出现真实部署的域名、前缀与密钥。安装时生成并写入 `/etc/pandora/config.yaml`（公共配置）、`/etc/pandora/secrets.env`（服务机密，`root:pandora` 0640）与 `/etc/pandora/deploy.env`（部署变量，`root:root` 0600）。
  - nginx 模板 `nginx-pandora.conf` 只含占位符 `__PANDORA_DOMAIN__`、`__PANDORA_ADMIN_PATH__`；`config.example.yaml` 与 `secrets.env.example` 只放示例值。守卫：`render-nginx_test.sh`。
  - 维护者个人服务器的一次性脚本放仓库根被忽略的 `ops-local/`，不进 `panel/deploy/`。
- 生产只有一种装法：裸机 `install.sh`（系统包 PostgreSQL 18 + Redis + nginx，安装至 `/opt/pandora`，备份在 `/var/backups/pandora`）。单二进制 `/opt/pandora/bin/pandora`，两个常驻服务 `pandora-serve`（Web :9000/:9001 与节点 gRPC :9443）与 `pandora-worker`。守卫：`install_mock_test.sh`。
  - 用户 10-21 定：不做 Docker / Compose / 1Panel 装法（10-21 已删 `panel/deploy/docker/`、`panel-docker.yml` 与 release 的镜像 job），面板独占机器，与 1Panel、宝塔、别的站点共机没有装法。不要再加容器版的分支、镜像或 compose 文件；部署脚本里也不写只为容器存在的开关。
- 失败码在命令那一行取：`cmd || rc=$?`（或 `out=$(cmd) || rc=$?`）。写成 `if cmd; then …; fi; rc=$?` 时 `$?` 是 if 语句自己的退出码 0，会把失败当成功（10-13 安装器真 bug：`pandora_migrate`、`pandora_bootstrap_db`，见 `panel/deploy/install-lib.sh`）。
- 破坏性脚本必须先验证全部前置输入，再做首次破坏动作（先例 `restore-postgres.sh`：三道确认环境变量 `PANDORA_RESTORE_CONFIRM`、`PANDORA_RESTORE_PRODUCTION_CONFIRM`、`PANDORA_RESTORE_EXISTING_CONFIRM`；校验归档来路与角色，在删除正式库前中止）。
- 读配置文件绝不 source / eval（机密与防代码注入）：`render-nginx.sh`、`public-base-url.sh`、`bootstrap.sh`、`restore-postgres.sh` 均使用 awk 逐键解析 KEY=VALUE。
- 对外基准地址 `public_base_url` 规范必须三处同步：`public-base-url.sh` 的 `pandora_valid_public_base_url`、`render-nginx.sh` 的 `public_ipv4` / 域名校验、Go 侧 `panel/internal/pkg/config/validate.go`（production 要求 `https://`）。脚本侧要求 `https://<DNS 域名或公网 IPv4>`。守卫：`public-base-url_mock_test.sh`。 后台「主域名」（settings `site.url`）只改面板拼的链接，不进任何脚本：nginx 的 server_name、面板证书、节点接入地址仍只看 `public_base_url`；换域名的手工步骤（另建 `pandora.site-domain.conf`、certbot webroot）在 RUNBOOK 第 15 章。

- 日志：`/var/log/pandora/{serve,worker}.log` 由进程内 lumberjack 按 config 的 `log.*` 滚动；`logrotate-pandora` 只轮转 `health.log`，绝不能再匹配服务日志（两套轮转动同一个文件会丢日志）。守卫：`logrotate-pandora_static_test.sh`。
- 发布包归档一致性：`build-release.sh` 维护发布清单，脚本与数据文件分别列入 `release_scripts`、`release_data`、`release_units`，拷贝与归档共用同一组列表。安装器专用的辅助库（`public-base-url.sh`、`install-lib.sh`、`platform.sh`）只进发布包，不拷贝至主机安装目录（主机仅装 `HOST_SCRIPTS` 与 `HOST_DATA`）。
- Go 构建工具链锁死：`build-release.sh` 与 `pdnd/release/build.sh` 读取各自 `go.mod` 的 `go` 版本指令，设置 `GOTOOLCHAIN=go<x.y.z>` 并校验产物。实际版本记在包内 `deploy/BUILD-INFO`。守卫：`build-release_toolchain_mock_test.sh`。
- 节点发布清单与签名：`build-release.sh` 只构建一份两架构节点端到 `<输出目录>/pdnd-dist/`，写 `pdnd-manifest.json`（serial 取 `PANDORA_BUILD_SERIAL`，缺省发版提交的 `git log -1 --format=%ct`，同值经 `-X main.buildSerial` 编进 pdnd），再拷进两个包；脚本不碰私钥。`PANDORA_PDND_ONLY=1` 只做到这一步就退出；`PDND_SIGNATURE_DIR` 给出签过名的清单与 `.sig` 时，重新构建出的清单必须与它逐字节相同（可复现构建）才把 `.sig` 放进包里，两者都进 SHA256SUMS。`release.yml` 里签名只在只有 Go 的 `pdnd` job 做（推标签时进 environment `release-signing`，secret `PDND_SIGNING_KEY` 写进 0600 临时文件、用完即删，签完用 `signmanifest -verify` 拿内置公钥核一遍），装 npm 依赖的 `build` job 拿不到私钥。守卫：`build-release_toolchain_mock_test.sh` 第 8 段。密钥运维见 RUNBOOK 第 17 章。
- 健康巡检：`healthcheck.sh` 配合 systemd 单元 `pandora-health.service` 和 `pandora-health.timer`（使用 `OnActiveSec` 避免开机即触发），安装器自动启用。巡检查两个服务、门户与后台的 `/readyz`（serve 自己再 ping PG 与 Redis），以及 worker 与调度器在 Redis 里的 asynq 心跳。守卫：`healthcheck-install_static_test.sh`、`healthcheck_mock_test.sh`。
- 证书续期服务：`edge-tls.sh` 管理 HTTPS 证书软链接至 `/etc/pandora/tls/live/`，续期由 `pandora-tls-renew.timer` 触发，结果记录于 `/var/lib/pandora/tls/status`。守卫：`edge-tls_mock_test.sh`、`tls-renew_static_test.sh`。
- 管理员初始化：`pandora_admin_bootstrap`（`install-lib.sh`）在 `pandora admin has-admin` 退出码为 3 时创建首个管理员；交互模式通过无回显现场提示，无人值守使用环境变量，密码只经 `--password-stdin` 管道传入，绝不进命令行参数或日志。

- CI 门禁约定：`.github/workflows/panel-deploy.yml` 逐一显式列出所有部署脚本测试。新增桩测试（`*_mock_test.sh`）或静态检查（`*_static_test.sh`）必须补充到 CI 清单中。
- IP 归属地库月更（2026-11-11）：`update-geoip.sh` + `pandora-geoip.service` / `.timer`（每月 3 日 04:20，随机延迟 2 小时，`Persistent=true`），更新 DB-IP Lite 两份和 ip2region 两份到 `/opt/pandora/geoip`，校验后原子替换、旧库留 `.prev`、失败保留旧库并告警。脚本在 `release_scripts` / `HOST_SCRIPTS`，两个单元在 `release_units` / `UNITS`，安装器 `enable --now` 定时器；守卫：`update-geoip_mock_test.sh`（本地 file:// 冒充上游）、`install_mock_test.sh`、`build-release_toolchain_mock_test.sh`。纯真库不在更新范围。
- 面板版本与提交号（2026-11-13 批 8.3）：`build-release.sh` 编面板时 `-ldflags -X <模块>/internal/app.buildVersion=$VERSION -X <模块>/internal/app.buildCommit=$COMMIT`（模块路径从 `go.mod` 读，脚本禁词守卫不许出现旧名；`PANDORA_COMMIT` 缺省 `git rev-parse HEAD`，非空时必须是 40 位小写十六进制，否则拒绝）。正式包 `-buildvcs=false` 下 build info 没有提交号，后台诊断摘要的「版本」「构建提交」只靠这两个值。守卫：`build-release_toolchain_mock_test.sh`（两次面板构建都带两个 -X）。维护者本机的 `ops-local/release/build.sh` 是另一条构建路径，要同样加这两个 -X 线上才看得到。
