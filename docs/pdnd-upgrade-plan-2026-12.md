# pdnd 功能与性能升级计划（2026-11-30 定稿：用户回复「按建议开工」，第 5 节全按建议）

来源：对照公开的同类节点后端（soga）文档整理出的差距清单（维护者资产库 `projects/soga-study.md`），按我们自己的面板和协议重新设计。**不照搬它的做法**，只补对我们有用的能力；只适配 Pandora 面板。
与 `docs/kernel-roadmap-2026-11-16.md` 的关系：那份管协议数据通路的性能（S1–S6、Fraw、HY3、客户端），本计划管节点功能缺口和由此带来的性能工作，两份不重复。闸门、发版规则沿用那份第 1 节。

## 1. 目标

1. 补齐分流、屏蔽、限制、出站可靠性这几块的功能缺口，全部由面板下发、面板可见。
2. **不用的功能零开销**：没配某项功能时，热路径不多一次判断以外的成本（同机性能闸门噪声内持平）。
3. 用上的功能要有明确的性能上限（见各批验收），超过就不合入。

## 2. 设计原则（与 soga 做法不同的地方）

| soga 的做法 | 我们的做法 | 理由 |
|---|---|---|
| 所有连接都嗅探域名 | **按需嗅探**：只有目标是 IP，且当前规则表里有域名类条件时才嗅探；限时，没有首包就放行 | 绝大多数连接（客户端发域名）零成本 |
| 节点带 geoip.dat / geosite.dat，定时自己下载 | **面板展开、节点不带库**：面板把规则用到的 geoip / geosite 类别展开成网段和域名表，作为带哈希的规则集下发，节点按哈希缓存 | 节点不新增下载通道和大文件；内存只付用到的类别；规则集走现有签名通道 |
| 共享 Redis 做跨节点限制 | 跨节点判定继续放面板（已有 strict 设备模式），节点只管本机 | 节点不持有共享库凭据 |
| 出站多选一随机 | 出站组按**用户稳定哈希**选成员，外加故障切换 | 同一用户出口 IP 稳定，不触发目标站风控 |
| 审计：关键字规则 + 每次命中上报 | 审计复用分流规则（规则标 `audit`），节点按（用户, 规则）在上报周期内去重后计数上报 | 一套规则引擎，热路径不另加扫描 |
| 节点从 URL 拉规则、自动更新程序 | 不做；规则走面板下发，升级走面板升级命令 | 不开第二条未签名通道 |

## 3. 分批

每批单独提交、单独回滚；协议与能力变化走 Hello 能力名协商，旧节点和旧面板照常工作。

### 批 0　测量（只读，先做，1 天内）
- 从访问记录（`pdnd/access` 的 Host 字段：有域名记域名，没有记 IP）统计**目标只有 IP 的连接占比**，按协议、客户端分开。决定批 1 嗅探的优先级：占比 <3% 就把嗅探挪到最后。
- 在测试机上跑基线：1 万用户 + 3000 连接的服务端内存与 CPU（vmess、vless、ss2022、trojan 各一份），作为批 6 的起点。soga 公布的同场景数（vmess 峰值 604MB / 结束 276MB，厂商自测、旧版本）只作参照，不作验收线。
- 从面板库只读统计 strict 设备模式的误停：短时间换网、测速引起的超限次数。决定批 2c 要不要做。
- 产出：一页数字表，追加到本文第 7 节。

