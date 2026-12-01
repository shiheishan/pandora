---
paths:
  - "pdnd/node/**"
  - "pdnd/panel/**"
  - "pdnd/release/acceptancepanel/**"
  - "pdnd/main.go"
  - "pdnd/panels.go"
  - "pdnd/tenants.go"
  - "pdnd/addpanel.go"
  - "pdnd/buildinfo.go"
  - "pdnd/core/scoped.go"
  - "pdnd/release/pandora-native*.service"
  - "panel/internal/module/node/service/pdnd_install.sh.tmpl"
  - "proto/pandora/node/**"
---

# 节点端与面板的闭环（pdnd/node、pdnd/panel）

> 证书申请在 `pdnd-node-certs.md`、在线升级在 `pdnd-node-upgrade.md`、防御层上报与开关与安装器在 `pdnd-node-defense.md`，各按路径单独加载。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 三条通道互备 → `pdnd-node-panel-transport.md`（`pdnd/panel/transport*`、`session.go`、`enroll_channel*`）
> - 接入与身份 → `pdnd-node-panel-enroll.md`（`pdnd/panel/enroll*`、`identity*`）
> - 多面板 → `pdnd-node-panel-multi.md`（`pdnd/panels.go`、`tenants.go`、`addpanel.go`、`core/scoped*`）
> - 心跳与运行状态 → `pdnd-node-panel-status.md`（`pdnd/node/status*`、`reality_probe*`、`report*`、`pdnd/panel/status*`）
> - 节点配置文档里节点端读取的键（面板组装文档、内核改读的键都要对这张表）→ `pdnd-node-config-keys.md`（`pdnd/node/config_*`、`server_config*`、`proto/pandora/node/**`、面板 `kernel_config*`）

通道搬的是一条双向会话流（`proto/pandora/node/v1/node.proto`，设计见 `docs/architecture.md` 第 11 节）：
`EnrollmentService.Enroll` 一次性接入换客户端证书，`ControlService.Session` 是 mTLS 长连接会话。
一台服务器一个身份、一条会话，名下多个节点（入站）在同一条流里。
一个节点进程可以同时接多个面板（多机场共用一台机器）：每个面板各有一个身份、一条会话，见下「多面板」。
2026-11-09 起同一条会话可以走三种传输互备（gRPC、WebSocket、HTTPS 长轮询），见下「三条通道互备」。

主、额外面板共用 `sessionFeatures`，均声明 `panel.FeatureHy2Hop`（`hy2_hop`）；`upgrade_v1` 仍只由有升级器的主面板声明。`hy2_hop_hello_test.go` 用真 mTLS / gRPC 收取两类会话的 protobuf Hello。

## 分层

- `panel/` 只管协议与线格式，不做编排：接入（`enroll.go`）、身份目录（`identity.go`）、会话（`session.go`）。
  会话收到的配置、名单、流量回执经 `Events()` 交给编排层；编排层要发的心跳、流量、在线、回执经 `Send*` 交回来。
- `node/` 是编排，只认 `core.Core` 抽象，发布物里背后只有 NativeCore（`kernel.NativeCore`），测试里换成 fake。
  NativeCore 要提供的能力（整代装入站 `ApplyInbound` / `ApplyInboundWithUsers`、就绪探测 `InboundReady`、入站归属 `SetInboundOwner`）都是 `core.Core` 接口本身的方法，编排层不做可选接口断言；fake 实现完整接口（`node/fixture_test.go` 的 `fakeKernel`）。
- `release/acceptancepanel` 按面板契约独立实现 CA 指纹、证书签发与会话规则，刻意不 import `pdnd/panel`：
  夹具借用被测代码，两边一起错时验收照样变绿。只有它的 `main_test.go` 可以用 `pdnd/panel` 对打。

## 会话

- 第一条发 Hello（agent_version、二进制摘要、features、HostInfo、各节点已应用的配置摘要与名单版本），第一条收必须是 Welcome
  （Welcome 之前收到 Tombstone 也认）；Welcome 之前 `Send*` 一律返回 false。
- 每条流带 metadata `x-request-id`（新 UUID；帧通道放 HTTP 头 `X-Request-ID`）。发送队列有界，满了就断流重连，不阻塞主循环。
- 断线全抖动退避 1s–30s，拿到过 Welcome 的流结束后复位。`Command.reconnect` 按 in_ms + [0, jitter_ms) 重连；
  Tombstone（或建流被拒并带重新接入 trailer）后 `Run` 返回 `ErrTombstoned`、不再重连；`Server.stopAllForTombstone` 立刻停掉全部入站并删掉落盘缓存，重启也不靠缓存恢复（用户 10-13 定）。
- UsersFull 分块在 `panel/` 里收齐（`usersAssembler`），不全就回 `UsersAck{ok:false, reason:incomplete_chunks}`。

## 编排不变式

- `node.Server` 是单 goroutine 主循环：会话事件、上报、心跳、内务（1 秒）节拍在同一个 select 里串行处理，节点状态不加锁。
  唯一例外是给 Hello 用的已应用版本快照（`Applied()`），改了 appliedSHA / started / userVersion 之后经 `publishApplied` 刷新。
