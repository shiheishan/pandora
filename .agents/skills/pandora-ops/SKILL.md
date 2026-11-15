---
name: pandora-ops
description: Pandora 运维总入口：查节点、修节点、改入口、发订阅模板、查转发、发面板、发布 pdnd、Cloudflare 与域名、清理旧服务、验证客户端时先用，按对象分流到对应流程和技能。
version: 1
---

# Pandora 重复运维操作入口

## 用途

这是 Pandora 项目的运维总入口。用户直接提出「查节点」「修节点」「改入口」「发订阅模板」「查占用」「清理旧服务」「发面板」「发布 pdnd」「查转发」「验证客户端」等需求时，先加载本技能，再按对象选择下方流程；不要把本技能当成领域细节的替代品。

## 先做的事（每次）

1. 以用户原话确定对象、范围和验收标准；不要扩展到相邻节点、套餐或机场。
2. 先读 `STATUS.md`（线上现状），再读账本 `DEV-LEDGER.md`（11-12 起的新账本，末尾「未完成与待用户定」；更早的历史在 `ledger/archive/`），必要时读 `~/ai/assets/projects/pandora.md`、`servers/fleet.md`；先查是否已有别的主会话/发布会话在做。
3. 分清：面板节点 `host/port` 是用户入口，`custom_outbounds` 是节点出站；中转线是 `node_relays`，不是父节点地址。不要把入口当出站改。
4. 线上改动前加载 `node-change-protocol` 或 `service-operations`；以 Komari 为准找机器；在机器上执行命令用维护者本机的 `rx.sh`（SSH 优先，连不上自动走 Komari，见本机技能 `remote-exec`）。
5. 记录改前基线（节点真实客户端连通/首字节/吞吐，或服务端端口、进程、日志、磁盘/内存）；准备备份与回滚路径。一次只改一台/一个变量。
6. 预计超过两分钟的命令后台跑；每个阶段向用户报进度。凭据不进命令行、日志、仓库或回复。

## 对象路由

### A. 节点/协议/入口/中转

- 查状态：面板 API / Komari / 节点端 `systemctl`、监听端口、最近心跳；不要只凭 TCP 端口开放宣布正常。
- 改协议、host、port、服务器绑定、relay：先备份原 DTO；停用或按接口要求先退役；改完等待服务稳定，再用真实 mihomo/sing-box 订阅做验收。测试账号必须在该节点权限组。
- REALITY、TUIC、HY2、UDP、IPv6 专用域名：记录 DNS 族（A/AAAA）、客户端 `ipv6` 总开关、SNI/Host、入口 ANY 路由、落地监听和回程；UDP 不通先分入口、转发、落地、本机回程，不能靠 `ss -l` 结论。
- 节点批量推广：先金丝雀一台 → 等待 → 真实客户端 → 分波 → 每波记录 running/重启/告警；不要同时改 50 台。
- 相关技能：`node-change-protocol`、`fleet-assets`、`service-operations`、`qiqiyun-443-sni-route`。

### B. 订阅模板/真实客户端

- 模板代码在 `panel/internal/module/subscription/render/`；改模板同时更新 golden、模板测试和 `.claude/rules/subscription-render.md`。
- 先用真实 mihomo 拉同一份订阅，改前/改后分别测；Clash Meta 的全局 `ipv6`、DNS 模式、sniffer、伪装域名 DoH 会影响整份订阅。
- 验证命令按仓库规则：Go 1.26.10 的相关包测试、gofmt、refactorcheck；节点相关必须真实客户端，不用裸端口探测替代。
- 结果写清「已验证/未验证」以及 IPv4/IPv6、运营商、节点权限组限制。
- 相关技能：`qiqiyun-panel`、`subscription-e2e`、`verify`。

### C. ANY/转发/SNI

- 先列规则、状态、路由、默认目标和健康后端；不要猜默认目标的含义。
- 修改规则：暂停/撤回确认 → 带 etag 更新 → 发布 → 等收敛；改前保存整条规则。规则默认目标 `127.0.0.1:9` 会制造健康告警，不能靠删随机路由处理。
- 规则新增/删除只在用户明确范围内；转发面板与 Pandora 节点配置分开记录。
- 发布后验证探针收敛、监听端口和真实客户端；日志高频告警先统计来源、路径、默认目标，再决定过滤还是修根因。
- 相关技能：`service-operations`、`fleet-assets`；ANY 细节以资产库与奥地利机脚本为准。

