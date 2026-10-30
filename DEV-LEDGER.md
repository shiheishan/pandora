# Pandora 二次开发账本（接手者先读这个）

> 仓库：/root/projects/pandora（git）｜分支 dev/admin-reveal-link｜基线 d63fc66 = 官方 v2026.10.23
> 项目台账：/root/.hermes/opsbrain/projects/项目-Pandora面板.md｜运维 skill：pandora-panel-ops
> 角色约定：Claude Code/其他智能体唯一写代码；Hermes 监督并独立验收。进度只认真实源码变化+测试+复验。

## 目标（用户定）
1. 后台管理员能复制/查看订阅地址（管理员不能登录门户，现在后台拿不到链接）。
2. 管理员订阅自动包含**所有已配置并上线的节点**，不看套餐、不看节点池、不看用户组；普通用户仍按权限。后续新增管理员自动同样。
3. 管理员流量不管计费，沿用现有统计、无配额。

## 环境
- Go：`export GOTOOLCHAIN=go1.26.10`（系统是 1.24.4，首次会自动下载工具链到 GOPATH）；在 `panel/` 下 `go build ./...`、`go vet ./...`、`go test ./internal/module/...`
- 前端：`panel/frontend`，Node 22，`npm ci`；`npm run check`=lint+typecheck+vitest+build；嵌入 `make frontend-embed`
- 分层有 depguard 规则：node 模块**不能**引用 auth 模块；管理员标记必须经 subscription 侧带出
- 测试库：需要 PostgreSQL 18+Redis（make up 起 docker 开发基座，端口 5433/6380；注意本机 5432 是别人的库，别连）。纯单元测试不需要。
- 生产机：本机奥地利，二进制 /opt/pandora/bin/pandora，服务 pandora-serve/worker。**上线前备份二进制；失败回滚。**

## 已完成（提交 f69f526，go build/vet 通过）
- service/types.go：`ActionLinkRevealedByAdmin="subscription.link_revealed_by_admin"`、`AdminRevealResult`
- service/rotate.go：`AdminReveal(ctx, subID, reason)`——adminPrincipal 校验、原因 5–200 字、事务内 lockForAdmin、ActiveCredential→sealer.Open 解封→linkURL、**写审计（不含链接本身）**
- handler/delivery.go：`adminRevealLink`；handler/dto_delivery.go：`adminRevealResponse`；响应头 `Cache-Control: no-store`
- handler/handler.go：`Service` 接口加 `AdminReveal`；路由 `POST /v1/subscriptions/:id/reveal`（RequireAuth + RecentReauth）

## 已完成（2026-10-29，分支 dev/xboard-parity）
- A：AdminReveal 的处理层与 PG 集成测试、审计中文名（a9abfc20）。
- C：管理员订阅 = 全部在线节点，四处后端都做完并有测试：
  1. `subscription/repo/serving.go` 带管理员 ID 免「流量用尽移出」，`service/serving.go` 的 `ServingSubscription.Admin`，`NodeQuery.Admin`，`Pull` 填它（管理员名单经 `AdminDirectory` 端口取，auth 的 `AdminIDs` 实现，没有跨模块读表）；
  2. `node/service/roster.go`：`sub.Admin` 进每个池，不看套餐/池的用户组，不套用套餐限速；
  3. `node/service/node_source.go`：`q.Admin` 取全部池里满足 `DeliverableNodeCond` 的节点，缓存键 `adminDeliveryKey` 单独一份（`TestAdminDeliveryCacheDoesNotLeakPG` 做过变异验证）；
  4. `auth/service/admins.go`：`GrantAdmin`/`RevokeAdmin` 经 identity `NotifyRosterChanged` 推进名单纪元。
