# 节点多传输发布前核对（2026-11-11）

## 结论与边界

基线 `7635eab62`，隔离分支 `audit/transport-preflight-1111`。本轮仅本地源码审计、针对性门禁、构建和回环验收；没有登录线上、部署、升级节点、修改 nginx / CF / DNS，也没有提交或推送。

**实现已存在，但不等于当前线上覆盖已核实；不能据此直接全量推广。** 直接 gRPC / WS / HTTPS 与经 CDN 的 WS 必须分开验收。现有 nginx 渲染器没有 WS location，CDN 路径仍有部署前置工作。本报告不实施该变更。

## 1. 提交和共享工作区

原提交均不是当前 main 的祖先；对应改写提交均为祖先，源码已核对，不应重复 cherry-pick。

| 原提交 | main 内改写提交 |
|---|---|
| 6f3d3121b | fa60660a4 |
| 1eb481fea | eb010753d |
| 854b57c0d | 0bc8604e0 |
| 3608c0ecd | e9377af0f |
| 1b5202887 | 79bb9eff0 |
| e34973e92 | 5094985b4 |
| 33af4c2b8 | 0aabdde79 |
| 7a06925df | d06e482f6 |

主目录已有 `panel/go.mod`、`panel/go.sum` 修改及未跟踪根 `main.go`，本轮未触碰。旧 node-transport 工作区的两个 web index 有修改，本轮未触碰。隔离构建不依赖这些未提交内容。

历史记录冲突：main 顶部多传输账本写未部署，旧工作区 T9 与历史发布记录写已发布两台；后续 mux 记录对是否包含多传输的描述又与发布分支源码不一致。历史曾记录 gRPC 故障后约 4 秒切 WS、约 10 分钟回主通道，但它不是本轮现场证据。当前线上二进制摘要、每台 channels、实际 transport 在本节撰写时均未核实；**第 11 节已用线上只读实查消除这一冲突**。

## 2. 实现事实与兼容边界

- panel `internal/app/node_channel.go` 装配两个监听，共用 CA 与业务会话；`wire/` 负责业务、证书和统一鉴权，`grpc/`、`channel/` 负责传输。
- gRPC 缺省 9443，WS / HTTPS 共用缺省 9444；现场旧端口必须从配置确认。`grpc.node.public_host` 为空时两个节点监听都不启动。
- `channel_addr` 配置文件显式空串可关闭备用监听；环境变量空值不应当作可靠禁用方式。
- 默认优先序 grpc → websocket → https。同通道连续两次**未获得 Welcome** 的失败才轮换；已收到 Welcome 后断流清失败计数，不保证此类反复断流会切备用。
- Welcome 默认等待 15 秒；退避 1–30 秒全抖动。不能承诺所有故障固定几秒恢复。
- 备用会话默认每 10 分钟探主通道，探通后立即重建，不等自然断流；Probe 主要证明 TLS / gRPC Ready，不证明完整 Welcome 和业务。
- Welcome 下发策略并落盘为 transport.json，当前会话不因策略更新立即断开。回滚试验策略时同时检查该缓存，不只改服务器配置。
- 新节点端不配置 channels 时仍仅 gRPC；旧节点可继续使用原 gRPC。升级二进制不会自动为存量配置补 channels。
- 旧节点端严格解析 JSON。退回不支持 channels 的二进制时，要恢复配套旧配置，不能留下新键。
- `configured_transports` 只是候选通道种类，不含地址、不等于通道已实测；当前会话 `transport` 才证明实际承载通道。离线为空不能推导历史成功。
- 会话状态在单 serve 进程内；不支持用无黏性的多后端轮询代理部署 HTTPS 会话。

## 3. TLS、端口与 CF 路径前置条件

### 直连

- gRPC：面板终结 TLS，节点钉面板 CA、出示客户端证书。不可让普通 nginx / CF 终结 TLS 后冒充原客户端。
- `ws=host:9444`：外层 wss 用面板 CA 与客户端证书，WS 字节流内还有 TLS 1.3 mTLS；以内层身份统一鉴权。
- `https=host:9444`：外层 mTLS，必须直连；普通 CDN TLS 终结不能保留该客户端身份证据。
- 检查监听绑定、端口冲突、防火墙、证书权限、SAN、时间同步；不另建 CA、不重新接入覆盖现有身份。

节点配置示意（全部是占位值）：

```json
{"panel":{"address":"<grpc-host>:<grpc-port>","channels":"ws=<direct-host>:9444,https=<direct-host>:9444"}}
```

### 经 CF 的 WS（单独发布阶段，尚未就绪）

- CF 默认橙云不支持 9444。使用受支持的 443 → nginx → 9444 WS 路径，不把原 gRPC 域名切为普通橙云，不改既定通信域名为灰云。
- 节点配置 `wscdn=<cdn-host>:443`；省略端口会默认 9444，不能省略。ws 与 wscdn 同属 websocket，只可配置其中一个。
- 外层用公共根验证 CDN 证书，不出示节点证书；内层仍钉面板 CA 并出示节点证书。内层 SAN 必须包括所填 CDN 主机名；不能假定任意新域名自动在证书里。
- 通信域名已有证书额外 SAN 支持，但应核对实际证书与配置。现有 nginx 通信域名只允许 `/pdnd/` 下载，其他路径 404，不会自动支持通道。
- 后续独立变更需精确放行 WS session / enroll 路径，HTTP/1.1 Upgrade / Connection 正确转发、禁缓冲、足够长超时、上游 HTTPS 的 CA / SNI 验证。不得为省事打开官网或全部通道路径。
- CF WebSockets 开启；初始 Upgrade 可能被 WAF、限流或挑战挡住。仅对明确路径评估规则，不全站关闭安全检查。连接可能因平台维护/空闲关闭，必须验证重连。
- 服务端限流按 socket 对端取 IP，不信代理头；经反代时可能聚合为代理 IP，应在批准 CDN 发布前测接入/重连突发，不擅自改变真实 IP 信任边界。