- ServerConfig 是全量：按列表顺序装（同机端口先到先得，赢家固定），不在列表的节点停掉（先收最后一轮流量）。
  冷启动按缓存里记的顺序装。
- 配置版本身份只认 `content_sha256`（config_json 原字节的摘要）。坏版本台账每节点一个槽：旧配置在服务时按 1、2、4、5 分钟退避重试，
  节点已停时每分钟重试；面板重发同一个坏版本不重装，只补报 failed。
- 配置回执 switched / health_passed / failed 按「摘要 + 阶段」每条流各报一次（`n.acked` 每次 Welcome 复位），丢在断开的流上的由
  Hello 对齐兜底。health_passed 要切换后稳定 5 秒且内核 `InboundReady`。
- 用户镜像：`n.known` 与 `n.userVersion` 说的是同一件事「内核里已是这一版」，内核用户表被清空（入站重建失败、回滚失败、名单预装失败）
  时只能经 `resetUserMirror` 一起作废，并回 `UsersAck{ok:false, reason:resync}`。
- 名单增量只在本地确是 from_version 时打，否则回 `version_mismatch`；装不进内核回 `apply_failed`。面板对任何 ok=false 都应发全量。
- 先有名单、再开 accept：入站起来之前收到的全量存在 `n.staged`，装入站时经 `ApplyInboundWithUsers` 一起交给内核
  （名单来源依次是内核里现有的 `n.known`、`n.staged`、冷启动时的落盘缓存，都没有就带空名单）；入站起来了、名单没装上（`UsersPreloadFailed`）
  按内核用户表已空处理。只有回滚装回旧配置时走 `ApplyInbound`，随后 `AddUsers` 补回旧名单。
- 流量不丢：按 (节点, uid) 合并；inflight 收到 TrafficAck 才丢，每个上报节拍与每次 Welcome 原样重发（同一 report_id）；
  缓冲上限 2^17 条，超限先丢最旧的 inflight 并计数。退出时先关内核让在途连接入账，再报最后一轮并等 ack。