- B：后台用户详情订阅行「操作」菜单新增「复制订阅地址」（`RevealDialog`，原因 ≥ 5 字 + reauth，地址直接写剪贴板、不进 state；剪贴板被拒时回退成只读输入框）。mock 后端渲染截图看过菜单、对话框、原因过短报错、成功 toast、手动复制回退；`screens-admin-users.md` 的「保留规则 2」已写成受控例外。
- 节点复制：`POST /v1/nodes/:id/copy`（`node/service/nodes_copy.go`）+ 节点详情页头「复制节点」。原样复制协议配置（含密钥）、池、倍率、标签、流量上限，建一份不带服务器 / 地址 / 端口 / 中转 / ECH 的草稿，名字留空自动取「原名 副本 N」；PG 测试含逐字节比对协议配置、取名、审计来源，做过「复制成脱敏配置」的变异验证。渲染截图看过页头按钮、弹窗、超长报错、成功后落到新草稿并打开绑定弹窗。
- 订阅套餐「每月重置」流量（多月套餐每月清零，对应 XBoard 的按月重置）：套餐级设置 `plans.traffic_reset`（`cycle` 随计费周期 / `month` 每月重置，迁移 00070，建好后由触发器锁死，一次性套餐只能是 `cycle`）。按月重置的订阅套餐没有 cycle 流量行，主行是从开通日起算的 month 行，订阅仍按季 / 年价格档计费；month 行滚进新月时上限随套餐当前版本刷新并带动订阅切版本（别的套餐上独立的 day / month 窗口行为不变，`TestMonthRowOnCyclePlanDoesNotFollowVersionPG` 守着）。付费重置次数、送流量、门户下次重置时间、礼品卡落点计数都认 month 主行。后台新建弹窗「流量清零方式」二选一，详情只读展示，门户卡片 / 确认页 / 换套餐 / 重置价目按「每月」写。PG 测试做过三处变异验证；渲染截图看过后台列表、新建弹窗（两种方式）、新建后的详情、门户选购页。日历口径（每月 1 号）没做，起算日固定是开通日。
- 客户端下载链接：系统设置组 `downloads.apps`（按系统 + App 名 + https 下载页，最多 24 条，整份替换；只收 https、不带用户名密码，同系统同名只一条）；后台「内容与外观 › 主题与插槽」新增「客户端下载」卡；门户匿名接口 `GET v1/client-downloads` 读出时再过一遍规则丢坏行；门户「添加到 App」弹层里，名字对得上推荐 App 的那一行多一个「还没装？去下载」，不在推荐名单里的列进「其他 App」，给别的设备复制的说明里带下载地址。缺省空列表 = 没有下载入口。Go 单测做过三处变异验证（https 放宽、用户名密码、门户不过滤）；PG 往返、handler 测试、前端 / mock 测试都有；渲染截图看过后台卡（默认、逐字段报错、http 被拒、保存后）与门户弹层（这台设备、其他 App、给别人复制的说明）。版本号、按版本下载与自动检测更新没做（只给地址）。
- 对照 xbnode 补的三项（2026-10-30）：
  1. DNS-01 厂商从 16 家补到 21 家：Route 53、Azure DNS、Google Cloud DNS、华为云 DNS、Linode（`pdnd/certs/dnsproviders.go` 与面板 `cert_dns.go` 的清单由对齐门 `check_native_panel_parity.py` 比对）。lego 的 acme-dns 没做：xbnode 里它只是间接依赖，并没有对外开放。代价：pdnd 二进制 31.85 → 46.3 MB（+14.5 MB），启动内存约 22 → 30 MB。凭据总长上限从 2048 提到 8192 字节（Google 服务账号 JSON 有 2 KB 以上）。Azure 缺省补 `AZURE_AUTH_METHOD=env`（否则 lego 去走默认凭据链）；Azure、华为云在「构造 provider」时就要联网，所以它们的单测只测错误分类，不测构造。**没有任何一家的真实厂商 API 联调过**（没有账号），只验证了凭据校验、provider 构造（离线三家）与错误码。
  2. `h2` 传输（Xray 的 `network: h2`，sing-box 叫 `http`，mihomo 叫 `h2`），vless / vmess / trojan 可选，只在 TLS 或 REALITY 之上（面板拒绝不加密的 h2：三家客户端的 h2 出站都要求加密）；`path`、`host` 与 ws 同口径。实现在 `pdnd/kernel/h2_transport.go`（PUT 请求体 = 上行、响应体 = 下行，不分帧；HTTP/1.1 与错路径一律 404）。订阅：Clash `network: h2` + `h2-opts`（**trojan 跳过**：官方 mihomo v1.19.32 实测 trojan 出站不认 h2；Premium 只给 vmess）、sing-box `transport: {type: http, method: PUT}`、URI `type=h2`（v2rayN / v2rayNG 导出的写法）；Stash、Surge、Loon、Surfboard、Quantumult X 跳过。验证：mihomo v1.19.32 真连 vless+TLS、vless+REALITY、vmess+TLS 通过（改错服务端 path 则失败，反例确认测试有效）；订阅 E2E 里真 sing-box 连 vless+TLS、vless+REALITY、vmess+TLS、trojan+TLS 全通。**没有 Xray 对照**：Xray v1.260327.0 已删掉 http 传输（迁到 XHTTP stream-one）。REALITY + h2 允许（`realityNetworks`）。
  3. AnyTLS + REALITY：AnyTLS 多一个 `security` 选项（缺省 = 证书 TLS，`reality` = REALITY 免证书）。没照 vless / trojan 改成 0/1/2 三态，是为了不动存量节点里的布尔 `tls`。选 REALITY 后表单隐藏证书项、显示 REALITY 五项（可生成密钥对），校验拒绝同时填证书 / `tls=true`，不申请证书、不开 ECH。订阅：**只有 sing-box 给**（`tls.reality`）；Clash / Stash 跳过（官方 mihomo v1.19.32 的 anytls 出站不认 `reality-opts`，实测照常验证书、握手失败），URI / Surge / Loon / Surfboard 跳过（没有通行写法）。验证：sing-anytls 客户端经 Xray REALITY 客户端连原生 AnyTLS（TCP、UoT、错口令被拒；`interop` 标签，不进 race 套件）、订阅 E2E 里真 sing-box 连通。