源码路径：

```text
GET  /pandora/node/v1/ws/session
GET  /pandora/node/v1/ws/enroll
POST /pandora/node/v1/enroll
POST /pandora/node/v1/poll/open
POST /pandora/node/v1/poll/send
POST /pandora/node/v1/poll/recv
POST /pandora/node/v1/poll/close
```

Header `X-Pandora-Session`；帧类型 `application/x-pandora-frames`；WS 内层握手 10 秒，poll recv 25 秒，poll 闲置清理 60 秒。旧计划中的路径不能代替源码。

官方资料（本轮只读）：
- https://developers.cloudflare.com/fundamentals/reference/network-ports/
- https://developers.cloudflare.com/network/websockets/

## 4. 制品与依赖

Go 1.26.10，Linux CGO_ENABLED=0。panel、pdnd、nodeapi 是独立 module，通过本地 replace 共用 nodeapi。生产 pdnd 的依赖列表未命中 sing-box、xray-core、daeuniverse/outbound；此检查仅针对生产入口，不等于所有测试依赖扫描。

本轮审计制品（不是正式发布包）：

| 制品 | 字节数 | SHA-256 |
|---|---:|---|
| panel linux-amd64 | 80408470 | 9f0929eced9191531d7a4744f00a67b82b5da6d119e9dc882f73b0b96686cff8 |
| pdnd linux-amd64 | 32993406 | 88354d91f7c67ec963abf9675bf191ef39d42683ab67dab4b659715a8f523e1d |
| pdnd linux-arm64 | 30670974 | a1aefd77a3d500c43e4d630bd7c792f00f6c47a11962ca486583d2992663f1d1 |

file 确认 x86-64 / aarch64 且静态链接；arm64 仅交叉构建，未运行。panel 为普通构建，含调试信息；pdnd 已 strip。pdnd 版本 `transport-preflight-7635eab62`、serial=0、无签名，**不可用作生产在线升级**。

正式制品要走现有 build-release / 签名流程：两个架构一份 manifest，serial 高于目标节点当前 serial，摘要和签名逐字验证，复现构建与签过清单逐字一致。面板仅检查签名结构与制品摘要，信任根和验签在节点；不能以面板显示可升级代替节点验签。

面板先发必须保留原 pdnd-dist，不因整包构建顺手替换节点分发目标。正式发布还需 panel arm64（若部署目标需要）、前端嵌入产物和完整 release 归档核验；本轮未执行完整发包。

## 5. 本地门禁原始结果

原始逐项退出码保存在被忽略的 `ops-local/transport-preflight/`；两个外层脚本会继续收集结果，总退出 0 **不等于所有步骤成功**。

| 检查 | 退出码/结论 |
|---|---|
| nodeapi 全模块测试（含 framing、proto compat、vectors） | 0 |
| panel config/channel/wire/grpc/settings service 测试 | 0 |
| panel 上述通道/config vet、定向 lint | 各 0；lint 0 issues |
| panel linux-amd64 build | 0 |
| pdnd panel/acceptancepanel/nodesim 测试、vet、定向 lint | 各 0；lint 0 issues |
| pdnd 根包测试 | 0 |
| pdnd amd64/arm64 build、amd64 self-check | 各 0 |
| 安装器参数、配置渲染、Welcome 策略与通道事实测试 | 0 |
| refactorcheck | 0 |
| 生产依赖边界检查 | 0 |
| build-release 工具链 mock | 0；PASS |
| 首次 runtime-acceptance（Windows 挂载目录） | 1；`grpc: key.pem is not mode 0600` |

补跑文件名 `panel-pg.log` 容易误导：所用正则未命中 Transport PG 用例；策略测试用 kvStore/fakeTx，设置 DSN 也不使它变为真 PG。**本轮不声称真 PG 集成已通过。** 未跑全仓 lint、race、完整测试、迁移往返或浏览器；未改 UI，不需浏览器证明此项。

WSL 原生临时目录重跑 runtime 的最终结果另记在文末。

本地重跑（WSL，先设置 Go 1.26.10 PATH）：

```bash
GOTOOLCHAIN=go1.26.10 go test -count=1 ./...
```

上命令在 nodeapi module 运行；在 panel 运行本轮相关包：

```bash
GOTOOLCHAIN=go1.26.10 go test -count=1 ./internal/pkg/config ./internal/module/node/channel ./internal/module/node/wire ./internal/module/node/grpc ./internal/module/settings/service
```

在 pdnd 运行：

```bash
GOTOOLCHAIN=go1.26.10 go test -count=1 ./panel ./release/acceptancepanel ./release/nodesim .
```

真实二进制回环验收需要 Linux 原生文件系统上的空临时目录，以满足 key.pem 0600；不要放宽密钥权限检查：

```bash
GOTOOLCHAIN=go1.26.10 bash release/runtime-acceptance.sh <absolute-pdnd-binary> <new-linux-native-stage-dir>
```