### 批 1　分流引擎升级（pdnd + 面板）
1a **匹配结构换成索引**（前提，先做）：域名后缀改为反向分段的哈希树，网段改为排好序的区间加二分（v4 / v6 分开），关键字保持线性（条数少）。规则仍按顺序第一条命中，语义不变。
1b **规则集资源**：配置文档增加 `rule_sets`（按内容哈希引用），规则里用 `rule_set: <名字>` 引用。面板只在内容变了时下发，节点落盘缓存。单个规则集上限 1MB、总量上限 2MB（控制面单帧上限 4MB）。
1c **geoip / geosite**：面板侧由现有 DB-IP 库（`panel/internal/pkg/geoip`）展开出国家网段；geosite 用 v2fly 社区域名表（面板定时更新、校验后入库）展开成规则集。节点 `route` 里现有的 `geoip` 匹配器改为由规则集实现，`CompileStrict(…, nil)` 不再拒绝。面板分流条件白名单（`routing.go` 的 `matcherKeyAllowed`）同步放开。
1d **按需嗅探**：TLS ClientHello 取 SNI、HTTP/1 取 Host、QUIC Initial 取 SNI（UDP，第二步）、BitTorrent 握手识别。嗅探结果只用于分流和审计，**不改写目标地址**。缺省限时 300ms（`sniff_timeout_ms`，面板可调）。服务端先说话的协议（SSH、SMTP）超时后按 IP 走。新增匹配条件 `app_protocol`（tls / http / quic / bittorrent）；现有 `protocol`（入站协议名）保持原意，改掉 `route.Meta.Protocol` 的误导注释。
   接入点：18 个协议调用 `plane.DialTCP` 的地方统一改走一个帮助函数（读首包、放回去、再拨号），不在各协议里各写一份。
1e **审计**：规则可带 `audit: true` 和面板规则号。命中时按（用户, 规则号）在本上报周期内去重计数，新 proto 消息 `AuditHits` 随推送周期上报。面板在用户详情和安全中心显示，保留期与访问记录一致。

验收：
- 10 万条后缀规则 + 1 万条网段下单次匹配 ≤300ns、0 分配，内存 ≤30MB。
- 无域名规则时各协议服务端每 GB CPU 噪声内持平。
- 有域名规则时：客户端先说话的连接，首字节额外延迟 p50 ≤1ms；整体每 GB CPU 增加 ≤3%。
- 真实客户端：只发 IP 的 HTTPS 和 QUIC 都能按域名命中。

### 批 2　限制类（pdnd + 面板 + proto）
2a **单用户连接数上限**：proto `User` 增加 `conn_limit`；节点在已有的 `userSessions.open` 里按该用户现有会话数判断（一个 mux / QUIC 会话算一条），超限拒绝新连接，O(1)。面板在套餐版本与订阅覆盖上加字段，和设备数同一套口径。
2b **节点总带宽上限**（可选，见第 5 节）：节点级共享令牌桶，按 64KB 批量取令牌避免争用；不配置时零开销。现有 `speed_limit_kbps` 的含义（每用户上限）不变。
2c **设备判定去抖**（看批 0 数据再定）：节点在 OnlineIPs 里给每个设备附「已在线秒数」。面板 strict 判定只计在线超过 N 秒（缺省 30）的设备，过滤测速、扫节点造成的瞬时超限。这比按流量阈值省：节点不用按设备记流量。

验收：
- 连接数上限：开着不配置时 `open` 基准噪声内持平；超限拒绝有日志计数；mux 与 QUIC 各一条用例。
- 总带宽：1Gbps 下限到 300Mbps 误差 ≤5%，CPU 增加 ≤2%。
- 去抖：用批 0 的误停样本回放，误停减少，真超限不漏。

### 批 3　出站可靠性（pdnd + 面板）
3a **出站组** `type: group`：成员为已有出站，策略 `fallback`（取第一个健康的）和 `hash`（按用户号稳定哈希，坏成员跳过、恢复后回原位）。
3b **健康检查**：主动检查（经成员向检测地址发起 TCP 连接，或发 HTTP 204 请求；间隔缺省 30s，连续 3 次失败下线、2 次成功恢复），加被动检查（真实拨号失败立即计数）。状态随心跳报给面板，后台节点页可见。
3c **出站绑定源 IP** `send_through` 和**入站指定监听 IP**：多 IP 机器源进源出。

验收：
- 落地机停掉后，新连接 ≤10s 内全部切到备用，恢复后 ≤90s 回切。
- 选成员是一次原子读，无组时零开销。
- 真实客户端在切换过程中只断已有连接、不报错页。