- 上线记录（2026-10-30，仅香港 Bageyear <HK-NODE> 的节点端 `pandora-native`，面板与奥地利未动）：本机 `pdnd/release/build.sh` 出制品（版本 `2026.10.30-6a6952ff`，go1.26.10，amd64 SHA256 `301122d9…ac4f03`），目标机隔离验收（哈希、`--self-check`、`runtime-acceptance.sh` 全绿）后原子替换 `/usr/local/bin/pandora-native` 并重启，1 秒内就绪、8443 在监听、与面板会话建立、订阅仍含该节点。**回滚**：`cp -p /usr/local/bin/pandora-native.bak-20261030-6424be8b /usr/local/bin/pandora-native && systemctl restart pandora-native`（旧件 v2026.10.23，SHA256 `6424be8b…f4eb`）。本机编译的包 `buildSerial=0`，节点日志会写「本机不支持在线升级」，之后升级要手工替换。线上 unit 与仓库 `pandora-native.service` 只差指令顺序和三行注释，没有实质差异，这次没动。顺手修了 `build.sh` 读 go.mod 的 go 指令时管道吃 SIGPIPE（go.mod 变大后脚本以 141 退出）。
- 其余本分支做的（DNS-01、VLESS/VMess 普通 TLS、Surge/Quantumult X）见 `git log dev/xboard-parity`。

## 后续再看（用户 2026-10-29 定，暂不做）
- 插件体系的功能拓展（XBoard 有插件机制，Pandora 没有对应物）：先不管，备注后续来看。对比结论见工作区 `compare/GAP-ANALYSIS.md`。
- 不适配其他节点后端（UniProxy / XBoard-node / V2bX），不做 XBoard 数据导入；不做 Hysteria v1。