## 6. 建议分阶段发布与停止条件（待另行授权执行）

### P0：发布冻结与只读现场盘点

主发布者确认部署锁、当前线上 panel/pdnd 摘要、版本、每实例架构/serial、已配置 channels、当前 transport、CA/SAN、当前配置与端口、实际数据库迁移号。解决历史记录冲突；新发布分支必须包含真实线上版本，禁止拿旧分支覆盖后续修复。

保存面板二进制/配置、节点分发目录/manifest/签名、金丝雀二进制/配置/身份/缓存的配套回滚点。身份私钥不进入普通报告。本轮多传输提交本身无新迁移，但从整份 main 发包可能含其他迁移；须单独列差异并验证，不能声称整包无迁移。

停止条件：基线不明、工作区混入别人改动、签名/serial/架构不符、缺可执行回滚点，任一成立就不发布。

### P1：仅面板

维持旧 gRPC 地址、端口、CA；启用直连备用监听前核对端口/防火墙。先发面板、不升级任何节点、不替换 pdnd-dist、不改全局 transport 顺序。

比较旧节点在线实例数、心跳、配置/名单回执、流量入账和应用日志（不是仅 journald）。本轮建议观察至少 15 分钟，与发布前同口径基线比较；旧节点异常掉线或连续两拍心跳缺失、出现新鉴权/证书错误、回执/流量异常就停止，不推广，恢复配套旧面板与配置。实际窗口由主发布者结合现场确认。

### P2：一台无用户流量测试节点

只升级一台，明确它不承载用户流量；保持相同身份。先仅 gRPC启动，真实客户端基线通过后，给这台补直连 channels。

分别演练 grpc → WS、grpc → HTTPS、备用 → grpc。HTTPS 场景让该测试实例只配置 HTTPS 备用后阻断它到 gRPC 的连接，或用实例隔离配置设 HTTPS 主用；**不能封共用 9444 来验证 HTTPS**。不得更改全局策略影响全部节点。

故障注入必须只作用这一台/目标端口，远端带自动撤销保险；用现成 safe-change、probe-node，不手写永久封禁。每次重启等 30 秒，测试用户必须属于节点权限组。

每场景记录：注入/撤销时刻、获得 Welcome 的当前 transport、故障恢复时间、实例不重复、配置/名单版本与 ack、认证客户端首字节/吞吐、流量 report/ack 与去重、应用错误。TCP/TLS/active 不能替代真实业务。无 Welcome 的切换建议以 120 秒为本轮验收上限，超限停止定位，不无限重试；恢复主通道按默认 10 分钟 Probe 周期加一次退避观察。

失败即撤销阻断并恢复该机原配置/二进制，验证回到原 gRPC 与业务基线；安全保险验收通过后立即 commit，防止到点误回滚。

### P3：一台生产金丝雀，再小批

仅在 P2 全部通过且另获真实流量变更授权后执行。一次一台，先取真实客户端改前数字，设自动回滚。先直连通道，CDN WS 不混入同批。观察至少 30 分钟与连续完整上报窗口；出现鉴权失败、重复实例/账单重复、配置名单不一致、真实客户端不可用或未达既定恢复上限即停止回滚。

金丝雀通过再按架构和网络分小批，不一次50台；每批分别保存版本、channels覆盖与实际接管证据。未经单独真机验收的架构不因交叉构建成功直接推广。

### P4：CDN WS 独立批次

只有精确 nginx location、外层公共TLS、上游验证、CF路径和证书SAN全部准备好后，在无流量测试实例配置 wscdn:443。独立验收 Upgrade、内层 mTLS、接入、心跳、配置/名单/流量、断线重连和回主通道，再请求金丝雀授权。当前不执行。

## 7. 回滚顺序与未验证清单

- 通道故障先撤故障注入，恢复该实例原 channels / 优先序缓存；不吊销身份、不新生成CA。
- 旧二进制不认新配置：恢复旧二进制和配套旧 config 后再启动，检查 transport.json 是否需要恢复。不要删除整个身份/缓存目录造成重新接入与离线能力丢失。
- panel 回滚保持旧 gRPC监听和 CA；若整包含其他迁移，按那批独立回滚方案，不盲目 migrate down。只追加业务数据不能用旧库全量覆盖。
- 回滚节点分发目录同时恢复旧 manifest、签名和制品，避免后台目标与下载摘要不一致。在线降级受 serial 抗回退约束，不假定可从后台直接降级；采用批准的本机备份恢复流程。
- 未验证：当前线上真实版本和覆盖、直连公网9444、CF WS路径、HTTPS单独真机演练、真实客户端业务、arm64运行、长时稳定性、真实PG集成、完整发布包/签名、线上回滚演练。

## 8. 回环复验结果

WSL 原生目录复验退出 0。原 Windows 挂载目录 key.pem 的 stat 为 777；不修改代码/权限校验，仅更换 Linux 原生临时目录后通过。

原始输出要点：

```json
{"status":"ok","modes":["grpc","websocket","https"],"cold_starts":2,"offline_cold_starts":1,"sigterm":"clean","port_released":true}
```

模拟面板观察：sessions=4、hellos=4、transports={grpc:2,https:1,websocket:1}、heartbeats=9（均有 metrics）、配置阶段含 SWITCHED / HEALTH_PASSED、users_acks_ok=1、missing_request_ids=0。traffic_reports=0、online_reports=0、renewals=0，因此不能据此声称流量入账、在线上报、续证或用户业务已验收。