### 批 4　证书小项（pdnd）
4a 手填证书文件改了自动生效：`GetCertificate` 每 60s 最多查一次文件修改时间，变了就重新加载；加载失败保留旧证书并上报。
验收：换证书后 ≤60s 新握手用上新证书，旧连接不断。

### 批 5　协议补项（按需，逐项单独做）
5a **Shadowsocks 入站 UoT**：mihomo 客户端有 `udp-over-tcp`，节点复用已有的 sing UoT 桥（anytls / fless 已在用）。订阅渲染同步。
5b **VLESS Encryption 服务端**（可选，见第 5 节）：xray-core 已在依赖里，先评估直接复用其实现的体积与边界（`pdnd-build-boundary`）。
5c **mieru**：先核对依赖库 v3.38.2 是否支持服务端强制 user hint 与低熵模式；支持再接配置，并先量鉴权 CPU 是否真是瓶颈。
5d **pandora-mihomo**：AnyTLS + REALITY 客户端缺 `reality-opts`。先查订阅渲染是否给 Clash 下发了这种节点；有就改为不下发，不去改上游代码。

### 批 6　容量与内存（专项性能）
- 以批 0 基线为起点，查 1 万用户时内存花在哪：每用户认证表、每连接缓冲、限速桶、在线设备表。
- 终止条件：1 万用户 + 3000 连接下服务端 RSS 峰值和 CPU 降到基线的 80% 以内；或剖析显示前三大头都已是协议本身的必要开销，就停。
- 重启后 SS 多用户认证的 CPU 尖峰：先量；尖峰超过 30 秒才考虑把来源提示表落盘。

## 4. 不做

HTTP 轮询式对接、节点直连面板数据库或 Redis、节点从 URL 拉规则或 DNS 配置、节点自动升级、SSR、VMess MD5、simple-obfs、随机选出口、按用户号哈希的分流条件（出站组已覆盖分流需求）、VLESS / VMess / Trojan 出站（我们的链式用 hy3 / fless / fraw / ss，够用）、自定义 DNS 服务器（先观察批 1 后还有没有需求）。

## 5. 需要用户定

| 项 | 我的建议 |
|---|---|
| 批 2b 节点总带宽上限 | 做，但排在批 3 之后；只给共享带宽的机器配 |
| 批 1e 审计命中上报与后台展示 | 做；只上报规则号和次数，不上报访问内容 |
| 批 5b VLESS Encryption | 暂不做，等有客户端或线路需要再开 |
| 执行顺序 | 批 0 → 批 1（1a→1b→1c→1d→1e）→ 批 3 → 批 2 → 批 4 → 批 5 → 批 6 |

## 6. 每批通用验收与发布

- 单元与互通测试、`go vet`、`deadcode`、单文件 ≤800 行；改到的协议跑真实客户端互通。
- 性能：同机 A/B 过 perf-gate，退化不合入。
- 上线：合本地 main → 正式 build.sh → 面板先发（向下兼容）→ 节点灰度一台观察 24 小时 → 逐台。节点升级每次须用户明说。改线上节点走 node-change-protocol，用真实客户端验收。
- 每批完成更新 STATUS.md 与账本；未验证项单独写。

## 7. 批 0 结果

2026-11-30 只读查线上库（`access_daily` 最近两天，共 3,317,605 条连接，按连接数加权；目标是 IP 文本即算「只有 IP」）：

| 范围 | 连接数 | 只有 IP 的占比 |
|---|---|---|
| 全部 | 3,317,605 | 22.49% |
| TCP | 2,995,217 | 15.06% |
| TCP 443 | 2,353,453 | 10.37% |
| TCP 80 | 320,568 | 28.25% |
| UDP | 322,388 | 91.45% |
| UDP 443 | 79,191 | 93.25% |