## 已核实、故意没做（2026-10-29，原因是节点端 pdnd 做不到，面板开放了只会下发连不上的节点）
- Shadowsocks 的 obfs / plugin：`pdnd/kernel/shadowsocks.go:134`、`shadowsocks2022.go:163` 明确拒绝 plugin 传输。
- VLESS Encryption（ML-KEM 后量子握手）：pdnd 没有实现（`mlkem` 只出现在 REALITY 分叉的 TLS 曲线名里）；自己写服务端握手又没有真客户端可验证。
- 多路复用（smux / yamux / h2mux）与 padding：pdnd 没有 sing-mux（`go.mod` 无依赖），只有 VLESS / VMess 的 Xray 式 mux.cool（`kernel/vless_mux.go`）与 AnyTLS 自带的多路复用（`padding_scheme` 已在面板暴露）。往 sing-box / Clash 客户端配置里写 multiplex 会让它们连不上 pdnd。
- brutal：hysteria2 的 `bandwidth_up / bandwidth_down`（内核 `up_mbps / down_mbps`）面板已有，就是 brutal 拥塞控制的上下行带宽。
- Hysteria2 端口跳跃（`hop_interval`）：pdnd 没有多端口监听；只能由运维在服务器上用 nftables / iptables 把一段 UDP 端口转到监听端口，面板只能在订阅里多写 `mport` 之类的字段。没有节点端配套，且没有真客户端验证，先不开；要做需要用户确认「仅渲染 + 运维自己配转发」这个口径。
- 支付渠道（支付宝当面付、Coinbase、Mgate）：没有商户账号，无法对真实网关验证回调签名与金额，资金链路上不上线未验证的代码。

## 已核实、还没做（需要先定方案或体量太大，按需要排期）
- 流量重置的日历口径（每月 1 号、每年 1 月 1 日清零）：每月重置已做（见上），但起算日固定是开通日，没有「按自然月 1 号」的选项；老套餐也不能把 `traffic_reset` 改成 month（要让已发的订阅换配额行，得单独做迁移方案）。
- 客户端下载的版本号与更新提示：下载链接已做（见上），但只给地址；按系统给版本号、提示用户有新版本需要先定产品口径（谁来维护版本号、是否做 App 内检测）。
- pdnd 的 WireGuard 出站、DNS 规则、geosite；多语言；一个节点进程接多个面板：都没动，体量大，需要单独立项。
- 与 xbnode 对比仍差的：sing-mux（见上）、WebSocket early data（`ed`）、入站 PROXY protocol、VLESS Encryption。这四项没有排期。

## 未完成（按顺序做，next_action 在最后）
> 下面 A、B、C 三节已做完（见上），只剩 D（构建上线）；D 需要用户授权，不能自行上线。
### A. 补齐已写部分的测试与编译
- `handler/delivery_test.go` 里的假 `deliverySvc` 没实现 `AdminReveal` → 测试编译会挂，先补
- 加测试：成功返回 URL 且 `no-store`；原因 <5 字被拒；非管理员/未重认证被拒；已吊销凭据→404；**审计里不含 token**
- `panel/frontend/src/admin/screens/security/logic.ts:198` 审计动作中文名表加 `['subscription.link_revealed_by_admin','后台查看订阅链接']`

### B. 前端（panel/frontend/src/admin/screens/users/）
- `detail.ts:64/99` SubActionKey 加 `'reveal'`，菜单项「复制订阅地址」（放在「换发订阅链接」之前；灰着的原因=无有效凭据）
- `dialogs.tsx` 仿 `RotateDialog` 新增 `RevealDialog`：POST `v1/subscriptions/{id}/reveal` body `{reason}`；成功后把 `url` 写剪贴板并 toast；**不要把 url 放进任何持久 state/日志**
- `tabs.tsx:30/146` RowAction 加 `'reveal'`；`tabs.tsx:130` 顶部提示文案改为「订阅地址默认仅用户本人可见；管理员可在「操作」里复制，会写审计」
- `model.test.ts:218`「保留规则 2：换发响应带令牌就判为不符约定」——**换发**响应仍不许带令牌，保留；新增 reveal 响应 schema 测试
- `.claude/rules/screens-admin-users.md:9` 的「保留规则 2」写成「例外：reveal 接口受控放开」