回环模拟面板仅证明本地二进制控制链路，不代表真实生产面板、CF或真实用户代理链路。原始日志在本工作区 ops-local/transport-preflight/，复验 stage 在 WSL 临时目录；内含临时测试身份，不应复制进公开提交。

正式真机验收入口是资产库现成的 probe-node.sh（先读用法），选择该节点权限组内测试用户，记录改前/改后首字节、吞吐与退出码。故障注入按 node-change-protocol 用现有 safe-change.sh，指定一台测试实例与精确 gRPC 目标，自动撤销；报告刻意不提供可被误贴到生产的永久防火墙命令。每项必须有当前 transport、业务成功、配置/名单回执和流量对账四类证据。

## 9. 阻断项本地补验（第二轮，同日）

主管任务单要求逐条消掉第 7 节的未验证项。以下均在 WSL（Go 1.26.10、PostgreSQL 18.6 常驻 `127.0.0.1:55441`）本地完成；没有登录线上、没有改 nginx / CF / DNS、没有推送。原始日志在被忽略的 `ops-local/transport-preflight/`。

### 9.1 签名发布包：本地不能产出，只能演练流程

发布签名私钥只存在 GitHub environment `release-signing` 的 secret `PDND_SIGNING_KEY`，该环境需审批；节点内置公钥在 `pdnd/upgrade/keys/*.pub`。因此**生产可用的签名清单只能由推 `v*` 标签触发的 release workflow 产出**，本地拿不到也不应该拿私钥。推标签属于须用户明说的动作，本轮未做。

流程（`.github/workflows/release.yml` + `panel/deploy/build-release.sh`）：

1. 标签推送，进入需审批的 `release-signing` 环境。
2. `PANDORA_PDND_ONLY=1` 只构建两架构节点端与 `pdnd-manifest.json`；serial 取发版提交的提交时间，同值经 `-X main.buildSerial` 编进 pdnd。
3. `signmanifest -key … -in 清单 -out 清单.sig` 签名，随即用内置公钥 `-verify` 核一遍。
4. 构建全量包的 job 经 `PDND_SIGNATURE_DIR` 取回清单与签名，重建节点端，清单必须逐字节相同才把 `.sig` 放进包；节点端验签、serial 抗回退。

本地演练（`signdrill.sh`，对 `7635eab62` 的 `git archive` 副本，一次性测试密钥，公钥只加进副本的密钥环，私钥用后已删）：

| 项 | 结果 |
|---|---|
| serial | `1794377997`（该提交的提交时间，非 0） |
| 构建 A → 签名 → `-verify` | 全部 exit 0，“签名有效（内置公钥 2 把）” |
| 带 `PDND_SIGNATURE_DIR` 重建 B | exit 0；amd64、arm64 与 A **字节一致**，清单一致 |
| 篡改清单 serial 后验签 | exit 1，`signature_invalid` |
| 仅用生产密钥环验测试签名 | exit 1，`未知的签名 key_id` |
| serial=0 且带签名目录 | exit 1，“serial 为 0 的清单签了也没有节点会接受” |

演练制品含测试公钥、版本号 `drill-7635eab62`，**不可发布**，也没有保留在仓库。结论：构建可复现、签名与验签链路在本地可用；真实签名与生产密钥环的匹配只有 CI 的验签步骤能证明。

### 9.2 真 PG

`PANDORA_TEST_DATABASE_URL` 指向本机 PG 18.6，`go test -count=1 -p 1 -v ./internal/module/node/... ./internal/module/settings/...`：exit 0，**1686 个 `--- PASS`、0 FAIL、1 SKIP**。SKIP 是 `TestPolicyExpansionRealDataset`（需 `IPINTEL_REAL_FILE`，与传输无关）。node 的 repo、service、grpc、channel、wire、handler 与 settings 各包均 ok，`-p 1` 避免共库并发。本节取代第 5 节关于“未覆盖真 PG”的说明；未跑迁移往返、全仓测试与 race。

### 9.3 arm64

用第 4 节同一份 arm64 二进制（sha256 `a1aefd77…f1d1`），在 WSL 经 qemu-user binfmt 跑 `runtime-acceptance.sh`：exit 0，输出与 amd64 一致（grpc、websocket、https 各过，冷启动 2、离线冷启动 1、SIGTERM 干净、端口释放）。**这是用户态模拟，不是真 arm64 硬件**：能证明二进制能起、协议与通道路径正确，不能证明真机性能、系统调用差异和长时稳定性。真 arm64 节点仍须在 P2 金丝雀里单独验。

### 9.4 CDN WS 路径与 HTTPS 路径

CDN WS（`cdndrill.sh`）：用本机 nginx 1.24 在 443 终结测试根签发的“公共证书”，代替 Cloudflare 边缘与源站反代，反代到模拟面板 channel；节点配置 `wscdn=cdn-drill.test:443`（虚构域名，仅本机 hosts 临时解析，已还原），面板内层证书 SAN 为同一主机名。nginx 只放行两条 WS 路径，其余 404：