- 结论：远超 3% 门槛，**批 1d 嗅探保持原顺序**；UDP 443 基本是 QUIC，QUIC 嗅探值得做。UDP 里有一部分是发往 IP 的 DNS 等，不需要嗅探（推测，未细分）。
- 设备判定：`settings` 表没有 `devices.*` 记录，线上用的是缺省 loose 模式（宽容 1、窗口 5 分钟），strict 没在用。**批 2c 去抖暂不做**，等 strict 启用再说。
- 1 万用户基线（11-30，单机闸门 `gate.sh`，main `7f8fd890d`，结果目录 `ops-local/nodegate/b0-u10k/`；参数 users=10000、idle_conns=3000、idle_secs=120，协议 vless_vision / trojan_tcp / ss / vmess_ws）。单机模式压测端与节点同机，**绝对数只和同机同 tools 比**，不和 soga 厂商数直接比：

| 项 | 数 |
|---|---|
| 接入 1 万用户后 RSS | 68 MB（接入 CPU 205 ms，增量一代 14 ms） |
| 空闲 3000 长连接 | RSS 峰值 176 MB，每连接约 35.6 KB、2 个 fd；CPU 1.4%（每包 11.4 µs） |
| 全程 RSS 峰值 | 187 MB（ss 握手场景） |
| 握手（每秒 / 每次 CPU ms） | ss 2976 / 0.30；vmess_ws 1080 / 1.08；trojan_tcp 900 / 0.79；vless_vision 541 / 1.26 |
| 定速 300 Mbps 的节点 CPU | vless 7.9%、trojan 7.8%、ss 7.9%、vmess 9.9%、vless+内层 TLS 7.1%（约 2.1–2.6 s/GB） |
| 单流满速 Mbps | trojan 7227、vless 6774、ss 6612、vmess 5323、vless+内层 TLS 3752 |

  批 6 的大头先看：每连接 35.6 KB（3000 连接约 107 MB，占空闲 RSS 六成）。

## 8. 进度

- 批 1a 完成（11-30，已提交 bf02ad292）：`pdnd/route/index.go`。后缀超过 16 条改查 map（按域名标签逐级查，次数只与标签数有关；比计划写的「反向分段哈希树」更简单，效果相同），16 条以内仍逐个比较（线上小规则表不变慢）；网段改成排序合并后的区间加二分（v4 / v6 分开）。语义由与逐个比较对照的随机测试锁住。
  基准（本机 i7-13700K，一条规则 10 万后缀 + 一条 1 万网段）：后缀未命中 198483 → 61 ns，命中 1580 → 41 ns，v4 23368 → 25 ns，v6 20776 → 36 ns，全部 0 分配；编译后堆增量 5.7 MB。小规则表（3 后缀 + 3 网段 + 端口）：域名未命中 45 → 44 ns、命中 22.8 → 22 ns、IP 未命中 36.5 → 26 ns。验收 ≤300 ns、0 分配、≤30 MB 达标。
  门禁：WSL Go 1.26.10 `go build ./...`、`go vet`、route 测试通过；kernel 全量里 `TestDrainPerSourceCap` 超时失败一次，单独连跑 3 次通过，判为负载下的计时抖动、与本改动无关（推测，该测试不经分流）。已提交 bf02ad292。