### D. 面板/发布/pdnd

- 只从 main 发布（11-11 起）：先合进 main，再 `ops-local/release/build.sh`（拒绝不在 main 上的提交），面板机 `deploy.sh` 先 `--dry-run`；不再从 rel-* 分支摘取。各会话自己的任务自己发、直接向用户汇报；push、tag、Release、节点端升级须用户明说。
- 发布前确认线上版本包含关系、旧二进制哈希和数据库版本，读 `STATUS.md`「发布规则」。
- 面板代码改动：`gofmt`、受影响包 `go vet/go test`、前端 `npm run typecheck`、eslint、vitest、必要时 `npm run build`、`go test ./web`；迁移走 up/down/up；改模块边界时 depguard/refactorcheck。
- pdnd 改动：pdnd 自身 gofmt/vet/test，Linux 专属再按规则测；先金丝雀升级、真实客户端、再分波。分发目录与备份写进账本。
- 线上回滚写清：面板二进制/迁移顺序、pdnd 旧件/重启方式、nginx/规则备份。
- 相关技能：`verify`、`release`、`pre-merge-review`、`node-e2e`、`run-pandora`。

### E. Cloudflare/域名/入口防护

- 先查资产库的域名角色：官网、订阅、通信、支付不能混；订阅拉取、支付回调、节点 gRPC/安装下载不能被官网质询挡住。
- Cloudflare 规则改动前备份 zone ruleset、TTL 和 DNS；Free 版只能用默认 Managed Challenge 外观，托管质询有效期按用户定，不默认一年。
- 官网进站质询要放行 `/.well-known/` 与实际 webhook；订阅、支付、通信独立主机逐一 curl 验证。
- DNS/站点删改前查机场引用、SNI/WS Host、CF 橙云状态；看到 hkh1/jph1/sgh1 等机场节点域名不要当孤儿删。
- 相关技能：`ego-browser`（人工过验证/真实网站）、`service-operations`、`assets`。

### F. 旧服务/资源/清理

- 先列进程、systemd 单元、监听端口、nginx 引用、配置、数据目录和外部 DNS/机场引用；判断「停用」与「删除」分开。
- 破坏性清理必须先备份（tar + 文件清单/大小），确认没有流量/引用；先 stop+disable，观察，再删程序/单元/nginx。`nginx -t` 后只 reload。
- 旧面板清理示例：ready 香港2 的 aegis 三件套备份为 `/root/aegis-cleanup-20261110.tar.gz` 后才删除；pdnd 是 `/usr/local/bin/pandora-native`，不要误删 `/opt/pandora` 外的当前 NativeCore。
- 任何数据库、证书、密钥、服务器删除另行确认；不读或删除 `secrets/`。
- worktree/分支清理加载仓库 `cleanup` 技能，先列清单、归档被 gitignore 的报告、用户确认后再删。

## 收尾格式

每次完成后给用户一张简表：

| 事项 | 结论 | 证据 |
|---|---|---|
| 改动对象 | 实际改了什么 | API/文件/命令 |
| 验收 | 通/不通/未验证 | 真实客户端或测试 |
| 回滚 | 如何恢复 | 备份路径 |
| 未做 | 明确遗漏与原因 | 下一步 |

同时更新 `DEV-LEDGER.md` 的主要节点；资产、服务器、域名、部署方式有变化时更新 `~/ai/assets` 并提交资产库。技能本身只编排流程，具体事实不要硬编码进来。

## 不要做

- 不根据截图或单次延迟猜根因。
- 不把旧机场 SNI/WS Host、节点入口、转发默认目标当作可删除的孤儿。
- 不为「顺手」扩大用户要求范围。
- 不让子 Agent 或其他会话越权发布。
- 不把真实 IP、域名、后台前缀、令牌、密码写入公开仓库或技能正文。