```nginx
location = /pandora/node/v1/ws/session { include ws.inc; }
location = /pandora/node/v1/ws/enroll  { include ws.inc; }
location / { return 404; }
# ws.inc
proxy_pass https://<channel-upstream>;
proxy_http_version 1.1;
proxy_set_header Upgrade $http_upgrade;
proxy_set_header Connection $connection_upgrade;   # map: upgrade / close
proxy_set_header Host $host;
proxy_buffering off; proxy_request_buffering off;
proxy_read_timeout 3600s; proxy_send_timeout 3600s;
proxy_ssl_server_name on; proxy_ssl_name <cdn-host>;
proxy_ssl_trusted_certificate <panel-ca.pem>; proxy_ssl_verify on; proxy_ssl_verify_depth 2;
```

| 场景 | 结果 |
|---|---|
| `nginx -t` | 通过 |
| POST `/poll/open`、POST `/enroll`、`/` | 均 404（HTTPS 长轮询经边缘不可用，符合“必须直连”） |
| `/ws/session` 不带 Upgrade | 426 |
| 节点不信测试根（外层证书不受信） | 未接入，日志为 WebSocket 升级握手失败 |
| 节点信任测试根，`wscdn` 经 nginx | **接入**：transports `{websocket:1}`、grpc 未增、心跳带 metrics、`bad_client_certs=0`、`missing_request_ids=0` |
| 杀 nginx 3 秒后拉起 | 节点**自动重连**：sessions 1→2、hellos 1→2、transports `{websocket:2}` |

HTTPS 单独路径：第 8 节的 `runtime-acceptance` 已用真实二进制在 gRPC 地址指向无人监听端口、仅配置 `https=` 的条件下接入（transports `https:1`，grpc 数不变）。这是回环，不是跨机网络。

**仍未验证、本地做不到的：** 真实 Cloudflare 边缘（WebSockets 开关、WAF/限流对 Upgrade 的拦截、平台断连、橙云下的真实证书链）、公网 9444 与防火墙、跨机 HTTPS 长轮询、真实客户端业务与流量对账、真 arm64 硬件、当前线上版本与回滚点。上述全部须在 P2/P4 授权后用测试机或无流量节点验。nginx 片段是演练配置，不是可直接上线的 vhost：生产还需通信域名证书的 SAN 核对、CF 规则、`limit_req` 与真实 IP 信任边界评估。

## 10. 本地虚拟网络 + 整机 arm64（第三轮，同日）

主管转述用户决定：不新开机、不花钱、不碰远端，直接在本地虚拟环境验证。**做法：WSL 内 network namespace + veth + 独立 netns 里的网桥**（`<panel-ns>`、`<node-ns>`、`<switch-ns>` 三个 netns，私网段仅用于测试），再用 `qemu-system-aarch64`（TCG 整机模拟，非 qemu-user）起官方 Ubuntu 24.04 arm64 云镜像作为第二个“节点主机”。**这不等于真公网，也不等于真 arm64 硬件。** 原始日志在被忽略的 `ops-local/transport-preflight/`（`netdrill2.log`、`vmdrill.log`、`vmdrill-console.log`、`vmdrill-state.json`）。

### 10.1 拓扑与防火墙

面板 netns 默认 `INPUT DROP`，只放行回环、已建立连接和 tcp 9444；9443 仅在 enroll 时临时放行、完成后撤掉。演练开始前探测：9444 穿过防火墙（尚无监听，所以收到连接被拒而非超时），9443 与 8000 超时；接入后 9443 再次超时。节点与面板在不同 netns，经 veth 与网桥跨主机通信，不走回环。

### 10.2 netns 结果（amd64 节点）

| 场景 | 结果 |
|---|---|
| 9443 黑洞，仅配 ws | 41.4s 内出现含 metrics 的心跳，transport=websocket |
| 9443 黑洞，仅配 https（跨机长轮询） | 41.8s，transport=https |
| 默认顺序 ws+https | 41.4s，落到 websocket |
| netem 两端各 40ms±10ms、丢包 3%（RTT≈80ms）+ ws | 41.6s，websocket |
| 同 netem + https | 45.0s，https |
| ws 在线后放开 9443 | **600s 回到 gRPC**（与默认 10 分钟 Probe 一致） |
| 9444 也关闭 | 20s 内新增会话 0；放开后 20.6s 恢复 |

全部 `bad_client_certs=0`、`missing_request_ids=0`，均在本报告 120s 上限内。约 40s 是先在被黑洞的 gRPC 上等待（Welcome 默认 15s、同通道两次失败才轮换）的结果，**不是 4 秒级切换**，历史记录的“约 4 秒”不应再引用。netem 有生效证据：TCP 建连 RTT 74–88ms，一次 SYN 重传 1101ms，`tc -s` 记 1 个丢包。

### 10.3 qemu 整机 arm64

镜像为官方 Ubuntu 24.04 arm64 cloud image，放在独立目录并校验 SHA256 通过（`SHA256SUMS` 中该镜像项 OK）。guest 2G 内存、2 vCPU、cortex-a72，内核 `6.8.0-147-generic`，`uname -m=aarch64`。guest 经 cloud-init 从面板 netns 的临时 HTTP 取回 arm64 pdnd，`sha256sum` 为 `a1aefd77…f1d1`，与第 4 节制品一致，`file` 为 ARM aarch64 静态链接。

结果：**enroll rc=0（跨机经 9443）；ws 阶段 150s、https 阶段 150s 各自接入**。面板侧 `enrolls=1`、`sessions=2`、`hellos=2`、`heartbeats_with_metrics=194`、`transports={websocket:1, https:1}`、`bad_client_certs=0`、`missing_request_ids=0`。9443 在 enroll 后已被撤，所以这两阶段只能经 9444 承载。过程中第一次启动失败：qemu 找不到网卡选项 ROM，给网卡加 `romfile=` 后重跑（VM 当时未启动，不是产品问题）。