- 批 1b 节点端（11-30，已提交 ebaf59458）：规则集资源。proto 加 `RuleSets` / `RuleSet` 消息（`SessionResponse.rule_sets = 20`）与 Hello `rule_set_sha256 = 11`，特性 `rule_sets_v1`；配置文档新键 `rule_sets: {名字: 摘要}`，matcher `rule_set`。节点按摘要整机存一份、编译一次、落盘 `<cache_dir>/rulesets/`；缺规则集记 `rule_set_missing`，规则集一到立即重试；只在断流与冷启动后清理。geoip matcher 与 GeoIP 接口删掉（geo 由面板展开成规则集）。面板侧组装与下发放到 1c 一起做（单做会是死代码）。已提交 ebaf59458。
- 批 1c 拆两步（11-30 定，各自提交）：**1c-1** 面板下发链路 + geoip（含 `private`）+ 后台放开 geoip 条件；**1c-2** geosite（v2fly 域名表拉取、校验、入库、定时更新）。
  - 实测（DB-IP Lite 城市库 2026-11，WSL）：整库遍历 1429 万条网络耗时 8.2 秒；按国家合并相邻区间后共 71 万段，CN 9840 段、US 98014 段。结论：**不能在下发路径现算**（建流对齐时限 10 秒），要后台预算、按库构建时间缓存；US 这类大国转成 CIDR 后可能超过单帧 4MB，**单个规则集要设上限**（超限的节点文档跳过并写原因），上限数值实现时按实测定。
  - 1e 已实现（12-01，已提交 2da47d386）：按第 5 节「只报规则号与次数」做，实现与第 39 行原写法的差别：规则上填的是**审计名**（不是 `audit: true`），面板登记成稳定编号（新表 `audit_names`，迁移 00178），配置文档 `routes[].audit = 编号`；上报用独立的 `AuditReport` / `AuditAck`（特性 `audit_v1`，自带 report_id），不并进流量上报（那是记账事务）。节点按首条命中的规则、按（订阅, 编号）计次数；面板按（服务器, report_id）去重后累加进 UTC 日汇总 `audit_daily`（保留 90 天，与访问日汇总一致）。后台：分流规则每行加「审计名」；用户详情「节点访问」页签下方列逐日次数；安全中心日志页「高级 → 规则审计」列每个名字的总数、涉及订阅、命中最多的账号。
  - 1d-2 已实现（12-01，已提交 73c6cba4d）：UDP 在同一入口（`routedDataPlane.ListenUDP`）按需嗅探 QUIC Initial 取 SNI，面板放开 `app_protocol: quic`。能力位仍用 `sniff_v1`（1d-1 未发版，两批同一版本上线）。hy2 / TUIC / SS 的转发在嗅探定下来后换回真上游，批量收发不受影响。已知取舍：会话里发往其他目标的包按建会话时未嗅探的出站复查。
  - 1d-1 已实现（11-30，已提交 75f2b56d7）：嗅探集中在 `routedDataPlane.DialTCP`，各入站不改；只在规则用得上时才嗅探（`route.Engine.NeedsSniff` 按规则顺序判断，走向已确定的连接不嗅探）。超时改为节点本机 `runtime.sniff_timeout_ms`（默认 300 ms），不做面板可调：它是节点进程参数，与空闲回收同类。新能力位 `sniff_v1`：旧节点端不认 `app_protocol` 会整表拒收分流，面板对用了它的节点设门；域名条件不设门。代价：拨号失败从入站握手阶段挪到首次写（SOCKS 等回不了失败码）。
  - 1c-2 已实现（11-30，已提交 1b3826f88）：geosite 数据复用 `ip_intel_datasets`（source=geosite），没有新迁移；worker 每 6 小时先比发布校验和、变了才下 dlc.dat（实测 2.4 MB，gzip 后 0.7 MB，1558 个分类、11.4 万条，解析 20 ms；最大的 geolocation-!cn 约 2.5 万条，在 3 MiB 内）；正则条目节点不支持、跳过。下发进程只在用到 geosite 时才查库。后台下拉加「域名分类」。
  - 1c-1 已实现（11-30，按下面设计；已提交 d5ff886f8）：另加两点——遍历失败且没有结果时报错只跳过该节点（不当「准备中」卡住整台服务器）；后台路由下拉加「国家/地区」，前端与 Go 同口径校验。门禁见任务存档。
  - 1c-1 设计：
    - 条件校验：`routing.go` 的 `matcherKeyAllowed` 加 `geoip`（两位国家码，规范成小写；外加 `private`）。
    - 配置文档：`buildNodeConfigDoc` 把 geoip 改写成 `rule_set: ["geoip-cn", …]`，并在文档里写 `rule_sets: {名字: 摘要}`。
    - 能力门：服务器不是所有在线实例都报 `rule_sets_v1` 时，用了规则集的节点照 `protoSupported` 的做法跳过并写原因。同时登记进 `panelFeatures` 和 `capabilities.go` 的 `nodeCapabilities`（守卫 `TestCapabilitiesCoverPanelFeatures`）。
    - 会话：Hello 带上 `rule_set_sha256`，`newSession` 记成「已发」集合。`putConfigLocked` 排配置时，把引用到但还没发的规则集挂在同一个 OutConfig 上（被新配置合并替换时重算）；出队时记为已发。`wire/convert.go` 的 OutConfig 先出若干条 RuleSets 消息再出配置，每条不超过单帧上限。
    - 数据源：`pkg/geoip` 的 External 加按国家导出网段（遍历 `Networks(SkipAliasedNetworks)`，合并相邻区间后转 CIDR）。由后台任务在库换新时预算、缓存到内存，算完后 `markDirty` 让配置重算；还没算好时节点文档跳过，原因写「geoip 数据准备中」。