### C. 管理员订阅=全部在线节点（四处后端）
1. `subscription/repo/serving.go` 的 `ServingSubscriptions` SQL：LEFT JOIN `admins` 带出 `admin bool`；`subscription/service` 的 `ServingSubscription` 结构加 `Admin bool`；`NodeQuery`（service/nodes.go:15）加 `Admin bool`，Pull 路径（service/pull.go:164）按订阅主人是否在 admins 填它
2. `node/service/roster.go` `poolRosters`（约 76–160 行）：`sub.Admin` 为真时，把该订阅放进**所有** wanted 池的名单，跳过 planPools/poolAdmits；版本取不到（无套餐版本）时也要能进名单（管理员订阅可能没有普通套餐，注意 `versions[sub.PlanVersionID]` 的 ok 分支）
3. `node/service/node_source.go` `DeliverableNodes`：`q.Admin` 时取**所有池**的节点（需要列出所有池 ID 的 repo 方法，复用 `repo.DeliveryNodes` 的 SQL，条件仍是官方 `DeliverableNodeCond`），**缓存 key 必须带 admin 标记**（现在 key=deliveryKey(versionID, groupID)，否则管理员的全节点会被缓存给同版本普通用户——最易出错，必须专门测试）
4. `auth/service/admins.go` 的 `GrantAdmin`(110)/`RevokeAdmin`(138)：成功后触发节点名单纪元推进（参考 identity 的 `RosterNotifier.UsersChanged`，`node/service/roster.go:164`），否则新管理员订阅有节点却连不上、撤销后权限回收延迟。注意依赖方向（auth→通过 identity 的 notifier，不要直接引用 node）
- 测试：管理员名单含所有池、普通用户不变、缓存不串、GrantAdmin 后名单立即变化、RevokeAdmin 后立即回收、草稿/停用/离线节点不给（DeliverableNodeCond）
- 管理员订阅需要有一份有效订阅才有名单；如无套餐，可由人工开单赠送任意套餐（订阅存在即可）；后续可考虑「后台一键给管理员建订阅」

### D. 构建、上线、验收
- `make vet test`；前端 `npm run check`；`make frontend-embed` 后 `go build -o /tmp/pandora-dev ./cmd/pandora`
- 备份 `cp -a /opt/pandora/bin/pandora /opt/pandora/bin/pandora.v2026.10.23.orig`（记 SHA256），停 serve/worker→替换→启动→`/readyz` 200→官方 healthcheck 零告警；失败就换回 .orig
- 验收（真实）：后台点「复制订阅地址」拿到链接→curl 订阅 200→**sing-box 实连管理员订阅里的每个节点**；普通用户 pandora@gmail.com 订阅仍只有 1 个节点；审计页能看到 link_revealed_by_admin；Grant/Revoke 后节点名单即时变化
- 完成后更新 opsbrain 项目台账与本账本，`brain.py ledger-log`

## 已知事实（接手者别重复踩坑）
- 节点端 pdnd 只认面板下发的名单（proxy_uuid）；订阅里有节点≠能连，必须名单也含该订阅
- 管理员账号登录门户会被拒（auth/service/login.go IsAdmin），不要试图绕
- 注册冲突的红字「注册不可用或邀请码无效」=邮箱已存在，不是开关坏
- 浏览器自动化：后台输入框用 CDP Input.insertText；JS 直接设 value 无效；会话常掉成 about:blank 需重登
- 不要打印 protocol_settings/ECH 私钥；订阅令牌、Reality 私钥不入日志
- 本机 5432 是 Hindsight 记忆库，Pandora 库是 5440

## next_action
先做 A（补测试编译），再 C（后端四处，先写失败测试再改），再 B（前端），最后 D。每做完一段 `git commit`，在本文件「已完成」追加。