### 10.4 风险消除情况

| 项 | 状态 |
|---|---|
| 跨主机网络路径上的 WS / HTTPS 长轮询、仅 9444 放行 | 已在虚拟网络验证 |
| 丢包与延迟下的接入 | 已验证（3% 丢包、RTT≈80ms） |
| 回主通道与 9444 关停/恢复 | 已验证 |
| arm64 完整 Linux 内核上的二进制、enroll 与两种备用通道 | 已在整机模拟中验证 |
| 真公网路径（运营商、NAT、MTU、真实丢包） | **仍未验证** |
| 真 arm64 硬件的性能、长时稳定性 | **仍未验证**（TCG 慢，不能作性能结论） |
| 真实 Cloudflare 边缘 | **仍未验证**（见 9.4） |
| 真实签名发布包 | **仍未验证**，须 CI + 用户授权标签 |
| 真实客户端业务与流量对账 | **仍未验证**（演练里 traffic_reports 等为 0） |
| 当前线上版本、覆盖与回滚点 | **仍未核实** |

### 10.5 清理证据

演练脚本退出时自动删除三个 netns（iptables 规则随 netns 消失）、结束 qemu、面板、临时 HTTP。事后检查：`ip netns list` 为空；无 qemu、acceptancepanel、http.server、pdnd 进程；`/tmp` 下无 vmdrill、netdrill、签名与 CDN 演练目录；根命名空间无 9444 规则。临时证书、测试 token、身份与 qcow2 overlay 均在已删的临时目录。保留项：WSL 里已安装的 qemu-system-arm、qemu-utils、qemu-efi-aarch64、cloud-image-utils、socat（本机持久改动），以及独立目录里已校验的官方镜像（约 590MB），可随时删除。

## 11. 线上现状只读盘点（第四轮，同日 11-11 约 10:30–10:45 面板机时间）

按主管指示只读：面板库用只读事务查询，节点机经 Komari 跑只读命令（`systemctl show`、`journalctl`、`grep`、`sha256sum`、`ls`），没有重启、没有改配置、没有升级。原始输出在被忽略的 `ops-local/transport-preflight/inventory/`（含真实地址，不入库）。下文用别名：`<panel>` 为面板机，`<N-solo>` 为一台香港独立机，`<N-panel>` 为面板机自带的节点。

### 11.1 面板

| 项 | 实查结果 |
|---|---|
| 面板二进制 | 部署目录 `deploy-eb49c742`，sha256 前缀 `6d477fd2edbc`，今天 10:03 部署、10:04 重启；上一版 `deploy-79e2a9e5`（07:15，前缀 `9c3ef47ee8f3`）仍在，可作回滚点。不是本报告基点 `7635eab62`（日志已有 `request_end` 字段，属更新的代码） |
| 备用通道监听 | `*:9444` 由面板进程监听；日志“节点 WebSocket / HTTPS 通道已监听”在 11-09 的日志文件里已出现，之后每次重启都有，不是今天才开 |
| gRPC | `:17443`；配置只设了 `grpc.node.public_host`，未覆盖 `channel_addr`，即缺省 9444 |
| 节点分发目录 | `pdnd-dist` 为 `2026.11.11-29ca5a42`（serial 1794365797，amd64 摘要前缀 `1e13547f980e`，arm64 `75fa4cf6…`）；`pdnd-dist.bak-*` 保留 11 份，最近一份 `bak-20261111`（11-10 09:46，对应 `1b84d0e1` 那批） |
| 面板侧连接快照 | 已建立连接：17443 共 61 条，9444 共 0 条（盘点第一次快照时 9444 有 1 条，来自 `<N-solo>`，见 11.3） |
| 过期记录 | `release.env` 仍写 `2026.10.30-722a8980` 的摘要，与当前面板不符，不能当现状 |

### 11.2 节点：版本、channels、实际通道

面板登记 50 台可用节点（另有 3 台已退役），心跳均在 30 秒内。现场核对 46 台，其余 4 台只有面板心跳里的版本（2 台 AWS 机不在 Komari，2 台名称对不上，未现场看配置）。

| 版本 | 台数（面板心跳） | 现场核对 |
|---|---:|---|
| `2026.11.10-1b84d0e1` amd64（sha 前缀 `cc93e83381ca`） | 40 | 其中 36 台已看 |
| `2026.11.10-1b84d0e1` arm64（前缀 `ef9746fb4bbc`） | 1 | 已看 |
| `2026.11.11-29ca5a42` amd64（前缀 `1e13547f980e`，与分发目录一致） | 9 | 9 台已看 |