- 批 3 拆三步：**3a** 出站组 + 节点内健康检查；**3b** 健康状态上报面板、后台节点页展示；**3c** 出站绑定源 IP `send_through` 与入站指定监听 IP。
  - 3a 已提交（3fb43bbed）：节点 `kernel/outbound_group.go`，`type: group`，settings 只认 `members`（1–16 个普通出站或 `direct`）、`strategy`（`fallback` / `hash`，hash 用 rendezvous 按用户号固定）、`probe_url`（只收 http，默认 generate_204）、`probe_interval_s`（5–600，默认 30）。拨号失败立刻换下一个成员；主动检查与真实拨号共用计数，连续 3 次失败下线、下线后 2 次成功恢复；全部下线仍按顺序尝试；无组时拨号路径只多一次 map 查找。能力位 `outbound_group_v1`；面板存库前校验 settings、成员可见且不嵌套，下发前对合并后的文档再查（`docGroupState`），服务器不是全部在线机器都报能力或成员不可用时跳过该节点写原因。后台出站类型加「出站组」（成员 + 策略表单）。验收里「≤10s 切走、≤90s 回切、真实客户端只断已有连接」要等节点升级后在真机测，未验证。
  - 3b 已提交（12ee52503）：心跳 `NodeRuntime.outbound_groups`（字段 7，消息 `OutboundGroupMember{group, member, up}`）每拍带各入站出站组成员健康；面板只放会话内存（每拍整份替换、只留会话在服务的节点、单拍至多 512 条），经机器列表 `outbound_groups` 给后台，不落库、无迁移、心跳 SQL 不变。后台服务器详情「机器」段按组汇总：全部正常一句，有成员不通时展开写「组：成员（不通）」。没上报能力位：旧节点不带字段即不显示。
  - 3c 已提交（260f033ac）：**监听 IP** 是节点协议表单「高级参数」里所有协议通用的可选字段 `listen_ip`（用户 12-01 定），存 `protocol_config`、无迁移，原样进配置文档顶层；节点 `node/config_apply.go` 读成 `InboundConfig.Listen`（IP 字面量，拒组播、带 zone；空和通配＝全部地址），属入站键、改了重建入站。各入站本来就读 `Listen`，补了 mieru（原来写死全部地址）与 SOCKS UDP ASSOCIATE 的中继 socket。同机端口冲突照旧按端口算。能力位 `listen_ip_v1`（旧节点的 fless / fraw 严格入站见到未知键整份拒收，普通入站会忽略、照旧听全部地址），服务器不是全部在线机器都报就跳过填了监听 IP 的节点并写原因。**源 IP** 是出站 `settings.send_through`：`direct` 出站的 TCP 拨号带 `LocalAddr`、UDP 绑这个 IP，族不配的目标直接报错、域名只解析同族地址；socks / http / shadowsocks 出站在 `kernel/runtime.go` Build 里另建一份绑了这个 IP 的 Direct 当连上游的拨号器（键在传给出站前去掉，严格解码的出站不受影响）；拦截与出站组不收。属分流键可热换。能力位 `send_through_v1`：旧节点不认会静默从默认 IP 出，所以服务器不是全部在线机器都报能力时，用了源 IP 的节点跳过并写原因。后台路由出站类型加「直连」（只有「源 IP」），代理与 SS 出站可选填「源 IP」；Go `normalizeSendThrough` 与前端 `sendThroughProblem` 同口径（IPv4 映射地址按 IPv4 写回）。没做：fless 非对称入口要求主入口监听具体 IP，现在能填了但没联调；真机源进源出要节点升级后测，未验证。