- 分流规则集（批 1b，特性 `rule_sets_v1`，`node/rule_sets.go`）：面板经 `SessionResponse.rule_sets` 按内容摘要下发大列表（内容 JSON 只认 `domain`、`domain_suffix`、`domain_keyword`、`ip_cidr`，未知键拒收），配置文档只写 `rule_sets: {名字: 摘要}`。同一摘要整机只存一份、只编译一次，落盘 `<cache_dir>/rulesets/<摘要>.json`（原字节，读回核对摘要，坏了删掉报缺）。Hello 字段 `rule_set_sha256` 报本机已有的摘要，面板只补发缺的。清理只在流断开与冷启动后做（只留在服务和待重试配置引用的），流内不删。
- 面板侧（批 1c-1，`panel/internal/module/node/service/rule_sets.go`）：路由条件 `geoip` 收两位国家码（存小写）或 `private`，配置文档里改写成 `rule_set: ["geoip-<值>"]` 并写 `rule_sets`。国家网段由 `pkg/geoip` 的 `CountrySets` 从外部城市库后台整库遍历算出（只算被问到的国家，按库构建时间缓存，换库先用旧结果再重算）；单个规则集上限 3 MiB，超限节点跳过写原因。还没算好时这台服务器这一轮整台不发配置（`NodeConfigDoc.Hold`，节点照旧跑现有配置，算好后 `ConfigChanged` 重算）；遍历失败且没有结果时是普通错误、只跳过该节点。服务器不是全部在线实例都报 `rule_sets_v1` 时，用了 geoip 的节点跳过写原因。会话按 Hello 摘要只补发缺的，规则集挂在配置那条上、先于配置发出（每个一条消息）。后台路由下拉多「国家/地区」。
- geosite（批 1c-2，`service/geosite.go`，解析在 `pkg/geosite`）：条件值是 v2fly 域名表分类名（存小写，可带一个 `@属性`），改写成 `rule_set: ["geosite-<值>"]`；与 geoip 写在同一条规则里时合进同一个 `rule_set`（命中任一）。展开成规则集的 `domain` / `domain_suffix` / `domain_keyword`，正则条目节点不支持、跳过；分类不存在、只有正则或超 3 MiB 时节点跳过写原因（普通错误，不暂缓）。数据由 worker 任务 `node:geosite_refresh` 每 6 小时拉 dlc.dat：先取发布的 `.sha256sum`，与生效版相同不下载；下载后核对校验和、完整解析、分类不少于 500、条目缩水不超过三成，才存进 `ip_intel_datasets`（`source=geosite`，rows4 分类数、rows6 条目数）并推进配置纪元。下发进程在组装配置时第一次遇到 geosite 条件才比对库里生效版（没用 geosite 不多查库，`TestNodeListStatementCountPG` 守着）。后台路由下拉多「域名分类」。
- app_protocol（批 1d-1，`service/sniff_gate.go`）：条件值只收 tls / http / quic / bittorrent（存小写；quic 来自 UDP 的 QUIC Initial 嗅探，批 1d-2）。节点端报 `sniff_v1` 才认这个匹配器，旧节点端见到会整表拒收分流，所以用了它的节点与规则集同口径：服务器全部在线机器都报了才下发，否则跳过并写原因；域名类条件不设门（旧节点端只是不嗅探）。后台路由下拉多「应用层协议」。
- 出站组（批 3a，特性 `outbound_group_v1`，节点 `kernel/outbound_group.go`、面板 `service/routing_group.go`）：组本身不连网，DialTCP / ListenUDP 命中组就按策略排成员逐个试，拨号失败立刻换下一个（还没发数据，重试安全），不支持 UDP 的成员跳过且不计失败，调用方取消不计失败。健康：主动（经成员 GET `probe_url`，收到 204 才算好）与被动（真实拨号）共用计数，连续 3 次失败下线、下线后连续 2 次成功恢复；同一成员被多个组引用共用一份；全部下线时仍按顺序尝试。面板存库前校验 settings（严格键、成员可见且本范围内不嵌套），下发前对合并后的文档再查一遍成员（`docGroupState`）；服务器不是全部在线机器都报 `outbound_group_v1`、或合并后成员不可用（不存在、是 block、被上层同名组覆盖）时跳过该节点写原因。健康状态在节点内存（每次换配置重建、从全部在线开始）；批 3b 起每拍心跳经 `NodeRuntime.outbound_groups` 报各入站的成员健康（`core.GroupHealthSource`，`node/status.go` 的 `groupHealth`；入站没起来不报），面板只展示、不参与下发判断。
- 源 IP 与监听 IP（批 3c）：出站 `settings.send_through` 由节点 `outbound.SendThrough` 解析，`direct` 出站自己绑，socks / http / shadowsocks 在 `kernel/runtime.go` 的 `upstreamDialer` 换成绑了源 IP 的 Direct 当上游（键先剥掉，严格解码的出站看不到）；在 outbounds 里，所以热换。特性 `send_through_v1`：旧节点端不认会静默从默认 IP 出，面板 `service/routing_send_through.go` 的 `docUsesSendThrough` 设门，服务器不是全部在线机器都报了就跳过该节点写原因；保存时 `normalizeSendThrough` 规范化，口径与前端 `sendThroughProblem` 一致。监听 IP 是配置文档顶层 `listen_ip`（面板 `protocol/listen_ip.go`，所有协议 schema 的高级字段，`validateForm` 先剥出来单独校验），节点读进 `InboundConfig.Listen`，入站键，改了重建；特性 `listen_ip_v1` 设门（`docUsesListenIP`）：旧节点端的普通入站会忽略它照旧听全部地址，fless / fraw 严格入站会整份拒收。
- 连接数上限（批 2a，特性 `conn_limit_v1`）：名单 `User.conn_limit`（0 = 不限），面板取套餐版本的 `max_conns`（管理员订阅不套），名单版本编码只在大于 0 时追加 `,<上限>`，没配的版本不变。旧节点端忽略这个字段、照旧不限，所以面板不设门，能力位只在服务器详情说明。
- 节点总带宽（批 2b，特性 `bandwidth_limit_v1`）：配置文档顶层 `bandwidth_limit_mbps`（面板 `protocol/bandwidth_limit.go`，所有协议 schema 的高级数字字段，`validateForm` 先剥出来单独校验），入站键，改了重建；面板 `service/bandwidth_gate.go` 的 `docUsesBandwidthLimit` 设门，口径同监听 IP。
- Shadowsocks UoT（批 5a，特性 `ss_uot_v1`）：节点端不需要配置，Hello 报了这个能力，面板才把 `client_udp_over_tcp` 留在订阅线路里（`service/ss_uot_gate.go`）。
- 规则审计（批 1e，特性 `audit_v1`）：配置文档 `routes[].audit` 是面板登记的审计编号（正整数，只在规则填了审计名时出现，旧文档哈希不变）。节点（`kernel/audit_hits.go`、`node/audit_report.go`）对每条连接按首条命中的规则取编号，按（订阅, 编号）在内存计次数，随上报节拍发独立的 `AuditReport`（自带 report_id，一份至多 5000 条；不并进 `TrafficReport`，那是记账事务），收到 `AuditAck` 才丢、没 ack 原样重发。面板（node `service/audit.go`）只在装配了入账端口时在 Welcome 声明 `audit_v1`，节点见到才发；入账成功或上报本身不合规才回 ack，临时失败不回。旧节点忽略 `audit` 键，不设门。
- 落盘缓存（`<cache_dir>/nodes/`）：`server.json` 记身份与节点顺序，每节点 `config.json`（原字节 base64 + 摘要）与 `users.json`，
  0600 / 0700。读回时核对摘要，换了身份的缓存整个丢弃。冷启动先装缓存再连面板，心跳报 `serving_cached_config` 直到 Welcome。