- 现场核对的 46 台：**全部 `panel.channels = ws=<host>:9444,https=<host>:9444`**，服务 active，摘要前缀与面板登记一致，最近一次建立会话的 transport 全是 `grpc`。
- 两个版本的源码树都含 `pdnd/panel/transport_ws.go`，`1b84d0e1` 是本报告基点的祖先，`29ca5a42` 是它的后代但不是基点的祖先。因此**两版都带多传输，且都已配了备用通道**。
- 近 7 天（受各机日志保留期限制）建立会话统计：44 台只有 gRPC；仅 `<N-solo>`（ws 2、https 5、gRPC 10、换通道 10 次）与 `<N-panel>`（ws 1、gRPC 27、换通道 1 次）出现过备用通道。**即线上已有 WebSocket 与 HTTPS 真实走通的记录**，但样本只有这两台。
- `<N-solo>` 的切换原因：它自己的网络不稳，本机 DNS 解析器报 `network is unreachable`，三条通道同时失败；网络恢复后经 HTTPS 接上，又在优先通道恢复后立即换回 gRPC。当日有 7 次“换回”。这说明状态机在真实网络里按设计工作，但**不能说明备用通道在 gRPC 被单独封锁时的表现**，因为那次三条通道同时不可用。
- 面板侧反推只能给出快照：61 条 gRPC 会话中能与登记 IP 对上 47 条，其余 14 条的出口地址与登记不同；因此“实际 transport”以节点日志为准，面板侧连接只作旁证。

### 11.3 历史记录哪些说错了

| 记录 | 实际 |
|---|---|
| main 顶部账本“多传输未部署” | **错（过期）**：面板自 11-09 已监听 9444，46/46 台已核对节点配了 channels 且带多传输代码 |
| 旧工作区 T9“已发两台” | **过期**：现为 50 台全部心跳在线，且至少 46 台已核对带 channels（已推广，不止两台） |
| “后续 mux 记录是否含多传输与发布分支源码不一致” | 源码已核实：`1b84d0e1`、`29ca5a42` 都含 `transport_ws.go`；`29ca5a42` 是 mux 修复，不是分支分叉 |
| “gRPC 故障后约 4 秒切 WS” | 现场同一条状态机日志是“连续两次建流失败才换”，本轮 netns 演练 40s 内出现心跳；**不是 4 秒** |
| 本报告第 6 节 P1“先发面板、不升级节点” | **已不适用**：面板与节点都已在线上，没有“全新开始”的前提；改为“确认现状、补验真机与 CDN” |

### 11.4 回滚点

- 面板二进制：`deploy-79e2a9e5`（上一版）。
- 节点分发：`pdnd-dist.bak-20261111` 等；节点机上抽查的一台在 `/usr/local/bin` 有 `pandora-native.prev`（但该台 prev 与 current 大小相同，不能当真正的旧版，未验证其摘要）。
- 节点身份与缓存在 `/var/lib/pandora-native`（`identity/`、`upgrade/` 等），回滚不删除。

### 11.5 仍未验证

4 台节点（2 台 AWS、2 台名称对不上）的现场配置；备用通道在“仅 gRPC 被封”场景下的真实表现；经 CDN 的路径；真实客户端业务与流量对账；其余 44 台从未走过备用通道，所以它们的 WS/HTTPS 在各自网络下是否可达**没有证据**（9444 在 `<panel>` 上是公网可达，已被两台真实节点走通）。

## 12. 单点演练：只封 gRPC（方案与结果）

状态：用户授权、主管批准后已于 11-11 执行一次（结果见 12.7），方案如下。 目标：证明在线上真实网络里，节点到面板 gRPC 端口被单独封锁时，能自己切到 WS/HTTPS，并在解封后回到 gRPC。这是 11.5 里“仅 gRPC 被封”场景唯一缺的证据。(a) 签名包、(c) CDN 不在本方案内。

### 12.1 选机

- 优先：当前**无用户流量**的一台（面板里在线用户数为 0、近期无流量上报），已看过配置且 `panel.channels` 含 ws 与 https，版本为 `29ca5a42` 或 `1b84d0e1`，amd64。
- 没有零流量机时：选用户数最少的一台，并在授权时让用户点名；不选 `<N-panel>`（面板机自带，网络同机，不代表真实公网），也不选 `<N-solo>`（网络本身不稳，会混淆结论）。
- 选定前核对：节点权限组里有测试用户（probe-node 要用）；该机服务 active、心跳 30 秒内；Komari 能下发命令（回滚通路）。
- 具体机器、地址写在 `ops-local/`，不入库。

### 12.2 封锁方式（只封出站到面板 17443）

- 只在节点机 `OUTPUT` 链加一条规则：目标为面板地址、tcp 目的端口 17443，动作 `DROP`（模拟黑洞，同第 10 节）；带 comment 便于识别。**不放行 ESTABLISHED**，使已建立的 gRPC 连接也停摆，由 keepalive 判死。不碰 9444、SSH、Komari 与其他任何端口。
- **先挂撤销，再加规则**：在同一条命令里先 `setsid -f sh -c 'sleep 900; iptables -D …'`（或 `systemd-run --on-active=900`）安排自动删除，再插入规则；撤销命令按 comment 精确匹配，只删这一条。保险时间 15 分钟，长于“封锁观察 + 解封”之外的余量；需要延长时人工重设。
- 先确认该机用 iptables-legacy 还是 nft，规则与撤销用同一套；改前记 `iptables -S OUTPUT` 作基线，撤销后对比一致。
- 经 `kx.sh` 执行，命令从标准输入读；按 node-change-protocol 走 `safe-change.sh` 的备份/回滚口径，验收通过后立刻 commit，防保险误回滚。
- 不重启节点服务、不改节点配置、不动面板。已建立连接如 3 分钟内未被判死，**不自行重启服务**，先停下汇报（重启会断用户代理连接，需另行授权）。

### 12.3 步骤