- 批 2 顺序：2a 连接数上限 → 2b 节点总带宽；2c 严格设备模式暂不做（线上是 loose，见第 7 节）。
  - 2a 已实现（12-01，已提交 cf17c9394，12-01 发布面板 6c14bc4c6）：口径用户 12-01 选「按上游连接数」，取代上面「按 mux / QUIC 会话数」的写法（hy2 / TUIC 按流登记、anytls / juicity 按连接登记，会话数在各协议不一致）。数的是每个用户在节点统一出口同时打开的上游连接：TCP 连接与 UDP 会话合计，mux / QUIC 里的每个请求各算一条；按面板范围计（同限速器，同一面板下各入站共用）。节点 `kernel/conn_quota.go`：`routedDataPlane.DialTCP` / `ListenUDP` 拨号前占名额，超限拒绝（`ConnErrLimit`）；归还挂在出站租约的关闭钩子上（`outbound.WithCloseHook`），不包连接，splice 与 UDP 批量收发不受影响；拨号失败当场还，嗅探中的懒拨号连接没拨出去就关也还。没有任何用户设上限时不加锁。proto `User.conn_limit`（字段 5），落盘缓存带上。面板：迁移 00179 给 `plan_versions` 加可空列 `max_conns`（与设备数一样随版本冻结），后台套餐表单「用量」多「同时连接数上限」，名单 `RosterUser.ConnLimit` 取版本值（管理员订阅不套），名单版本编码只在大于 0 时追加第五段，没配的名单版本不变。能力位 `conn_limit_v1` 只在服务器详情说明、不设门：旧节点端忽略这个字段，照旧不限。没做：订阅级覆盖（后台在单个订阅上改连接数）、用户端展示；真机压测要节点升级后做，未验证。
  - 2b 已实现（12-01，已提交 cf17c9394，12-01 发布面板 6c14bc4c6）：节点总带宽上限按入站配（节点协议表单高级参数「节点总带宽上限（Mbps）」，所有协议通用，存 `protocol_config`，无迁移，同监听 IP 的做法），进配置文档顶层 `bandwidth_limit_mbps`（1–100000）。节点 `kernel/node_bandwidth.go`：入站一个 `rate.Limiter`，桶容量取 20 ms 的量与 256 KiB 的大者，`routedDataPlane` 拨出的上游 TCP 连接与 UDP 会话套一层共用桶（上下行合计），与按用户限速叠加；没配时原样返回、零开销；配了的入站失去 splice 与 UDP 批量收发（取舍：总量限速本来就要逐块计）。没采用计划里「64KB 批量取令牌」的自写桶：x/time/rate 的锁在 1 Gbps 下每秒约几千次取令牌，不是瓶颈（推测，未压测）。能力 `bandwidth_limit_v1` 设门：fless / fraw 严格入站见到未知键整份拒收，服务器不是全部在线机器都支持就跳过该节点写原因。范围按入站而不是整台机器：一台多入站要整机共享时各入站分别配（没做整机合计）。没做：1 Gbps 压到 300 Mbps 误差与 CPU 的真机验收（未验证）。
  - 2b 修正（12-01 tifa1 真机故障后，用户「复现并修」，已提交 c7a1a0bbf，12-01 发布，tifa1 设 5000 Mbps 复测不掉线）：上面「不全部支持就跳过该节点」是错的——跳过让服务器全部机器停掉该入站，节点加回来时会话又不补名单，全体用户认证失败到重启。改为与跳跃端口一样降级（去键照常下发、不限速）；会话 `realignRostersLocked` 在节点从配置拿掉 / 加回来时作废确认版本并补全量，其余能力门的跳过因此也能自愈。守卫 `TestBandwidthLimitDowngradeNotSkipPG`、`TestConfigDropThenBackResendsFull`（均做过变异）。限速误差未验证（服务器要全部机器新版才生效）。