1. 基线（封前）：`probe-node` 取首字节/吞吐；记节点日志最近 `transport=`、面板里该实例心跳、实例数、配置/名单版本与 ack、近 10 分钟流量上报；记 `iptables -S`。
2. 说清影响面再动手：只影响这一台到面板的 gRPC；用户代理流量不经该通道；最坏情况是该台 15 分钟内与面板失联，保险自动解封。
3. 加规则（带自动撤销），开始计时 T0。
4. 观察至 T0+10 分钟：记录判死时刻、切换到哪条通道、拿到 Welcome 的时刻、之后心跳与回执。
5. 业务验收：封锁中跑 `probe-node`（真实客户端），对比基线；等 30 秒后再测，不拿刚切换的 10–25 秒当结论。
6. 解封（人工提前撤销，不等保险）：按 comment 删规则，对比 `iptables -S` 与基线一致。
7. 观察回主通道：按默认 10 分钟 Probe 周期加一次退避，最多再等约 12 分钟，要看到“优先通道已恢复，立刻换回”和 `transport=grpc`。
8. 收尾：再跑一次 `probe-node`；确认自动撤销进程已清理；写账本交发布会话统一记录。

### 12.4 观察指标与通过标准

| 指标 | 通过标准 |
|---|---|
| 封锁到拿到备用通道 Welcome | ≤120 秒（第 6 节上限；含 keepalive 判死时间，本项为首次实测，记录实际值） |
| 备用通道上的心跳（带 metrics） | 持续到解封，面板侧该实例 `last_heartbeat_at` 不超过 2 个心跳周期 |
| 实例不重复 | 面板 `server_instances` 该机仍为 1 个，无重复登记 |
| 配置/名单 | 版本与封前一致，回执（ack）正常，无新错误 |
| 真实客户端 | `probe-node` 与基线同量级，无失败 |
| 流量上报 | 封锁期间上报继续，无重复入账（与封前口径对账） |
| 认证与证书 | 面板应用日志无新增证书/鉴权错误（看 `/var/log/pandora/*.log`，不看 journald 计数） |
| 解封后回主通道 | 约 10–12 分钟内 `transport=grpc` |
| 清理 | 规则已删，`iptables -S` 与基线一致，无遗留撤销进程 |

### 12.5 立即停止并解封的条件

任一成立就立刻按 comment 删规则（不等保险），并汇报：

- 备用通道 120 秒内仍未拿到 Welcome。
- 该实例在面板上心跳缺失超过 2 个周期（封锁中）或解封后 1 分钟内未恢复。
- 面板出现重复实例、证书/鉴权错误、配置或名单回执异常。
- `probe-node` 真实客户端失败或明显劣于基线。
- 用户侧有异常反馈，或该机用户数/流量在封锁期间异常变化。
- Komari 失联该机（此时依赖保险自动撤销；到点未恢复即报告并请用户介入）。
- 规则或撤销命令的实际效果与预期不符（例如误伤其他端口、撤销未生效）。
- 超出 15 分钟保险窗口仍未完成：不续命，先解封，复盘后另排。

### 12.6 本方案不覆盖

CDN 路径、签名包与升级、多台并发、`https` 单独被封（可在同一台之后另排一次：封 gRPC 且不配 ws，仅留 https，需另行授权）、封 9444 的反向场景（第 10 节本地已测）。

### 12.7 执行结果（11-11，UTC）

机器：`<N-test>`（面板里 0 个节点、24 小时零流量，在 Komari 内，不在发布升级队列）。**用户侧未验证，原因：无节点，`probe-node` 无可测对象。** 只动了这一台出站防火墙的一条规则；面板、其他节点、nginx、DNS 未动，未升级，未重启服务。

| 时刻 | 事件 |
|---|---|
| 09:56:32 | T0：先挂 900 秒撤销（记 PID），再加 `DROP` 去面板 17443 的出站 |
| 09:56:53 | 旧 gRPC 连接判死（约 21 秒；该机 `tcp_retries2=5`，与推测一致） |
| 09:57:09 | 日志“通道连续建流失败，换下一条”grpc→websocket（failures=2） |
| 09:57:13 | websocket 会话建立（**T0 后约 41 秒**，与第 10 节本地演练 40 秒吻合） |
| 10:05 | 面板侧：实例仍为 1、心跳持续，面板日志无该实例新增 error/warn |
| 10:07:13 | （参考）按 10 分钟周期应探测一次，此时规则还在，探测失败 |
| 10:07:21 | 手动撤销：规则删除，撤销进程按 PID 杀掉，`iptables -S` 全文与基线一致（封锁约 10 分 49 秒） |
| 10:15:20 | 面板要求重连（非本演练动作），2 秒后仍在 websocket 重建 |
| 10:25:24 | “优先通道已恢复，立刻换回”，10:25:25 gRPC 会话建立（撤销后约 18 分钟） |
| 10:25:51 | 收尾核对：无遗留规则、PID 文件与相关进程，已回 gRPC，实例仍为 1 |

结论：①gRPC 被单独封锁时，节点约 41 秒内自行切到 websocket，控制链路（心跳、实例不重复）持续；②解封后回主通道取决于 10 分钟探测周期，这次因探测恰好早于撤销 8 秒而推迟，实际约 18 分钟，最坏接近 20 分钟，不是立刻；③本次不能证明：用户代理流量、https 单独、其他形态的封锁。

执行中的差错：第一次加规则的 Komari 任务因撤销进程占着输出管道，一直取不回结果（规则实际已生效，改用面板库与节点日志核对）。同类操作应让后台撤销进程重定向输出（`>/dev/null 2>&1 </dev/null`）。