- 批 4 已实现（12-01，已提交 cf17c9394，12-01 发布面板 6c14bc4c6）：`kernel/inbound_cert_reload.go`，file 证书握手时每 60 秒最多查一次两个文件的修改时间与大小（抢到 CAS 的那个握手去查，其余直接用当前证书），变了就重新加载，新握手用新证书、已建立的连接不受影响、入站不重建；加载失败（只换了一半、私钥不配对、文件暂时不在）保留旧证书。计划里的「加载失败上报」只做到节点日志告警（同一版文件只记一次），没进心跳（上报要加 proto 字段，收益小，未做）。守卫 `inbound_cert_reload_test.go`（带 -race 过）。
- 批 5（12-01，已提交 cf17c9394，12-01 发布面板 6c14bc4c6；5b 按授权不做）：
  - 5a 已实现：Shadowsocks（经典与 2022）入站认 sing UoT（v2 魔术地址与旧版 v1）。节点 `kernel/uot_serve.go` 的 `serveUOT` 由 AnyTLS 的 UoT 抽出，三个协议共用（名额、限速、空闲回收、按 UDP 负载计流量都同一套）；SS 的 TCP 请求头只对魔术地址放行端口 0（sing / mihomo 客户端就写 0），UDP 包路径仍拒端口 0。能力 `ss_uot_v1`。面板：shadowsocks 客户端参数 `client_udp_over_tcp`（只进订阅），Clash Meta 写 `udp-over-tcp: true` + `udp-over-tcp-version: 2`、sing-box 写 `udp_over_tcp {enabled, version: 2}`，Premium、Stash 与其余格式不写；服务器不是所有在线实例都报 `ss_uot_v1` 时线路 `gateSSUoT` 去掉这项、节点照常出（不设成下发门：这个键不下发节点）。守卫 pdnd `ss_uot_test.go`（经典 v2/v1、2022 v2 回显与流量）、面板 `render/ss_uot_test.go`、`service/ss_uot_gate_test.go`。没有真 mihomo / sing-box 客户端验证，未验证。
  - 5c 只核对：mieru v3.38.2 两项都有——服务端强制 user hint（`ServerAdvancedSettings.userHintIsMandatory`，`Mux.SetServerUserHintIsMandatory`），低熵模式（`TrafficPattern.lowEntropy`，32/40/48/56 档 + 掩码轮转）。没接：低熵是流量形态参数，客户端与服务端要一致，订阅侧 mihomo 的 `traffic-pattern` 写法与客户端版本支持没核实；强制 user hint 会拒掉不带 hint 的旧客户端。计划要求先量鉴权 CPU 是否真是瓶颈，本机没量（推测：1 万用户下 mieru 鉴权按用户逐个试，CPU 会随用户数涨，要在测试机量）。
  - 5d 不用改：订阅渲染早已不给 Clash / Stash 下发 AnyTLS + REALITY（`render/clash.go` 的 `anyTLSRealityMihomo` 跳过原因，矩阵行 `anytls-reality`），只给 sing-box。
- 批 6（12-01，本机剖析，没改代码）：测试机闸门 `gate.sh` 要远程测试机，按本批授权不跑，RSS 峰值与 CPU 对比基线未验证。本机进程内剖析（`kernel/memprof_test.go`，build tag `memprof`，不进 CI）：经典 Shadowsocks 入站接 1 万用户堆增量 3.0 MB；3000 条已鉴权空闲长连接每条约 24 KB（栈 12 KB = 2 个 goroutine，堆 12 KB：转发小缓冲约 2.5 KB、两端 socket 地址对象约 1.4 KB（含进程内测试客户端那一半）、AES-GCM 状态约 1 KB、会话与在线设备表各约 0.3 KB）。前三大头是每连接两个转发 goroutine 的栈、AEAD 源的小读缓冲、AEAD 状态，都是协议与运行时的必要开销，按第 3 节终止条件第二条停。可再省的只有「上行方向等可读再借缓冲」约 2 KB / 条（约 8%，不到 20%），没做。1 万用户基线 RSS 68 MB 里用户表只占约 3 MB，其余是二进制与运行时常驻（推测）。
