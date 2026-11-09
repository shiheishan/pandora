# 节点防御体系进度

仅追加。每个特性完成时写：做了什么、怎么验证（命令与结果）、遗留风险、下一个特性、提交号。

## 2026-10-30 计划建立
- 写了 RESEARCH.md（结论 GO）、DESIGN.md、features.json（37 项，P0-P8）。
- 运行检查的命令：pdnd `go test ./... -race -short`（kernel 约 200 秒，其中 `TestShadowsocksUDPDomainResolve` 有既有的偶发竞争，见 DEV-LEDGER V-15）；面板 node 与 identity 模块测试；真客户端门禁见 subscription-e2e 与 livecheck。
- 已完成并上线的前置：来源守卫 b4c5f463（香港、日本节点），属于 DEF-102 的起点，尚未按 DEF-102 的验收重新验证，所以 `passes` 仍是 false。
- 下一个：DEF-001 / DEF-002（P0），然后 DEF-003、DEF-101。

## 2026-10-30 P0/P1 引擎第一批：DEF-003、DEF-103、DEF-104、DEF-105 通过
做了什么
- `defense_signal.go`：场景枚举与权重、`emitSignal` 挂在连接失败漏斗 `reportAdapterConnErrorAddr`（信号唯一出口）。
- `source_guard.go` 重写：加权分数（10 分钟半衰期）、L1≥5 / L2≥30 / L3≥100、认证来源 7 天免限（也免拖延）、握手/回落名额用栈上 `guardSlot`、L3 拖延有每来源与全局名额、UDP 只计数、条目上限、内部 panic 一律放行并在累计 10 次后整层熄火。
- `defense_config.go`：`defense.json`（总开关与 L2-L5 的 off/monitor/enforce、上限），严格解析，坏文件保留上一份，`pdnd/main.go` 里 15 秒轮询热加载。
- 接入点：`inbound_tls.go`、`reality_listener.go`（含拖延）、`probe_fallback_http.go`、`adapter.go`。
验证（WSL，Go 1.26.10）
- `go build ./...`、`go vet ./...` 通过；`go test ./... -race -count=1 -skip TestShadowsocksUDPDomainResolve` 除行数上限守卫外全绿，拆分 `source_guard_test.go`（原 1004 行）后行数守卫也绿。
- 新测试 27 个（引擎、场景映射、漏斗、配置解析与热加载、真 Trojan 入站「扫描器刷到降级后真用户照常连通」、REALITY 握手名额与拖延、认证来源不拖延）。`-race` 下全过。
- 基准 `BenchmarkSourceGuardGoodHandshake`：190 ns/op，0 B/op，0 allocs/op。
- 100 万个不同来源：表条目数不超过上限（`TestSourceGuardMemoryBounded`，-short 时 10 万）。
- 变异检查（`docs/node-defense/mutate-guard.sh`，每个变异体必须让测试变红）：18 个全部杀死：降级并发限制关、认证来源豁免关、拖延每来源/全局名额关、monitor 当 enforce、移除 recover、UDP 不豁免、认证有效期置零、表大小不设限、回落并发/令牌桶关、`enter` 不调 `markGood`、漏斗不发信号、REALITY 握手名额/拖延关、TLS 握手名额/拖延关、场景权重置零。一个等价变异体不计（拖延里对认证来源的显式判断，`levelOf` 已先返回 0，属纵深防御，行为由 `TestSourceGuardTarpitSkipsAuthenticatedSource` 钉住）。
发现并补上的缺口：变异检查先暴露两处测试缺口（认证来源在被扫描到 L3 之后不能被拖延；UDP 来源所在 IP 的 TCP 侧降级后 UDP 仍不受限），已补测试；另有一处写法问题（一个变异体 sed 把 `sl.g.onPanic` 一并改坏而编译失败），已改变异体。
遗留
- DEF-101 保持 false：场景映射与漏斗已有测试，但验收要求「每个场景都经真实适配器触发」，目前只有 Trojan 入站与 REALITY 两条真链路，replay_hit、fallback_abuse、slow_handshake、protocol_garbage 还没有经真适配器的用例；UDP 适配器各自的观察信号也没单独测。
- DEF-102 保持 false：标题里的「最小停留时间」没做（目前只靠半衰期衰减下降），要么补要么经设计修订取消。
- DEF-105 的「总开关 off 压过面板设置」目前由 `min(总开关, 级别)` 规则保证，面板侧设置还不存在，P4 的规则包测试里要再钉一次。
- 既有的 `TestShadowsocksUDPDomainResolve` 偶发竞争未处理（DEV-LEDGER V-15）。
- 未部署：香港、日本节点仍是 b4c5f463（守卫 v1）。部署需要用户明确授权。
下一个：DEF-101 / DEF-102 补齐，然后 P2（协议、上报、面板接收与总览页）。

## 2026-10-30 P1 收尾：DEF-101、DEF-102 通过
做了什么
- 重放：新增类型标记 `markReplay` / `replayedError`，5 个重放出口（SS AEAD、SS2022 TCP/UDP、SS UDP、VMess）改用它；漏斗按类型映射 `replay_hit`，删掉原来对错误文本里「replay」字样的匹配（文本里带 replay 的普通认证失败现在是 auth_fail，`TestDefensePlainAuthFailureIsNotReplay`）。
- 回落滥用：此前 `fallback_abuse` 场景在代码里从未产生。现在回落通道撞上上行 4MB / 下行 32MB 上限时记信号：原始转发（REALITY 与 h1 回落）、HTTP 回落的请求体与响应体。
- 最短停留：`sourceMinDwell` 2 分钟，级别被敌意信号确认后停留期内不下降。
验证（WSL，Go 1.26.10）
- `defense_scenarios_test.go`：tls_garbage、handshake_reset、auth_fail、protocol_garbage、reality_reject、handshake_throttled、fallback_abuse（原始转发、h1 与 h2 上行、h1 与 h2 下行）、slow_handshake（10 秒，`-short` 跳过）全部经真实 Trojan 入站 / REALITY 监听器触发；replay_hit 经真 SS 适配器的 `readRequest` 与 UDP 适配器；UDP 适配器的重放包只计 `udpObserved`、不加失败分、同 IP 的 TCP 握手不受限。multi_port 是引擎内的跨入站计数，`TestSourceGuardMultiPort` 覆盖。
- 变异检查扩到 29 个，全部杀死；这一轮新增的变异体里，下行上限通知那个先活了下来（HTTP 下行上限没有测试），补 `fallback_abuse adapter download` 后被杀死。
- `go test ./... -race` 全绿（跳过既有竞争的 `TestShadowsocksUDPDomainResolve`），行数守卫通过。
设计备注
- Hysteria2 的 HTTP/3 认证失败走 `connErr.request(…, r.RemoteAddr, …)`，地址是字符串，引擎按 TCP 来源计分。这是有意的：认证请求出现在 QUIC 握手完成之后，来源已被握手验证、不可伪造；而 UDP 数据报层的失败（`source.UDPAddr()`）只观察。以后若给 hy2 做 Retry / 地址验证策略变化，要回看这一条。
- 最短停留只防抖动，不改变「分数衰减后自然降级」的设计；认证成功过的来源不受它影响（`levelOf` 先判认证）。
遗留
- DEF-105 的「面板设置不能压过本地 off」留到 P4 规则包测试。
- 未部署。
下一个：P2（DEF-201 协议、DEF-202 上报器、DEF-203 面板接收、DEF-204 总览页）。

## 2026-10-30 P2 前三项：DEF-201、DEF-202、DEF-203 通过
做了什么
- DEF-201 线格式（`proto/pandora/node/v1/node.proto`，buf 生成到 `nodeapi/`）：特性 `defense_v1`；`SessionRequest.defense_report`（字段 18）、`SessionResponse.defense_rules`（字段 17，占位）；`DefenseReport/Bucket/Stats/Rules` 与 `DefenseScenario` 枚举。`buf lint` 通过、`buf format -d` 无差异、`buf breaking --against HEAD`（WIRE_JSON）通过。
- DEF-202 节点：内核 `defense_report.go` 按取数方（面板）聚合 (来源, 场景, 入站)；`core.DefenseReporter` 接口与 `ScopedCore` 按面板过滤；`pdnd/node/defense_report.go` 上报器；`panel.Session.SendDefenseReport`；Hello 声明 `defense_v1`。
- DEF-203 面板：迁移 `00071_node_defense.sql`（批次、原始行、小时汇总、状态）、repo、`IngestDefense`、会话分发、保留任务接入。
验证（WSL，Go 1.26.10，PG18）
- nodeapi：向后兼容（新节点→旧面板：未知字段保留、body 为空；旧节点→新面板；新面板→旧节点的 defense_rules 被忽略）、场景编号冻结，3 个测试。
- 内核聚合 8 个、核心 `ScopedCore` 过滤 2 个、枚举与线格式同步 1 个、节点上报器 9 个、面板 PG 入账 8 个、gRPC 流 2 个，`-race` 全过；panel `go test ./tools/... ./internal/module/node/... ./db/...` 全过，迁移往返 `TestRoundTrip` 过。
- 变异检查（`docs/node-defense/mutate-report.sh`）：27 个变异体，首轮 2 个未杀死：一个是变异体本身编译不过（已改写），一个是真缺口（较旧的报告后处理时不能覆盖较新的统计，原来没有测试），已补 `TestUpsertDefenseStatusOlderReportDoesNotOverwritePG`，重跑全部杀死。
- 顺带处理：panel 的 `pdnd_install_script_test.go` 在 722a8980 里已是 851 行，使仓库的行数守卫在本分支上一直是红的（我这次之前就有，不是本次引入）。按主题拆出 `pdnd_install_script_network_test.go`，`refactorcheck compare` 确认安装脚本相关声明一个没变（差异只剩我本次有意加的防御代码与保留期常量组）。
遗留与风险
- 内核全套 `-race -short` 有一次失败没抓到是哪个测试（之后连续两次整套重跑都通过）。倾向是既有的偶发用例，但没证实；DEF-804 的整套重复跑要盯。
- 内核窗口聚合在有取数方时每条敌意信号过一把全局互斥锁。信号只在失败路径上产生，成功连接不经过；扫描洪峰下的竞争程度还没量，留给 DEF-804 压测（记入 DEV-LEDGER V-17）。
- `configure-app-role.sql` 的收权收敛（新表自动收回不该有的权限）靠安装期脚本，本地没有跑 `db-roles_pg18_test.sh`；新迁移没有新增 SECURITY DEFINER 函数，不需要登记白名单，但上线前要在测试库跑一次。
- 面板入账用的是服务端收到时间作批次时间，节点侧时钟不参与去重；窗口时间被夹进 [now-72h, now+10min]，节点时钟严重偏差时趋势图会被夹到边界。
- 未部署。
下一个：DEF-204（管理端只读 API 与防御总览页，需要真实渲染截图）。

## 2026-10-30 P2 收尾：DEF-204 总览页、DEF-205 开关（用户要求「做成后台独立页面并加开关」）通过
做了什么
- 总览接口与页面（DEF-204）：`GET /v1/node-defense/overview?hours=`（缺省 24、上限 720）返回合计、场景分布、每小时趋势、来源排行（不含认证成功过的来源）、每台服务器的状态。后台新模块「节点防御」（网络组），两个页签：总览、开关设置。趋势按窗口铺成连续柱子（安静小时补零），3 天内每小时一根、7 天每 6 小时、30 天每天。
- 开关（DEF-205）：面板存期望档位（迁移 00072，单行带修订号），`PUT /v1/node-defense/settings` 要登录、二次认证、幂等键，整份替换并逐字段校验，内容没变不推进修订号，写审计，提交后推进配置纪元；会话按修订号下发（`SessionResponse.defense_settings`），节点把它与本机 `defense.json` 合并：本机总开关是上限（本机 off 永远优先），多面板取最保守档，旧修订忽略；节点回报各级实际档位和已应用的修订号，页面显示「已同步 / 待应用 / 本地压低 / 未应用 / 失联」。降档保存前有红色确认框。
- L4、L5 的引擎还没做：页面标「引擎尚未实现」，设置会存会下发，该级上线时按这里的档位启用。
验证（WSL，Go 1.26.10，PG18；前端 Node 22）
- 面板：PG 集成（缺省值、更新与审计、非法拒绝、真提交后配置纪元只在真变化时 +1、总览与空总览）、会话下发 4 个、handler 6 个（登录、重新认证、请求体严格性、DTO 形状与空数组）、gRPC 2 个；`go test ./...` 全过，gofmt 只剩既有的 `subscription/service/types.go`。
- 节点：内核合并 5 个、节点接收 3 个；pdnd `./... -race` 25 个包全过。
- 变异检查 `docs/node-defense/mutate-switch.sh`：14 个全部杀死（首轮暴露两处脚本问题——编译不过的变异体与目录写错——以及一个真缺口：配置纪元推进没有测试，已补）。
- 前端：`defense.test.ts` 14 个、`mock-admin-defense.test.ts` 5 个（镜像 Go handler 的校验、幂等重放、同键换请求 409、重新认证）、模块登记守卫；eslint、两套 tsc、knip 全绿。真实渲染：vite mock 后端上用 Edge 截图，桌面 1440 与窄屏 390 各看了总览、开关设置、改动后的保存条、确认框（升档为蓝黑、降档为红）、保存后总览里「待应用」；过程中修了两处：场景表在窄屏被最小宽度挤出卡片、总览趋势与场景卡并排时场景表被裁。
遗留与风险
- `vitest` 全量有 5 个既有失败（portal wording 4 个是 Windows 路径拼成 `C:\C:\`，优惠券日期用例写死 2026-10 月份），与本次无关，没动。
- 导航图标暂用现有的「眼睛」，因为本地 `@hugeicons-pro` 是只含已用图标的垫片，换成盾牌类图标要有正版包才能验证。
- 内核全套 `-race -short` 那次未定位的失败：这次连续整套重跑 6 次全过，仍没复现，也没找到是哪个用例；继续留给 DEF-804 的重复跑盯。
- 未部署。
下一个：P3（IP 情报来源选型、分类器、画像汇总，DEF-301～306）。

## 2026-10-30 P3 第一批：DEF-301 ASN 数据管线、DEF-302 来源分类器通过
做了什么
- 选型（DEF-301）：下载并实测 iptoasn `ip2asn-combined` 与 RouteViews `pfx2as`，选 iptoasn（公有领域、约每小时更新、带国家码与 AS 名、v4+v6 一个 9 MB 文件；RouteViews 滞后两天、没有名字）。数据与结论写在 `RESEARCH.md` 末尾。
- `panel/internal/pkg/ipintel`：解析（坏行比例、重叠、行数上限、AS0 丢弃）、不可变查询表（二分，约 350 ns/次 `-race`，常驻约 22 MB）、骤降守卫（绝对下限 + 行数 / v4 覆盖地址数相对旧表缩水超过 30% 即拒绝）、分类器。
- node 模块：迁移 00073（`ip_intel_datasets` 存 gzip 原文，每个来源只留生效 + 上一版；`ip_intel_status` 存失败次数与原因）；`RefreshIPIntel` 条件请求、sha256 去重、下载与解压上限、守卫、事务落库；`IPIntelTable` 按间隔比对库里的生效版，损坏时退回上一版；asynq 任务 `node:ipintel_refresh` 每小时。
- 分类（DEF-302）：datacenter / scanner / education / mobile / isp / private / unknown，附把握（高 / 中）和依据短码；云厂商与扫描器只收「名字就是那家」的 AS，运营商骨干从不判机房，名字带 IDC 的运营商子网只给中等把握；ASN 表没有时退到 ip2region 的判断。
- 总览接口来源排行每行带 `class`，另带 `ip_intel` 状态；前端「节点防御 › 总览」来源排行加「网络」列（窄屏把类别标签挂到地址下面）和底栏的数据集状态（正常灰字，失败 / 过期 / 退回上一版时警示色）。
验证（WSL，Go 1.26.10，PG18）
- `ipintel` 包表驱动测试；真实数据冒烟（设 `IPINTEL_REAL_FILE`）：数据满足下限，8.8.8.8、1.1.1.1、阿里云 223.5.5.5、腾讯云 119.29.29.29、Censys 162.142.125.x、Cloudflare v6 都落对类，11 个大运营商骨干一个都没被判成机房。
- service PG 测试（本地 httptest 数据源）：首次拉取、条件请求与 sha 去重、两版保留、骤降拒绝并累计失败再恢复、坏源（500、404、非 gzip、低于下限、空 gzip）、网络错误、下载与解压后大小上限、跟随其它进程、两版回滚、校验和被改、过期标记、总览带归类。任务、handler、前端（`defense.test.ts` 22 个、mock 5 个）都有测试；eslint、tsc、knip 绿；`vitest` 里仍是既有的 5 个失败。
- 变异检查 `docs/node-defense/mutate-intel.sh`：36 个，首轮 4 个未杀死（两个是真缺口：v6 跨 /64 的重叠、下载超限只验证「报错」没验证「因为超限」；两个是变异体自己编译不过或 sed 写错），补测试与改写后全部杀死。
- 真实渲染截图（vite mock + Edge）：桌面与窄屏的来源排行，窄屏第一版把地址挤成竖排，改成隐藏「网络」列、标签挂在地址下后重拍确认。
遗留与风险
- DEF-301 步骤里的「与 ip2region 运营商一致率」没测：本机没有 ip2region 的 xdb 文件，推到 DEF-305 的回放里（那时用生产数据）；features.json 里这一步已改写并注明。
- DEF-302 原标题里的 Tor 出口名单与 SubSieve 云 IP 库没做，拆成新的 DEF-307（未通过）。名字里没有机房词的国内托管商目前只能靠 ip2region 补。
- 运营商 IDC 子网（如 AS136958 UNICOM-GUANGZHOU-IDC）可能混有宽带用户，所以只给中等把握；enforce 国内机房封禁前必须过 DEF-305 的误判回放。
- 面板需要能出网访问 iptoasn.com，生产上首次拉取前来源都是 unknown（页面底栏会提示）。
- 未部署。
下一个：DEF-303（行为特征）、DEF-304（与现有用户画像的联合）、DEF-305（误判回放）、DEF-306（设施豁免）。

## 2026-10-30 P3 第二批：DEF-305 误判回放、DEF-306 设施豁免通过
做了什么
- 迁移 00074：`node_defense_auth_sources`（认证成功过的机房 / 扫描器类来源的前缀与归类，只有 10 列，没有用户、订阅、节点；最近一次出现后保留 30 天）、`node_defense_observation`（观察起点，只写一次）、`node_defense_exemptions`（人工豁免网段，库里 CHECK：IPv4 不比 /16 宽、IPv6 不比 /48 宽，可带到期时间）。
- 记录（`defense_replay.go`）：`IngestOnline` 成功后，对本批通过认证（有效 uid、在名单内）的来源按设备键（IPv4 /32、IPv6 /64）归类，只有 datacenter / scanner 类才落库，同来源次数累加、归类以最新为准；单批至多记 200 个新来源；记录失败不影响在线上报；观察起点在第一次收到认证上报时记下（不依赖有没有机房来源）。
- 回放与门禁：`DomesticDatacenterReplay` 列出最近 30 天认证成功过、落在国内机房的来源（未登记且高把握的排前面）和境外机房来源数；`DomesticDatacenterGate` 要求观察满 30 天，且这些来源全部被「自家服务器或人工豁免」覆盖。自动豁免不算覆盖：它只是运行期的保护，不代表有人看过。读不到数据一律不放行。
- 豁免（`defense_exempt.go`）：三种来源——自家服务器（服务器表里的公网 v4 / v6，实时推导，不入表）、人工（后台增删，需重新认证与幂等键，写审计 `node.defense_exemption.create / delete`，同时有效最多 500 条，备注 ≤ 200 字，最长一年）、自动（最近 7 天认证成功过的机房类来源，不续期就过期；扫描器类不自动豁免）。`FilterDenyPrefixes` 是规则编译必经的一步：候选封禁前缀与任一豁免重叠（包括候选更宽、把豁免段包含进去的情形）就整条剔掉并说明原因，读豁免失败返回错误，调用方必须放弃这次编译。
- 接口：`GET /v1/node-defense/replay`、`GET|POST /v1/node-defense/exemptions`、`DELETE /v1/node-defense/exemptions/:id`；前端新标签「节点防御 › 误判与豁免」：启用门禁卡（观察进度、未登记数、逐来源状态与一键「豁免」预填网段）、人工豁免表与新增 / 删除、自家服务器列表。
验证
- 面板：单元（前缀校验含 v4 映射、私网、过宽，来源前缀与设备键同口径，豁免比对优先级与重叠）+ PG 集成 12 个（创建的校验与审计与记操作人、条数上限与到期不占名额、删除审计与 404、库层 CHECK 拒绝过宽网段、过滤的各种组合与「保留的前缀永不与豁免重叠」性质、总览、门禁的全部分支、真实 `IngestOnline` 记录 v4 / v6 /64 / 国内外 / 运营商不记 / 次数累加 / 观察起点只记一次、归类刷新、保留期清理）、handler 8 个；`panelfull.sh`（gofmt、vet、`go test ./...`）全过，gofmt 只剩既有的 `subscription/service/types.go`；`TestAuditActionsMatchFrontend` 通过（新动作与资源类型已进 `security/logic.ts`）；迁移往返测试通过。
- 变异检查 `docs/node-defense/mutate-exempt.sh`：39 个全部杀死（首轮 3 个存活：自动豁免只测了单地址没测被更宽候选包含、「还没开始观察」的原因文案被后一条原因掩盖、归类刷新没测；都补了测试）。
- 前端：`exempt.test.ts` 6 个、`mock-admin-defense-exempt.test.ts` 5 个（镜像 Go 的校验、重新认证、幂等重放、重复网段、审计、删除 204 与 404）；tsc 两套通过。真实渲染（vite mock + Edge）：桌面 1440 与窄屏 390 看了整页、新增弹窗与「IPv4 太宽」的字段错误；窄屏第一版把人工豁免的网段从斜杠处折行、备注与「已失效」标签挤占有效期列，改成网段不折行、备注挂在网段下、失效只用淡色文字后重拍确认；并用脚本走通「预填 → 登记 → 回放变为已登记 → 删除」。
遗留与风险
- Komari 目前没有自动同步：面板连不到 Komari，自家服务器之外的基础设施（面板出口、探针、独立中转）要管理员从 Komari 资产里抄地址做人工豁免。是否做导入由用户定。
- 门禁函数已就绪，但「封国内机房」策略与规则编译（DEF-406、DEF-405）还没写，所以现在没有任何地方真的去调 `FilterDenyPrefixes` 与 `DomesticDatacenterGate`；DEF-406 的步骤里已加上这两条必须接入。
- 回放只记「通过认证」的来源：从未成功连上的真用户（新用户、被误挡后换网络）看不到，这个盲区靠观察期与 monitor 档位兜。
- 只有上线之后才开始记，观察期要等满 30 天，现在没有部署，所以生产上还没有数据。
- 未部署。
下一个：DEF-303（行为特征）、DEF-304（联合画像）；之后进入 P4（签名规则包、熔断、L4/L5、决策引擎）。

## 2026-10-30 P3 第三批：DEF-303 行为特征、DEF-304 联合画像通过
做了什么
- 新包 `panel/internal/pkg/defprofile`（纯计算）：从一个来源的小时汇总提取特征——场景组合、每小时峰值、连续活跃小时数、出现天数、一天里有活动的钟点数（不像真人作息）、涉及服务器数、最高级别、认证成功小时数——再加上入站数、网络归类与面板侧佐证，得出 0–100 分和档位（low / watch / elevated / high / severe，仅建议）。每一分对应一条带短码的证据，分数等于证据之和（夹到 0–100）。阶梯类证据每类只取最高档。
- 联合画像：节点见过它认证成功 −60；同一 IPv4 在最近 30 天有 1–4 个账号用过面板（审计里用户身份的事件，不含管理员）−30，5 个以上按共享出口处理（留一条 0 分的说明，不降分）；IPv6 /64 来源对不上审计里的完整地址，不查。
- 面板侧佐证用一个窄接口 `LoginCorroboration`：node 只拿到「某 IP 上有几个账号」，拿不到账号 id；装配处用审计的 `TraceIPs` 适配（`app/defense_adapters.go`）。读失败、没装配都不报错，只是少一类佐证。
- `Service.ProfileSources` 批量读（两条 SQL 加一次审计查询，一次最多 200 个来源）；总览的来源排行每行带 `risk`；前端排行加「风险」列（窄屏挂在地址下面），点行弹窗列出全部证据，降风险的绿色标负。
验证
- `defprofile` 表驱动：5 条真实扫描轨迹（nmap 式多端口、masscan 式多服务器整天扫、慢速 loris、真用户输错一次、研究型扫描器）、每个阈值两侧、联合佐证、夹取与档位边界；PG 集成 5 个（多来源批量、IPv6 /64 与同段其它地址、30 天回看窗口、佐证失败 / 未装配、200 上限、总览带画像）；app 层 PG 测试用真实审计服务验证适配器（同账号不重复、管理员与匿名不算、v4 映射写法同键、窗口外为空）；handler 形状测试。`panelfull.sh` 见下一条提交说明。
- 变异检查 `docs/node-defense/mutate-profile.sh`：51 个全部杀死（首轮 12 个存活：各速率 / 钟点 / 入站阈值没有测边界、回看窗口没测、三个变异体自己编译不过；补了阈值边界表与窗口测试、改写变异体）。
- 前端：schema、画像措辞与证据排序单测、mock 的画像分数 = 证据之和且档位一致的断言；真实渲染桌面 1440 与窄屏 390 看了排行、详情弹窗（含降分证据）；窄屏第一版的「最近」列被挤成两行，改为只在桌面不折行。
遗留与风险
- TLS 指纹归 DEF-601；源端口规律节点现在不上报，新增 DEF-308（要改 proto 与节点）。
- 节点信号里没有「用户」维度，「同一来源试探多个用户」只能用服务器数与入站数近似。
- 评分的分值与阈值是第一版经验值，没有真实流量标定；P4 决策引擎接入前不会据此处置。要等生产有数据后用回放校准，已记入待验证清单。
- 未部署。
下一个：DEF-307（Tor / 开放代理 / 云 IP 名单），然后 P4。

## 2026-10-31 P4：DEF-401~406 规则下发、节点执行、决策引擎、国内机房策略通过
做了什么
- 共享包 `nodeapi/defrules`（DEF-401/402）：规则包是带 SHA-256 尾部的版本化整包快照，面板用 Ed25519 签名（域分隔，节点首次收到时钉住公钥）；上限 4 MiB / 10 万条，TTL 1 分钟到 30 天，前缀不宽于 IPv4 /8、IPv6 /16，严格解码（多余字节、重复、越界一律拒）。匹配器是按位的前缀树，v4/v6 分开，同一前缀的 L4 与 L5 同时存在，查询 0 分配。`Reason` 最高位 `ReasonObserve` 表示这条只观察（monitor），不论级别开关。
- 节点执行（DEF-403/404，`pdnd/kernel/defense_rules.go`）：收到新包先验签与哈希，再过熔断（命中数 ×200 超过最近认证来源数就整包拒收并报警）；通过后原子替换，任何失败都等于「没有规则」。执行点在 accept 之后、握手之前；已认证来源、回环 / 私网 / 链路本地 / 组播 / 未指定地址与配置的 `never_block`（最多 256 条）永不丢，UDP 不丢；各级 off / monitor / enforce 独立，同级时执行规则压过只观察规则，高级别压过低级别。proto 新增 DefenseStats 六个规则计数与 DefenseRules.public_key。
- 面板（迁移 00075）：规则表（L4 ≤24h、L5 ≤30d；自动只到 L4，L5 只能由人确认，提议 7 天不确认作废；手工建的立刻生效）、策略表（`cn_datacenter`，off / monitor / enforce，切 enforce 要过 `DomesticDatacenterGate`，任何修改要写原因 + 重新认证 + 审计）、签名密钥（主密钥封存）、规则包表（序号单调）。编译 = 显式规则 + 策略前缀（ASN 表展开，豁免整段切掉）；每个候选前缀都过 `FilterDenyPrefixes`，读豁免失败整次放弃、旧包保留；内容哈希相同且 6 小时内发过就不重发；变了才推进配置纪元，由会话的 `SessionResponse.defense_rules` 下发给 defense_v1 节点。定时任务 `node:defense_publish`（1 分钟）、`node:defense_decide`（5 分钟）。
- 决策引擎（DEF-405，`defprofile.Decide` 纯函数 + `DecideDefense`）：只有评分进 severe 才动；固网 / 移动 / 教育网这类共享出口与内网不自动处置；L4 有效期按这个来源 30 天内被封次数 10 分钟 → 1 小时 → 24 小时；封过 3 次以上再提议 L5。限额：总开关或 L4 关了就不跑、窗口内事件不足 20 条不画像、一轮最多新建 50 条、在途规则总数 2000、与豁免重叠的跳过；先封分数高的。
- 策略编译（DEF-406）：真实 iptoasn 数据上「国内机房、高把握」展开 1259 条前缀（IPv4 1024、IPv6 235），拆分后 1261 条，离 6 万条上限很远；中等把握的机房（运营商 IDC 子网等）不进策略，留给人看。
- 后台「节点防御 › 拦截规则」：规则包摘要、策略卡（模式、启用门禁原因、改模式弹窗）、待确认的 L5 提议（确认可改时长、驳回）、规则表（新增、撤销）、每台节点的规则同步状态与「已丢弃 / 本来会丢」；前端 mock 镜像 Go 的校验、重新认证、幂等与审计。
验证
- `nodeapi/defrules`：表驱动 + 属性测试 + fuzz；变异 `mutate-defrules.sh` 46 个全杀。实测：10 万条前缀常驻约 10 MB、单次查询约 167 ns、0 分配。
- 节点：kernel / node 测试（钉公钥、拒收、熔断、执行点、永不丢名单的各类地址、IPv6 /64、最高级别、只观察、accept 循环、统计、配置、分配、已认证来源过期）；`mutate-pdndrules.sh` 58 个全杀；pdnd `-race` 全套通过。
- 面板：`ipintel.Table.Prefixes` 的按位属性测试（对着 /16 的位图逐地址核对）与边界；PG 集成（规则增删确认撤销、审计、策略闸门、编译签发的生命周期、豁免剔除与读失败放弃、决策的各道限额与排序、重犯升级与提议、配置纪元、列表窗口）；handler、任务、会话下发测试。变异 `mutate-rules-panel.sh` 109 个全杀（首轮 36 个存活或编译不过，补了编译细节、读豁免失败、最终核对、容量上限、哈希覆盖面、配置纪元、列表窗口、证据与排序等测试，另有 3 个等价变异经分析不列入）。`panelfull.sh` 全过，gofmt 只剩既有的 `subscription/service/types.go`。
- 前端：`rules.test.ts` 20 个、`mock-admin-defense-rules.test.ts` 6 个；tsc 两套、eslint、knip 干净；vitest 仅剩 5 个既有的与本批无关的失败。真实渲染（vite mock + Edge）：桌面 1440 与窄屏 390 看了整页、新增规则的字段错误、确认长期封禁弹窗、策略弹窗；窄屏第一版里「L4 临时丢弃」被逐字折行、待确认行被依据文字挤占，改成窄屏只显示「L4」并挂在状态下、依据改成被封次数后重拍确认；段落默认外边距把策略卡撑得很空，改成无外边距的块。
遗留与风险
- 未部署：香港、日本节点仍是守卫 v1（b4c5f463）；下发规则包需要节点先升级到带执行点的版本，部署要用户另行授权。
- 评分阈值、观察期、各级默认档位都是第一版经验值，没有真实流量标定；策略默认 monitor，只记账不丢连接。
- 真实数据只验证了展开数量，没有端到端灌入真实节点；压测与性能（DEF-804）按约定全部功能做完后统一做。
- ConfirmDefenseRule 里「已处理或已过期」的 Go 判断与 SQL WHERE 重复，属等价变异，保留作为双保险。
下一个：DEF-307（Tor / 开放代理 / 云 IP 名单）、DEF-308（源端口规律信号），然后 P5（端口扫描信号与 root helper）。

## 2026-10-31 P3 收尾：DEF-307 前缀名单（Tor 出口、云厂商地址段）通过
做了什么
- 三个名单：Tor 出口（官方 `check.torproject.org/torbulkexitlist`，一行一个地址）、AWS（`ip-ranges.json`）、Google Cloud（`cloud.json`）。沿用 ASN 表的做法：条件请求、严格解析（一行坏数据整份拒绝）、过宽的前缀拒绝（IPv4 不宽于 /8、IPv6 不宽于 /16，防一条 0.0.0.0/0 把所有人判成机房）、规模有下限、相对旧版缩水超限就保留旧版（云名单 30%，Tor 出口变化快放宽到 60%）、每个名单独立（一个源挂了不影响别的）、只留生效版与上一版，生效版读不出来或校验和不符时退回上一版。存取复用 `ip_intel_datasets / ip_intel_status` 两张表（按 source 区分），没有新迁移；存的是规范化文本，校验和是规范化明文的 SHA-256，所以源文件只是换了格式或顺序不会出新版。
- 分类接入：新增 `KindTor`（共享出口，不自动处置，只留给人和策略看），名单命中走 `Classify` 的两个新输入：Tor 出口排在扫描器之后、厂商机房之前（高把握，证据 `list:tor_exit`）；云名单命中在 AS 名和 ip2region 都没线索时判机房、中等把握（证据 `list:aws`），厂商名单与 ip2region 的判断优先。中等把握的机房不进「国内机房」策略，也不会触发自动 L4 以外的任何事。
- 定时任务 `node:iplists_refresh`（每 6 小时）；后台总览的来源排行底栏多一行名单状态（规模与最旧一份的更新时间；有名单失败、过期 72 小时、读不出来时只写问题），来源归类加「Tor 出口」标签与「名单命中」依据文字。总览接口多了 `ip_lists`（没有数据时为 `[]`）。
- 真实数据（2026-10-30）：AWS 原始 17754 条，合并后 v4 938 段、v6 2161 段；GCP 1135 条，合并后 v4 170 段、v6 17 段；Tor 出口 2071 条，合并后 v4 580 段、v6 378 段。下限按实测的三分之一上下定（Tor 300、AWS 1000、GCP 60）。
验证
- `ipintel`：解析（各格式、行尾注释、IPv4 映射、各种拒绝情形与上限边界）、前缀集合的属性测试（60 轮随机前缀对照朴素实现，Encode 再解析必须得到同一集合）、守卫边界、分类优先级；真实文件冒烟 `IPLIST_REAL_DIR=… go test -run TestRealListFilesSmoke -v`。
- service PG（本地 httptest 源）：拉取、服务、分类、304 与内容不变、只留两版、各种守卫、一个源挂了不影响别的、跟随另一个进程、退回上一版、校验和不符、过期标记、`fetchConditional` 的请求头与体积上限、生产名单配置钉死、第一次就太小、v6 缩水计入总数；handler 与任务测试；`panelfull.sh` 全过（gofmt 只剩既有的 `subscription/service/types.go`）。
- 变异检查 `docs/node-defense/mutate-lists.sh`：58 个全部杀死（首轮 9 个存活或编译不过：IPv4 映射的 CIDR 写法、无空格的行尾注释、混有好坏条目的 GCP 文件、第一次就太小没有旧版、v6 缩水、过期窗口用了常量本身、If-Modified-Since 没断言、两个变异体自己编译不过）。
- 前端：`listsNote`、证据文字、`tor` 标签的单测，mock 多了 Tor 与云名单来源和三个名单状态；tsc、eslint、knip 干净，vitest 仍只有既有的 5 个无关失败。真实渲染桌面与窄屏看了总览和来源详情；第一版两行状态挤在一行里连成一句，改成纵向排开后重拍确认；一天以上的更新时间显示日期而不是「10-29前」。
遗留与风险
- 官方 Tor 出口名单从这台机器访问不通（连接直接失败），只验证了同格式的镜像；生产面板能不能访问要部署后看状态页。网络不通时旧数据保持不动，状态页会显示失败次数。
- 「开放代理」没有可靠的免费名单来源，没有做；Tor 出口之外的匿名出口仍靠评分与人工规则。
- 名单只用于归类，不直接生成封禁规则；云名单只给中等把握，不进「国内机房」策略。
- 未部署。
下一个：DEF-308（源端口规律信号），然后 P5。

## 2026-10-31 P3 收尾：DEF-308 源端口规律信号通过
做了什么
- 协议：`DefenseBucket` 加三个可选字段（10–12）：相邻两次失败连接的源端口比较了几对、其中相同几对、只大了 1～4 几对。旧节点不报（全 0 = 没有采样），旧面板按 proto3 忽略。只记比较结果，不记端口号，每桶多 16 字节，不随连接数增长；UDP 来源可伪造不采样；多端口合成信号不重复采样。
- 节点：`kernel/defense_port.go` 的 `portTrack`，`agg.record` 末尾多一个端口参数，经 `core.DefenseBucket` 与 `node/defense_report.go` 进报告；隐私白名单测试同步放行这三项。
- 面板：入账不信任节点（n 个连接至多 n−1 对、same ≤ pairs、seq ≤ pairs−same，同键合并先各桶夹再相加），迁移 00076 给小时汇总加三列并带 `port_same + port_seq ≤ port_pairs` 的 CHECK；画像读小时汇总，固定端口（≥8 对且 ≥80% 相同，+15，`port_fixed`）与顺序递增（≥20 对且 ≥80%，+8，`port_sequential`，只在固定不成立时算）。顺序门槛更高、分值更小，因为 Windows 与部分 Linux 客户端重连时本来就是顺序递增，且认证成功过的来源照样 −60；测试里单独证明「只有端口规律加一项普通探测到不了 elevated」。
- 采样的是走完 TCP 握手后失败的连接；masscan / zmap 这类纯 SYN 扫描到不了 accept，要等 P5 的 nft 路径喂同样的摘要。证据文字由面板生成，前端只需 mock 多一条示例。
验证
- 节点：`TestPortTrackClassifiesSteps` 等 6 个（固定、步长 1/2/4/5、回退、端口 0 不打断链、65535、饱和、IPv6 /64 共链、UDP 与合成信号不采样），报告转换与 grpc 转换各 1 个。
- 面板：`TestMergePortSummaryIsClamped`（含合并溢出）、`TestPortSummaryReachesProfilePG`（两批累加、画像证据、旧节点全 0 不加分）、`TestHourlyPortConstraintPG`、`TestPortPatternThresholds`（门槛两侧）、`TestPortPatternVectors`（masscan 式、zmap 式、逐连接扫描器、普通客户端、共享出口）。
- 变异检查 `docs/node-defense/mutate-ports.sh` 68 个全杀死（首轮 7 个存活：合并时的各桶先夹、seq 累加没有被两个小时的用例覆盖，补了用例；一个「same 对齐」是冗余代码，删掉；一个变异体本身写坏了）。
- 前端：mock 里 `192.0.2.171` 多一条 `port_sequential`（分数 25 → 33，仍是「留意」），桌面与窄屏真实渲染看了来源详情；tsc、eslint、vitest 相关用例通过。
遗留与风险
- 阈值（8 / 20 对、80%、+15 / +8）是第一版经验值，没有真实流量标定。
- 如果漏斗对同一个连接重复上报，固定端口比例会虚高；目前确认失败只经 `reportAdapterConnErrorAddr` 发一处。
- 未部署；先部署面板再部署节点。
下一个：P5（端口扫描信号：先做 DEF-501 方案对比，root helper 与安装器需要用户授权）。

## 2026-10-31 P5 第一部分：DEF-501 方案对比、DEF-502 root 助手通过
做了什么
- DEF-501：在 WSL 实验室（veth 对 + 独立网络命名空间）用 nmap 与 masscan 对比 nft 动态集合（prerouting 优先级 −300）与 NFLOG 两条路；结论、数字、参数、局限写在 `ADR-001-port-scan-detection.md`，脚本在 `docs/node-defense/lab/portscan-lab*.sh`。决定走 nft 动态集合：内核里直接判，不拷包到用户态；NFLOG 在高扫描速率下要付出用户态收包的 CPU。
- DEF-502：新包 `pdnd/fwhelper` 加子命令 `pandora-native defense-apply`。主进程没有 CAP_NET_ADMIN，只写 `/var/lib/pandora-native/defense/rules.json`（严格的固定格式 JSON，不是 nft 语法）；root 助手由 path 单元（PathChanged）和 60 秒 timer 触发，校验 → 渲染 nft 脚本 → `nft -c` 预检 → 一个事务应用；表丢了就退回 `last-good.json`。助手写 `status.json` 与 `scanners.json`（被标记的来源与计数），都是 0644，节点只读。
- 规则语义：表 `inet pandora_defense`；顺序是放行名单 → 封禁集合（只拦 SYN）→ 扫描者集合 → 检测（只数发往「没人监听的端口」的 SYN，快 10/秒突发 20、慢 20/分突发 20，超限的源进扫描者集合，默认 600 秒）；IPv6 以 /64 为键；观察模式只标记不丢包。封禁项用绝对到期时间 `expires_unix`，编译时转剩余 TTL、跳过已过期、上限 30 天；嵌套前缀拆成互不相交（TTL 长者优先），元素总数上限 40 万。前缀下限 IPv4 /8、IPv6 /16；端口 4096、放行名单 8192、封禁 20 万。
- 单元加固：只允许 AF_NETLINK，能力集只有 CAP_NET_ADMIN 与 CAP_DAC_OVERRIDE，ProtectSystem=strict，只写 `/var/lib/pandora-native/defense` 与自己的 StateDirectory（0700），`StartLimitIntervalSec=0`，`SystemCallFilter=@system-service`；不能 PrivateNetwork（要改宿主的表）。`systemd-analyze security` 暴露度 2.1 OK。
验证
- `go test ./fwhelper -race` 通过，含在新网络命名空间里跑的真 nft 用例（root 才不跳过）；根包的子命令与单元文件测试通过。
- 真 systemd 端到端 `docs/node-defense/lab/defense-helper-e2e.sh`（root、WSL）：装三个单元，写规则看到应用；换版本号再写；写 `0.0.0.0/0` 被拒、状态里留错误且表不变；手工删表后下一轮从 last-good 恢复；结束时清理。
- 变异检查 `docs/node-defense/mutate-fwhelper.sh` 108 个全杀死（root 下；首轮 3 个存活：放行名单上限边界、静默退出忽略 last-good、表头跳过多余代码，补用例或删代码）。
遗留与风险
- 只在 IPv4 + veth 实验室测过，数字是相对值；conntrack 的影响没测；慢速与分布式扫描节点这一层抓不到（交给面板的联合画像）。
- 单元文件还没进安装器（DEF-504），节点也还不写规则文件（DEF-503）；未部署。
下一个：DEF-503（节点写规则文件、读扫描者摘要并上报，面板把端口扫描签名直接判 L4）；DEF-504 要用户授权与一台一次性机器。

## 2026-10-31 P5 第二部分：DEF-503 节点接入内核层、面板直判 L4 通过
做了什么
- 节点桥接 `kernel/defense_fw.go`（纯计算）与 `defense_fw_run.go`（循环与文件读写）：把本机配置、各面板 L4/L5 规则表、认证成功过的来源、自己在服务的 TCP 端口合成助手的规则文件，内容变化才原子写（0600，最短间隔 15 秒）；读助手的状态与扫描者快照，新被标记的来源发一条 `syn_scan` 信号（权重 30，一次到 L2）。开关只看本机 `defense.json` 的 `kernel_fw.enabled`，缺省关。映射：L4 enforce 才会丢，monitor 只标记；deny 只收 L4/L5 级且该级是 enforce、非只观察、未过期的条目；never-block 先放内网/本机、本机配置，再放认证成功过的来源。关闭时写 `enabled:false` 让助手拆表；节点退出不拆表。
- 助手改动：放行名单（never-block）不再设前缀宽度下限（放得再宽也只会少丢；`fc00::/7` 比 deny 的 /16 下限宽）；deny 的下限不变。
- 协议：`DefenseScenario` 追加 `SYN_SCAN = 11`；`nodeapi/defrules.Table.Entries(now)` 供节点枚举未过期规则。
- 面板：场景名对照加 `syn_scan`；画像里有 `syn_scan` 记 80 分（单独就到 severe，自动 L4 的门槛），认证过的 −60 与面板登录 −30 照旧能把它拉回；决策引擎的候选筛选对含 `syn_scan` 的来源不再要求「窗口内至少 20 条事件」；共享出口类网络仍由原有规则拦下不自动处置。前端只加了场景标签与 mock 一条示例。
- 补了一个本来该有的守卫：`grpc/defense_scenarios_test.go` 把线格式枚举、面板名字对照、画像常量三方对齐（`defense_overview.go` 的注释里一直写着有这个测试，实际没有）。
验证
- 节点：`defense_fw_test.go`（规则合成各分支：开关与级别映射、deny 过滤、never-block 顺序与上限、端口、确定性；运行循环：不写、只在变化时写、最短间隔、关闭拆表、重启后遗留文件、写失败只记一次并留不下临时文件、快照新鲜度与去重与坏输入、助手失败只记一次、panic 不外抛）。
- 真内核端到端 `TestKernelFirewallEndToEnd`（root、新网络命名空间）：来自第二个来源的扫描被标记、桥接发 `syn_scan`、之后它连服务端口与宿主上的 ssh 类端口都被丢；同机的新用户、宿主上节点不知道的服务、认证过的用户、本机回环都不受影响（连服务端口 120 次也不会被当成扫描）；面板 L4 规则下发后丢、撤掉后恢复；规则覆盖认证过的用户与 127.0.0.0/8 时他们仍放行；只观察与 monitor 级别不进内核；关闭后表被删。
- 面板：`TestSynScanAloneIsSevere` 等（画像）、`TestSynScanTriggersL4WithoutEventThresholdPG`（真 PG：单次 syn_scan 建 L4，认证过的与别的场景的一次事件都不建）、`TestDefenseScenarioNamesMatchWire` / `TestProfileScenarioConstantsMatchWire`。
- 变异检查 `docs/node-defense/mutate-fwbridge.sh` 58 个全杀死（首轮 10 个：1 个是冗余代码，删掉；4 个补了用例——L3 enforce 的条目、同起点不同长度条目的排序、写失败不留临时文件、回环放行；快照大小上限那条一开始被「同一份快照」的跳过挡住，改了测试的时间戳；其余是变异体本身写坏或语义等价）。`mutate-fwhelper.sh` 因 never-block 规则变化重跑。
- 前端：`syn_scan` 来源在桌面与窄屏真实渲染里看了详情（+80 内核层判定为端口扫描、+10 海外机房，极高），tsc、eslint、vitest 通过。
遗留与风险
- 来源伪造：攻击者可以伪造受害者的源地址向没监听的端口发 SYN，把受害者的新连接在内核里丢 10 分钟（标记 TTL）。认证成功过的来源已在内核 never-block 里，所以只影响没认证过的新用户；监视模式只标记不丢；TTL 与「认证过的豁免」是缓解，没有根治（SYN cookie 一类的做法不在本阶段）。
- 认证成功过的来源超过 8192 个时，多出来的在内核里没有豁免（排序后截断）；进程内的豁免不受影响。
- 节点不展示助手的状态与内核层计数（原给诊断用的 `FirewallStatsNow` 因没有调用方已删，11-09），面板里没有「这台节点的内核层有没有在工作」，留给 DEF-701。
- 未部署；先部署面板再部署节点；节点要同时装助手的三个单元并在 `defense.json` 里打开 `kernel_fw`（DEF-504 的安装器集成）。
下一个：DEF-504（安装器集成，需要用户授权与一台可丢弃的机器，先查 Komari）；在此之前不再有不需要授权的 P5 工作，可以转 P6（DEF-601 ClientHello 指纹、DEF-602 外部情报灰名单）。

## 2026-10-31 P5 第三部分：DEF-504 安装器集成通过（真节点部署未做）
做了什么
- 面板安装脚本模板（`pdnd_install.sh.tmpl`）：`--kernel-defense` 才装内核层防御（缺省不装，缺 nft 在接入面板消耗令牌之前就拒绝）；装三个单元（heredoc 与 `pdnd/release/pandora-native-defense.*` 逐行一致，面板测试钉住）、建规则目录（pandora:pandora 0750）、在 `defense.json` 里打开 `kernel_fw`（只改安装器自己写的那一段，管理员手写的不碰只提示）；已装过的机器重跑安装命令自动刷新单元、不碰配置；`--uninstall-kernel-defense`（不需要面板参数）：先关 kernel_fw 等节点把规则文件写成关闭让助手拆表，再停并删单元、兜底删表、清状态目录，可重复执行，节点服务不动。
- 发布：`build.sh` 把三个模板复制进发布目录并在 manifest 的 `templates` 里记哈希，`verify.sh` 校验（三个都列才校验、都不列只提示、列一部分算残缺）；助手本身是 `pandora-native defense-apply`，哈希已含在二进制制品里。
验证
- 面板测试（`pdnd_install_defense_test.go`）：参数（缺省 / 显式 / 顺序 / 卸载不需要面板参数 / 装与卸互斥 / 缺令牌）、三个单元与发布包逐行一致、`pandora_set_kernel_fw` 的 9 组场景（新建、空对象、保留原有键、重复打开不变、开关往返、手写的不碰、关闭不凭空建文件、0640）、按需暂存与提交（缺省什么都不留 / 显式装三个并建目录打开 kernel_fw / 已装过刷新但不改配置）、nft 检查在接入之前。变异检查 `docs/node-defense/mutate-installer.sh` 26 个全杀死（首轮 defense.json 权限那条存活，补了断言）。
- 发布脚本：`build_toolchain_mock_test.sh` 加了模板进发布包、哈希、篡改任一模板 / 缺文件 / 少列 / 哈希错 / 哈希被清空都失败、旧版无 templates 通过的检查，Git Bash 与 WSL 上都通过。
- 真 systemd 演练 `docs/node-defense/lab/installer-defense-e2e.sh`（本机 WSL，一次性）：缺省安装不留痕迹；打开后三个单元在运行、规则目录与 defense.json 正确、助手真的把规则应用进内核；重装幂等（单元内容、defense.json、内核表都不变）；卸载后单元、表、目录都没了、kernel_fw 为 false、节点二进制保留，第二次卸载也成功；清理后与装之前的文件、用户、nft、systemd 状态完全一致。
遗留与风险
- 只在本机 WSL（Ubuntu 24.04）上演练，没有在真实的 VPS 上跑过：发行版差异（没有 nftables 包、旧内核缺动态集合支持、firewalld / ufw 管着 nft、非 systemd）、已有 `sysctl` 与别的防火墙交互都没验证。要在真机上演练需要用户授权并先查 Komari 选一台一次性的机器。
- 卸载时「等节点把规则文件改成关闭」的等待分支（节点在运行）没有在演练里走到（演练里节点没起），逻辑简单但没跑过；超时 30 秒后照常往下删，结果仍然正确（只是内核里的表靠兜底的 `nft delete table` 拆掉）。
- 面板后台的「安装命令」没有给 `--kernel-defense` 的入口；要装得手工在命令末尾加参数（DEF-701 再决定要不要做成开关）。
下一个：P5 全部完成。接下来是 P6（DEF-601 ClientHello 指纹、DEF-602 外部情报灰名单）；真机部署演练要用户授权。

## 2026-10-31 P6 第一部分：DEF-601 ClientHello 指纹通过（未部署）
做了什么
- 新包 `pdnd/internal/tlsfp`：纯解析与哈希（无 I/O、输入不可信，截断与位翻转不会 panic）。`ParseRecord` / `ParseHandshake` 解出 ClientHello，`JA4()` 给 FoxIO 的 JA4（GREASE 忽略，套件与扩展先排序再哈希，所以 Chrome 每次打乱扩展顺序不影响指纹）。`FromClientHelloInfo` 用标准库已解析的 `ClientHelloInfo` 还原同一份指纹（TLS 入站拿不到原始字节）。
- 分类 `Classify`：只认两类。一是 nmap 7.94 真实探测向量里形状规则漏掉的 4 个 JA4（`knownScanners`）；二是两条形状规则——无 SNI 无 ALPN 且套件 ≥40、扩展 ≤3 的套件枚举；协商上限 ≤TLS 1.1 的无 SNI 无 ALPN hello。原则是宁可漏掉，不能把真实用户当扫描器。
- 向量用 `docs/node-defense/lab/capture-scanner-hello.sh` 在 WSL 实验室抓：nmap 31 个 ClientHello（枚举 29、证书 2），curl 8.5、openssl 3.0 的 TLS1.3 与 TLS1.2。masscan 连上后不发 ClientHello，抓不到 TLS 指纹，文档里写明，靠内核层端口扫描判定。
- 接线：`reality.Config.OnClientHello`（`readClientHello` 解出 hello 后、版本协商之前，所以只会说 TLS ≤1.1 的探测也看得到；`Clone` 带上它）；TLS 入站在 `withInboundWebALPN` 返回的配置里把 `withHelloObserver` 挂在 `GetConfigForClient` 前面，原有回调照常链式执行。命中发新场景 `scanner_fp`（编号 12，权重 15：单次不限制来源，第二次到 L2）。防御总开关关闭时不解析不计数。
- 协议与面板：`DEFENSE_SCENARIO_SCANNER_FP = 12`；面板场景名对照、画像常量 `ScenarioScannerFP`、画像评分 25 分（`scannerFPPoints`，证据 `scanner_fp`，单独只到 watch，次数不放大分值）；前端标签「扫描工具指纹」与 mock（203.0.113.200）。
验证
- tlsfp：JA4 与 Chrome 公布的套件哈希 `8daaf6152771` 和完整指纹 `t13d1516h2_8daaf6152771_02713d6af862` 一致；各种边界（无扩展块、GREASE、计数封顶 99、ALPN 首尾字符、supported_versions 取最高、重复扩展取第一个、各类坏输入的错误分类）；截断与位翻转不 panic，另有 fuzz 目标；标准库视图与原始字节解析逐预设一致。
- 误判：utls 的 11 种客户端预设（Chrome/Firefox/Safari/iOS/Edge/360/QQ/Android OkHttp/随机化）各握手 25 次、带与不带 SNI，加 Go 标准库客户端与 curl/openssl 向量，全部不被判成扫描器；nmap 的 31 个向量全部被认出；`knownScanners` 表里每一项都必须是形状规则漏掉的（多余或漏列都失败）。
- 内核集成（真实入站）：trojan TLS 入站与 REALITY 监听器上 nmap 向量全部触发信号（TLS 入站上 7 个 SSLv3 向量被标准库在回调之前拒掉，只留 `tls_garbage`；REALITY 入站 29 个全部看得到）；真实客户端预设与 Go 客户端握手完成且零信号，观测恰好每个 hello 一次；总开关关闭时零信号零解析；带正确 SNI 的 Chrome 指纹被 REALITY 拒掉但不是 scanner_fp。
- 变异检查 `docs/node-defense/mutate-fp.sh` 82 个全杀死（首轮 8 个：4 个变异体写坏、1 个等价（计数封顶 98 与 99 对 120 个套件等价，改成 100）、3 个补了用例——奇数字节套件列表、观测门控、套件枚举）。
- 门禁：pdnd `-race` 全量、面板全量（gofmt 只标出已有的 `subscription/service/types.go`）、nodeapi、前端 tsc 与 eslint 与防御 vitest；桌面与窄屏真实渲染（来源详情里「+25 ClientHello 指纹与已知扫描工具（如 nmap）一致」，无页面错误）。
遗留与风险
- 指纹库只有 nmap：zgrab2、sslscan、testssl、nuclei、shodan / censys 探针都没抓到向量，识别靠两条形状规则兜底，漏掉多少未知。
- 形状规则里「协商上限 ≤TLS 1.1 且无 SNI 无 ALPN」在真实流量里的误判率没量过（极老设备、部分 IoT 固件）；单次只加 15 分不限制来源，影响有限。
- REALITY 的 `OnClientHello` 在持有镜像锁时调用，回调目前很快，以后往里加慢操作会拖慢握手。每个握手多一次 JA4（两次 SHA-256）与一个原子计数，压测阶段（DEF-804）量。
- 未部署；先部署面板再部署节点（旧面板对编号 12 显示成 `scenario_12`，不报错）。
下一个：DEF-602（外部情报灰名单）。

## 2026-10-31 P6 第二部分：DEF-602 外部情报灰名单通过（未部署）
做了什么
- 目标：把公开扫描器 / 滥用名单和 CrowdSec 的决定变成「来源在节点上被放到 L2 / L3」，**只降级、不封禁**。外部情报会混进共享出口的误报，所以硬上限是 L3，在三处各守一次：`crowdsec.Map`（映射结果只有 L2 / L3）、`defrules` 编码校验（Grey 规则级别只能是 2 / 3，TTL ≤24h）、节点执行（只抬来源守卫的分数，不返回丢弃）。
- 线格式：规则操作新增 `Grey=3`。节点的规则表把灰名单与丢弃规则分开存、分开查（`Table.Grey()` 与 `Current()`），更长前缀的灰名单条目遮不住更短前缀的丢弃规则；熔断只看丢弃集合；`Entries()`（给内核层）只含丢弃规则，灰名单永远进不了内核丢弃集合。
- 节点执行 `kernel/defense_grey.go`：accept 之后在丢弃规则之后查一次灰名单，命中的来源把分数抬到该级门槛（`seedFloor`，只抬不降、不累加），之后全走已有的 L2 / L3 逻辑——只限制未认证连接、认证成功过的来源免限、半衰期回落、各级开关 off / monitor / enforce、never-block 与总开关都照常生效。带只观察位的规则只计数（`wouldGrey`）。多个面板同时命中取最高级，同级时真处置压过只观察。没命中的热路径不分配。
- 面板：迁移 00077 给策略表加键 `greylist`（缺省 off）。`pkg/crowdsec` 是 LAPI 拦截器客户端（`GET /v1/decisions/stream`，请求头 `X-Api-Key`，响应字节与条数有上限，错误不带密钥）和内存集合（容量 10 万，到期 24h 封顶，同前缀合并取高级别）。`node/service/defense_greylist.go` 收集候选（公开名单按配置顺序 + CrowdSec 决定，同前缀留高级别，IPv4 /16、IPv6 /32 为下限，内网 / 非全局地址忽略，单包最多 3 万条，超出按级别与名单顺序截断并提示）、过豁免（自家服务器、人工豁免、最近认证成功的来源）、按策略模式编译（monitor 带只观察位），规则 id 从 `2<<40` 起，TTL 12h，每次编译重新断言。规则包去重的哈希含模式、前缀、级别与原因，所以名单级别或模式变了不会漏出新包。
- 配置：`defense.greylist.lists`（名称 / https 地址 / 级别 2 或 3，最多 8 个）写在配置文件里；CrowdSec 的 `defense.greylist.crowdsec.url` 在配置文件，拦截器密钥只能走环境变量 `PANDORA_DEFENSE_GREYLIST_CROWDSEC_API_KEY`（或 `_FILE`），写进配置文件会被拒。后台任务 `node:crowdsec_sync` 每分钟拉一次（第一次、出错后、每 6 小时用 `startup=true` 拿全量，失败不清空已有集合）。策略开关走已有的 `PUT /v1/node-defense/policy`（请求体加 `key: "greylist"`，缺省仍是国内机房策略），重新认证 + 原因 + 审计，切 enforce 不需要误判回放闸门。
验证
- 单元与集成：defrules（往返、范围校验、与丢弃规则分存、增量与快照、熔断不看灰名单、编码大小估算精确）；kernel（升级到 L2 / L3 但不丢连接、反复连接不越抬越高、不压低更高的分数、认证成功过 / never-block / 级别 off / 总开关关闭都不动、守卫熄火不动、只观察、多面板取最高、握手并发被限制、不进内核丢弃集合、热路径零分配、`seedFloor` 直接调用与 panic 放行，`-race`）；crowdsec（映射表用例、随机输入下级别永远 ≤L3 且前缀不过宽、集合容量 / 合并 / 排序、客户端请求形状、错误不泄露密钥、上限边界）；面板服务 PG 测试（缺省 off 不出灰名单、enforce 的级别 / 原因 / 字段、monitor 只观察、豁免与内网 / 过宽剔除、名单缩水守卫、不影响 Tor / 云分类、CrowdSec 同步序列与失败不清空、任何输入都不产出 L4+、上限截断与顺序、去重不丢更新、策略更新审计、配置校验边界）；handler（策略键校验）、config（缺省、yaml 与环境变量、密钥写进文件被拒、不进格式化输出）、task（周期任务）、迁移往返。
- 变异检查 `docs/node-defense/mutate-greylist.sh` 158 个全杀死（首轮 46 个存活或写坏：补了编码大小估算、`seedFloor` 直接测试、候选收集 / 合并 / 排序 / 上限 / 下限边界、编译直接调用、配置装入、同步返回值、规则包去重、状态页过滤、响应字节与条数上限边界；4 个写坏的变异体重写；2 个等价的不放，原因写在脚本头；`MaxRemaining` 原来是没用上的常量，现在真的用来给映射结果封顶；4in6 的负数检查多余，删掉）。
- 门禁：pdnd `-race` 全量（`fwhelper.TestListeningTCPPortsRealProc` 全量并行时偶发失败、单跑通过，与本改动无关）、面板全量（gofmt 只标出已有的 `subscription/service/types.go`）、nodeapi、迁移往返。
遗留与风险
- 没有对着真实的 CrowdSec LAPI 跑过，客户端只对照文档与假服务测过；真机验证要先在一台机器上装 CrowdSec 并取拦截器密钥。
- 旧版节点不认识 `Grey` 操作，会把整个规则包拒收：必须先把节点都升级，再把策略开到 monitor（节点只数「本来会降级」），观察后才 enforce。
- CrowdSec 社区黑名单（CAPI）里有共享出口的误报，所以最高只到 L3，且认证成功过的来源、自家服务器、人工豁免都不受影响；真实流量里的误降级率没量过。
- 后台页面还没有灰名单的开关和状态（DEF-701）；现在只能通过接口开关。`UseGreylist` 的 CrowdSec 客户端允许内网地址（LAPI 通常在本机），公开名单只收 https。
- 未部署；顺序是面板（迁移 00077）→ 节点 → 再开策略。
下一个：P7（DEF-701 后台页面：规则管理、灰名单与内核层状态、`--kernel-defense` 安装开关；DEF-702 告警与运行手册）。

## 2026-10-31 P7 第一部分：DEF-701 灰名单后台页与计数（未部署，DEF-701 其余部分未做）
做了什么
- 节点灰名单计数上报端到端：proto `DefenseStats.grey_applied = 20`、`would_grey = 21` → 节点内核（`greyApplied` / `wouldGrey`）→ `node_defense_status`（迁移 00078，Down 可逆）→ 面板落库（超 int64 夹住）→ 规则页节点列表。
- `GET /v1/node-defense/rules` 增加 `greylist`（策略模式与修订、规则包里的灰名单条数、每个公开名单的拉取状态、CrowdSec 条数 / 丢弃数 / 最近同步 / 最近错误，不含密钥）；策略接口按 `key` 区分国内机房与灰名单。
- 后台「节点防御 › 拦截规则」新增「外部情报灰名单」卡片（模式标签、摘要、CrowdSec 状态、名单状态表）、节点表新列「灰名单 降级 / 本来会降级」、共用的策略弹窗（灰名单模式下提示先升级节点；每次写都要重新认证并写原因进审计）；规则原因标签补上「公开扫描器名单 / CrowdSec 决定」。
验证
- Go：节点上报字段透传（kernel / node 单测）、落库往返与超大值夹住（PG）、规则页 DTO 形状（含空数据 `[]`、非 UTC 时间输出 Z、条数不为负）、变异检查 `mutate-greylist.sh` 现 170 个全杀死（新增 12 个计数与 DTO 变异体，首轮 2 个存活后补了断言）。
- 前端：vitest（`rules.test.ts` 新增策略键、摘要、名单与 CrowdSec 健康度边界（10 分钟整）、计数格式；`mock-admin-defense-rules.test.ts` 新增灰名单策略与校验、总数口径）、tsc、eslint、knip 干净；全量 vitest 仍只有已知的 5 个无关失败（marketing 日期 1 个、门户叫法 4 个）。
- 真实渲染：本地 vite（admin mock）里，Edge 无头截图浅色 / 深色 × 桌面 1440 / 窄屏 390，页面无水平溢出、无页面错误；弹窗里不写原因提交出现字段错误，写原因保存后卡片模式变为「强制执行」、摘要与节点列随之更新。窄屏下节点表沿用既有的隐藏次要列规则，灰名单计数列在窄屏不显示。
遗留与风险
- DEF-701 还没做的：内核层状态（fwhelper / nft 表是否在运行、端口扫描信号）在后台页没有展示；安装命令没有 `--kernel-defense` 开关；来源详情里还没有「被灰名单命中」的标记；用户详情的防御视图没做。
- 灰名单计数是节点自启动以来的累计值，节点重启会清零；页面不画趋势。
- 未部署；顺序是面板（迁移 00077、00078）→ 节点 → 再开策略。
下一个：DEF-701 剩余（内核层状态、安装开关）与 DEF-702（告警、运行手册）。

补充（同日）：安装命令的内核层防御开关
- 后台「安装 agent」弹窗加了「同时启用内核层防御（可选）」复选框：勾上后展示与复制的命令末尾追加 `--kernel-defense`（纯前端 `installCommandWith`，只认末尾独立参数，令牌里碰巧有这个词不受影响），缺省不勾、不改服务端签发的命令。说明文字写明需要 nft、可用 `--uninstall-kernel-defense` 卸载。
- 验证：vitest（追加 / 去掉 / 幂等 / 令牌里含该词 / 末尾换行）；真实渲染浅色 / 深色 × 桌面 / 窄屏，勾选前后命令末尾、复制到剪贴板的内容与显示一致，无页面错误。
- 仍未做：后台页展示内核层状态（助手与 nft 表是否在运行、端口扫描信号）需要节点上报助手状态，当前协议里没有，要做得先加字段，留到下一步评估。

## 2026-10-31 P7 第二部分：DEF-702 节点防御告警与运行手册（未部署）
做了什么
- 新模板 `admin.defense_alert`（迁移 00079，种子与 `registry.go` 逐字一致，`TestSeedTemplatesMatchRegistry` 守着）+ notify 的 `NotifyAdminsDefense`：变量 title / server / detail / advice，各自按字数截断（60 / 80 / 300 / 300，不拆多字节字符），去重键 `defense:<Key>`，不关某个用户，没有后台开关（配了管理员群组就发）。
- 评估 `service/defense_alerts.go` + 定时任务 `node:defense_alerts` 每分钟：四类告警——断路器触发、节点拒收规则包（扣掉断路器拦下的，不出负数）、防御层熄火、来源事件激增（上一整点小时 ≥1000 条且 ≥ 前 24 小时每小时平均的 10 倍；平均为 0 时只看绝对下限；前 24 小时至少 6 个有数据的小时才评估）。上报超过 15 分钟没更新的节点视为失联，前三条不再触发。判定是纯函数，`EvaluateDefenseAlerts` 负责读库（`node_defense_status` 与新的 `DefenseHourlyTotals` 查询）与逐条发送；一条失败不挡其他条，返回第一个错误；没装配发送出口时什么都不做。
- 去重键含服务器、节点启动 id 与累计数（激增含小时）：状态不变不重发，节点重启或计数增加是新的一次，键长留在 notify 的 150 字以内。
- `panel/deploy/RUNBOOK.md` 第 18 章「节点防御告警」：四类告警的含义与去重键、确认用的 SQL 与日志、逐类的处理办法，以及回滚到仅观察或关闭的四步（后台开关 → 策略 → 节点本地 defense.json → 卸掉内核层防御）。`docs/architecture.md` 的定时任务表补了防御体系的四个任务。
验证
- 单元：四类判定的阈值与边界（15 分钟整、1000 条整、10 倍整、24 小时窗口两端、时区对齐、零基线、只有 5 / 6 个有数据的小时）、去重键的稳定性与区分度（重启 / 累计增加 / 换服务器换键，改名 / 版本 / 上报时间不换键）、多机顺序、键长上界、健康与空数据不出告警、没装配出口时零动作。
- 集成（PG）：从节点上报与小时汇总读出 3+1 条告警并按序发送、同样的状态键逐条稳定、一条发送失败时其余照发且返回错误；notify 侧：投递形状（群组、queued、无用户）、变量、去重只排一次、累计数变了再排、四个字段的截断、150/151 字的键边界、没配群组什么都不写、种子与 registry 一致。
- 变异检查 `docs/node-defense/mutate-alerts.sh` 47 个全杀死（首轮 13 个存活或写坏：补了建议文案、多机顺序、零基线、失败隔离的断言与 PG 用例；平均值下限 `surgeBaselineFloor` 是死代码——绝对下限 1000 已保证安静面板不报——删掉并把说明改成「平均为 0」分支；两个写坏的变异体重写）。
- 门禁：面板全量（gofmt 只标出已有的 `subscription/service/types.go`）、迁移往返（00079）、nodeapi；pdnd 全量只有已知的 `fwhelper.TestListeningTCPPortsRealProc` 并行时偶发（单跑通过，与本改动无关）。
遗留与风险
- 没有对着真实 Telegram 群组演练过（要配 bot 与群组），也没在真实节点上触发过断路器 / 熄火；上线后第一周要盯「防御告警」投递记录与手册里的确认 SQL。
- 内核层助手（fwhelper / nft 表）的故障评估不到：协议里没有助手状态上报字段，目前靠 systemd 单元状态与手册自查。
- 事件激增只看总量，不区分场景与来源；来源集中时由画像与规则处置，告警只负责叫人。
- 未部署。
下一个：P8（DEF-801 对抗套件、DEF-802 混沌套件、DEF-805 审计；DEF-803 部署演练需用户授权；DEF-804 压测最后）。

## 2026-10-31 追加：注入攻击面对照审计（用户 XBoard 被注入后要求）
- 用户给了一张自己 XBoard 被注入的截图：工单主题与正文里塞 `<img onerror>`，读 `localStorage` 的 `token` / `auth_data` 与 `document.cookie`，外带到 webhook.site。据此把 Pandora 的同类面逐个查了一遍：工单主题与正文在后台与门户都按文本渲染（`white-space: pre-wrap`），不进 HTML；全站只有两处 `dangerouslySetInnerHTML`，内容都来自 appearance 的净化（白名单 + `on*` / `style` / 危险 URL 协议丢弃 + `target` 补 `noopener`）；令牌只在内存、refresh 在 HttpOnly + SameSite=Strict cookie、`localStorage` 只有登录标志 / 主题 / 空闲时间戳；后端没有拼 SQL 与动态 ORDER BY；Telegram 通知是纯文本；入口页 CSP `default-src 'none'` + `script-src 'self'`。
- 新增永久守卫：`panel/frontend/tests/xss-sinks.test.ts`（8 条：注入点白名单、危险 API、`href`/`src` 拼接、localStorage 白名单与取值、`document.cookie`）、`TestTelegramSendMessageRequest` 加「不带 parse_mode、载荷原样纯文本」断言、mock 里一张带真实载荷的工单与 `fe-env/shot-xss.cjs` 真实渲染脚本。
- 真实渲染：浅深色 × 桌面窄屏，载荷在列表标题与详情正文里都是文字，页面里 `img[onerror]` 与 `img[src=x]` 都是 0，`document.cookie` 为空，localStorage 只有 `pandora-admin-session="1"` 与空闲时间戳，无页面错误。
- 仍然缺：没有用户上传入口（头像 / 附件），所以上传类注入面不存在；第三方人机验证脚本被投毒时 CSP 只能限制其外连；部署后要做一次外部扫描（归入 DEF-801 / DEF-805）。

## 2026-10-31 P0 补齐：DEF-001 不变量 → 测试映射，I1 端到端证据
做了什么
- 补了 DESIGN 第 1 节要求、之前一直缺的两样：① I1–I11 每条不变量对应的测试编号（下表，每一条都用 `grep "func <测试名>("` 核过存在）；② I1 的端到端用例——之前只有「拖延会跳过认证来源」这样的单元证据，没有「enforce 下对已建立会话施加全部处置、会话不断」。
- 新增 `pdnd/kernel/defense_invariant_test.go`：`TestAuthenticatedSessionSurvivesAllEnforceActions`（单元级：认证来源在全部 enforce + L4/L5 规则 + 灰名单下，握手并发、回落限流、拖延、规则丢弃、内核层 never-block 逐项都不受）、`TestAuthenticatedSessionSurvivesEnforceThroughRealInbound`（真实 Trojan TLS 入站：认证后保持连接，灌满敌意信号并开满 enforce，连接继续收发字节）。
- 敏感度验证（变异必须在测试里变红，验证完已还原）：把 `acquireHandshake` 的 `!e.good(now)` 改成 `true` → 第 128 条被限而失败；`acquireFallback` 同样改 → 第 32 条被拒而失败；`markGood` 的 7 天 TTL 改成 `now` → 规则丢弃断言先红。首轮写的两个变异没杀死是**测试覆盖不足**而非代码问题：原来只越过降级上限（4 / 2），没越过正常上限（128 / 32），已改成越过后再验。

### I1–I11 → 测试
| 不变量 | 测试 |
|---|---|
| I1 已认证会话永不被中断 | `TestAuthenticatedSessionSurvivesAllEnforceActions`、`TestAuthenticatedSessionSurvivesEnforceThroughRealInbound`、`TestSourceGuardGoodSourceExempt`、`TestSourceGuardTarpitSkipsAuthenticatedSource` |
| I2 故障退化成没有防御 | `TestSourceGuardFailOpenOnPanic`、`TestDenyBySourceRulesNeverPanics`、`TestRunAcceptLoopSurvivesHandlerPanic`、`TestFirewallBridgeSurvivesPanics` |
| I3 规则是数据且不可信地校验 | `TestEncodeRejectsBadBundles`（含未知 op）、`TestDecodeStrictness`、`TestDecodeMoreStrictness`、`FuzzDecode`、`FuzzDecodeSealed`、`TestSignVerify` |
| I4 断路器 | `TestBreaker`、`TestRulesBreakerProtectsAuthenticatedSources`、`TestBreakerIgnoresExpiredGoodSources`、`TestBreakerIgnoresGrey` |
| I5 三级开关且本机能强制 off | `TestPanelDefenseOverridesLevelsButNotLocalCap`、`TestDeliveredConfigNumericFieldsAccepted`、`TestFirewallRulesModeMapping` |
| I6 一切封禁自动过期 | `TestTableEntriesSkipsExpiredAndReturnsCopies`、`TestGreyRoundTripAndValidation`（TTL 上限） |
| I7 可解释、可审计 | `TestCreateDefenseRuleValidationAndAuditPG`、`TestPolicyEnforceGateAndAuditPG`、`TestCreateExemptionValidationAndAuditPG`、`TestGreylistPolicyUpdateAuditsAndValidatesPG` |
| I8 资源有界、热路径零分配 | `TestDenyBySourceRulesAllocations`、`TestGreylistLookupAllocatesNothing`、`TestSourceGuardMemoryBounded`、`TestDefenseWindowBounded`、`TestTableCap` |
| I9 隐私最小化 | `TestIngestDefenseStoresAndMergesPG`（来源按设备键规整、只落场景/计数）、`TestIngestDefenseRejectsInvalidPG` |
| I10 UDP 来源不进封禁 | `TestDefenseUDPAdapterSignalsAreObservationOnly`、`TestDefenseWindowPortSkipsUDPAndSynthetic` |
| I11 never-block | `TestNeverBlockedAddressKinds`、`TestFirewallNeverBlock`、`TestFirewallNeverBlockCapAndOrder`、`TestGreylistExemptions`、`TestParseNeverBlockConfig` |

验证
- `go test ./kernel -run 'TestAuthenticatedSessionSurvives'` 两条通过；三个变异各自被对应断言杀死后已还原（`git status` 干净）。
- 映射表里 25 个测试名逐个用 grep 核过存在，没有写一个不存在的名字。
遗留
- I9 的「原始 3 天、小时汇总 30 天」由保留期清理保证，`TestRoundTrip` 之外的保留期用例在 `retention` 相关测试里，没有单独按 I9 命名；这条是命名缺口，不是覆盖缺口。
- I1 的两条用例只覆盖「认证成功之后」的状态；认证成功那一刻之前的竞态（握手进行中同时被判定）没有专门的用例，属于 DEF-802 混沌套件的范围。

补充（同日）：DEF-002 的三份 ADR
- `ADR-002-asn-data-source.md`：ASN 数据源选 iptoasn 而不是 RouteViews pfx2as。理由是**只有它带 AS 名称**，而「机房」分类完全依赖名称里的词；RouteViews 要凑同样能力还得再找一份 ASN→名称表。含实测（解析 2.6 秒 / 常驻 22 MB / 查询 350 ns、分类分布、已知落点、策略展开 1261 条前缀）与已知缺口（无机房词的托管商、运营商 IDC 子网只给中等把握）。
- `ADR-003-rule-bundle-signing.md`：规则包用 Ed25519 + 域前缀 `pandora-defense-rules-v1\x00`，节点钉住公钥，私钥用主密钥封存后 base64 落库（AAD `node_defense_signing_key`）。新增 benchmark `BenchmarkSignVerifyRealSize`（5000 条规则、约 110 KB 的真实包）：签一次加验一次约 0.42 ms、259 MB/s。并核对包大小上限：10 万条 v4 约 2.10 MB、v6 约 3.24 MB，都在 4 MB 以内。否决了 HMAC / RSA / 明文私钥 / 只比哈希四种方案，理由写在 ADR 里。
- `ADR-004-root-helper-vs-capabilities.md`：内核层用 root 小助手 + nft 表，不给主进程 CAP_NET_ADMIN。含助手单元的能力最小集（只剩 CAP_NET_ADMIN 与 CAP_DAC_OVERRIDE、只放行 AF_NETLINK）、三条否决方案（主进程带能力 / setcap / NFLOG）、代价（助手仍是 root、只在 Linux+nft、只在 WSL 演练过）。
- 三份 ADR 里的每个事实都对着代码核过：`signDomain`、`KeyID`、`defenseSigningAAD`、`node_defense_signing_key.private_sealed`、助手单元的 `CapabilityBoundingSet` 与 `RestrictAddressFamilies`、`MaxBundle=4MB` / `MaxRules=100000` / 单条记录 22 字节。
- features.json：DEF-001、DEF-002 置 true，现在 34/40。
下一个：DEF-701 剩余三项（防御开关写操作必填原因、按节点组开关、用户详情防御视图），然后 P8。

## 2026-10-31 DEF-701-a：防御开关写操作必填原因（未部署）

设计文档 §「配置误操作」要求所有敏感写操作重新认证 + 写原因 + 审计。策略（国内机房 / 灰名单）早已如此，但**总开关与 L1–L5 的开关没有**：`PUT /v1/node-defense/settings` 只校验五个取值，`node_defense_settings` 只有 `updated_by`，审计里有 from/to 但没有原因，后台页也不显示「上次为什么改」。这次补齐。

- 迁移 `00080_node_defense_settings_note.sql`：单行表加 `note text NOT NULL DEFAULT ''`，`char_length(note) <= 200`（与 `node_defense_rules.note`、策略表同口径）。存量行是空串，后台显示为「还没有记录原因」，不伪装成有人写过。
- 服务 `defense_settings.go`：`DefenseSettingsInput.Note` 必填（`strings.TrimSpace` 后为空即 422 `note`，按 rune 数不超过 200），保存到行里并原样回给后台；内容没变时仍然不推进修订号、不写审计（原因只在真正改动时才有意义）。
- 审计数据改 `reason` 键而不是 `note`：审计列表把 `data->>'reason'` 直接显示成「原因」列（`audit/repo.selectRecords`），`note` 只进展开详情。策略写的审计也一起从 `note` 改成 `reason`，两处同口径——之前策略那边前端假后端用 `reason`、真后端写 `note`，列表里的「原因」其实是假的。
- handler：`defenseSettingsRequest.Note` / `defenseSettingsDTO.Note`，DTO 形状对照 `defense/schemas.ts`（`TestDefenseSettingsShape` 现在必须看到 `note`）。缺原因与超长都在碰库之前 422 并按字段指出。
- 前端 `SettingsTab.tsx`：新增「修改原因」卡片（必填，最多 200 字，占位符举例说明怎么写）；点「保存并下发」时先在本地校验，原因为空就不开确认框、直接在字段上报错（截图 `defense-settings-nonote-*.png`）；确认框里列出改动与原因原文；保存后总开关卡片下方显示「上次修改原因」。
- `logic.ts`：`settingsBody` 换成 `buildSettingsBody(f, note)`，返回 `{ok, body}` 或 `{ok, errors}`，与 `buildPolicyBody` 同形；`NOTE_MAX` 从 `rules.ts` 挪到 `logic.ts` 统一导出（`rules.ts` 里再导出一次，避免改动既有引用）。
- 假后端 `dev/mock/admin/defense.ts`：镜像必填、200 字上限与 422 字段，并把原因写进 `recordAdminAudit(..., reason)`，所以假后端里的审计列表也能看到原因。
- 测试：handler（空白原因、201 个汉字都 422；DTO 带 note）、服务 PG（`TestUpdateDefenseSettingsRequiresNotePG`：空 / 空白 / 超长整份不动库；正好 200 个汉字接受、前后空白被去掉；`TestUpdateDefenseSettingsPG` 断言原因落库并进审计）、前端单测（`buildSettingsBody` 必填与按字符计长）、假后端端到端（原因缺失 / 超长 422、保存后 reason 进审计列表）。
- 变异：`mutate-switch.sh` 新增 6 个（原因不必填、按字节而不是字符计、不去空白、不落库、审计里丢掉原因、不返回给后台），全部杀死；`mutate-rules-panel.sh` 新增 1 个（策略审计里原因置空）也杀死。顺手修了这个脚本的两个老问题：`validation-off` 变异体里混进了 NUL 字节（导致 sed 永远匹配不上，白算一个 BADBUILD），`r-policy-gate-skipped` 的匹配串在代码改动后失效（NO-CHANGE）；运行器现在把 `build failed` 单独记成 BADBUILD 而不是「杀死」，免得编译失败被当成测试通过。
- 真实渲染：本地 vite（admin 假后端）浅色 / 深色 × 桌面 1440 / 窄屏 390；不写原因点保存 → 红框 + 「必填：写明为什么改（会进审计）」，确认框不出现；写原因 → 确认框列出改动与原因；保存后卡片显示「上次修改原因」、审计页该动作一行的「原因」列有值。无水平溢出、无页面错误。

已知缺口：这次只给「总开关与各级开关」补了原因；内核层助手状态、按节点组开关、用户详情防御视图仍未做（DEF-701 其余两项）。
下一个：DEF-701-b 按节点组开关、DEF-701-c 用户详情防御视图。

## 2026-11-01 DEF-701-b：防御开关按权限组覆盖（未部署）

I5 要求「面板按级、按节点组开关」。项目里唯一有归属关系、后台可见的「节点组」是权限组（`node_pools` + `nodes.pool_id`）：服务器表没有分组字段，而一台服务器上常挂多个池的节点。所以按池覆盖，一台服务器挂多个池时逐级取最保守的一档——与 pdnd 的 `defense_panel.go`「多个面板取最保守」同一条规则。

- 迁移 `00081_node_defense_group_settings.sql`：新表按 `pool_id` 主键（删池级联删覆盖），五个档位 + 版号 + 原因 + 操作人；另建共享序列 `node_defense_settings_push_seq`，全局行与每个覆盖行都有 `push_revision`，全局行还有 `group_revision`（有覆盖变动就加一）。
- **为什么要有 push_revision**：节点只接受比已发更大的修订号。若每个池各自从 1 数，加覆盖 / 撤覆盖会让某台服务器的有效修订号跳来跳去、甚至倒退，会话层就会把真实变化挡掉。所以所有开关行共用一条只增序列，有效修订号取「全局」与「命中覆盖」里较大的那个；撤覆盖时 `BumpDefenseGroupRevision` 同时推进全局那一行，保证四种动作（加、改、撤、改全局）对每台服务器都严格递增。`revision` 仍是各行的展示版号（后台「第 N 版」）。
- 服务 `defense_settings.go`：`DefenseGroupSettings` / `UpsertDefenseGroupSettings` / `DeleteDefenseGroupSettings` / `EffectiveDefenseSettings` / `DefenseSettingsFor`。池必须存在且未停用；内容没变不推进版号、不写审计；原因必填、最多 200 字；写与撤都写审计（`node.defense_group_settings.update` / `.delete`，含 `reason`、`from` / `to`、`created`）。
- 下发改成按服务器：新增 `DefenseSettingsForBackend`（`DefenseSettingsFor(ctx, serverID)`），会话层优先用它；只实现了旧的全局 `DefenseSettingsBackend` 时退回全局（对没有覆盖的服务器就是正确答案）。`pushDefenseAll` 现在每台服务器读一次，按 `serverID` 去重。
- 查询：`repo.EffectiveDefense` 一条 SQL 算完——`pool_rows` 展开每台服务器命中的覆盖，每级取 `min`（映射成 0/1/2 再取，SQL 里字符串比较是字典序），再与全局取最小；修订号取 `GREATEST`。传进来的服务器 id 先灌进会话临时表（gorm 的 `?` 展开会把数组参数当元组，`unnest(?::uuid[])` 在 gorm 里用不了）。不存在的服务器不返回，`DefenseSettingsFor` 据此 404。
- 接口：`GET /v1/node-defense/groups`（读，要登录）、`PUT /v1/node-defense/groups`（写，重新认证 + 幂等 + 原因）、`DELETE /v1/node-defense/groups/:pool_id`（撤，同样重新认证 + 幂等 + 原因）。总览的服务器行多了 `pools` / `desired_mode` / `desired_levels`，是这台服务器覆盖后的有效档位。
- 前端：`SettingsTab` 新增「按权限组覆盖」卡片（列出覆盖 + 与全局的差异一句话摘要 + 原因 + 修改 / 撤销），新增覆盖弹窗（选池、五档、原因，池下拉排除已覆盖与已停用的池），撤销弹窗（必须写原因）。`logic.ts` 新增 `buildGroupBody` / `buildGroupDelete` / `groupSummary` / `desiredFor`；`serverSync` 改用 `desiredFor`，所以带覆盖的节点不会被误判成「待应用」。总览的节点表新增「面板要求」列与「权限组覆盖 N」标记。
- 审计动作名进 `security/logic.ts`（`TestAuditActionsMatchFrontend` 会拦）。
- 测试：服务 PG（增改撤与审计、内容没变不推进、两台服务器两个池的逐级合并、撤覆盖后回到全局且修订号不倒退、不存在服务器 404、停用池拒绝写入、`group_revision` 递增）、handler（登录 / 重新认证 / 池 ID 非法 / DTO 形状）、前端单测（`buildGroupBody` / `buildGroupDelete` / `groupSummary` / `desiredFor` / 覆盖后不算本地压低）、假后端端到端（必填、存档、总览跟随、撤销 404）。
- 变异检查 `mutate-switch.sh` 新增 9 个（合并取最大、撤覆盖不推进下发修订号、覆盖版号不递增、停用池可写、有效修订号忽略覆盖、原因不必填、原因不进审计、没变化也推进、撤覆盖不写原因），全部杀死；运行器支持第 6 个参数指定测试包（repo 的 SQL 由 service 包的 PG 测试覆盖）。顺手修了 `note-not-returned` 与两个 NO-CHANGE 变异体。
- 真实渲染：浅色 / 深色 × 桌面 1440 / 窄屏 390；新增时池与原因各报字段错误、保存后卡片出现「L3 拖延 仅观察 → 关闭」与原因、撤销必须写原因、撤销后该池消失、总览节点表出现「面板要求」列与「权限组覆盖 1」。无水平溢出、无页面错误。
- 发现并修掉一个真 bug：撤销覆盖的 `DELETE` 没带幂等键，路由上的 `Idempotency` 直接 400，界面上表现为「撤销没反应」。

已知缺口：内核层助手状态仍未在后台展示；用户详情的防御视图未做（DEF-701-c）。
下一个：DEF-701-c 用户详情防御视图。

## 2026-11-01 DEF-701-c：用户详情防御视图 + 其余写操作的必填原因

后台「用户 › 风控」页此前只讲面板侧的事实（共用 IP 聚类、订阅拉取来源）。运维真正要问的下一句是「这些出口 IP 在节点上被怎么判过、现在封没封」。这次把这个视图接进用户画像。

- node 侧 `defense_user_view.go`：`UserDefense(ctx, ips)` 把一个账号最近出现过的 IP 收敛成来源键（IPv4 /32、IPv6 /64，去重、上限 50），逐条拼出：画像（分数 / 档 / 证据，复用 `ProfileSources`）、网络归类（`ClassifySource`）、生效中的丢弃规则（含级别与到期时间）、最近 30 天的事件合计与最近出现（小时汇总）。被封与高分排前。任何一段读失败都按「没有数据」处理：防御是画像的辅助信息，不该让整页失败。
- 隐私：只按 IP 查，回的是 IP 上的事实，不含任何账号身份——共享出口背后有别的用户时，调用方看到的只是「这个 IP 有 N 个账号登录过」这种计数，没有身份。
- identity 侧通过窄接口 `OpsDefense` 调用（`app/adapters.go` 适配），拿不到别的防御数据；`UserProfile.Defense` 原样透传，`ops_risk.go` 里读失败只记日志。
- 接口：`GET /v1/users/{id}/profile` 新增 `defense: { sources: [...], worst, blocked }`；每个来源带 `source/kind/domestic/asn/as_name/country/confidence/score/band/evidence/blocked/level/rule_expires_at/events/last_seen`。
- 前端 `users/RiskTab.tsx` 新增「节点防御」区块（在「最近使用的 IP」之后、「最近订阅拉取」之前）：一句话结论（最高风险档 + 当前被封数）、来源表（来源 / 网络 + ASN / 风险分与档位 / 处置与「还有多久到期」/ 事件 / 最近）、空状态解释「连过节点后这里会显示什么」、右上角跳转到节点防御总览。窄屏把网络与风险两个标签并进来源格，避免四列挤成竖排。
- 展示口径 `users/defense.ts`：归类名、档位名、级别名与节点防御页同一套说法（两处各留一份映射，不跨页引用）；到期时间是往前算的（`defenseUntilText`：还有 37 分钟 / 4 小时 / 2 天），`relativeTime` 只往后看不能直接用。
- 顺手补完 DEF-701 第一步「每次写操作都要重新认证 + 原因」：此前只有开关、池覆盖、策略、建规则、建豁免有原因；**确认 L5 提议、驳回 / 撤销规则、删豁免都没有**。四处都改成必填（`requireDefenseReason`：trim 后非空、最多 200 字），原因进审计的 `reason` 键（审计列表的「原因」列读的就是它）；删豁免的审计同时保留当初登记时的备注。
- 前端：确认弹窗加「确认原因」输入；撤销 / 驳回、删豁免的 `ConfirmModal` 换成带原因输入的 `Modal`（原因必填，字段级报错）；`rules.ts` 新增 `buildWriteReason` 供三处共用，`exempt.ts` 转出。假后端同步镜像这四条校验与审计。
- 测试：node 服务 PG 三组（来源键归一、排序、上限、干净来源、IPv4-mapped、IPv6 /64 归并）、identity 服务 PG（视图透传、读取失败不影响画像、没装配不外呼）、handler DTO 键集、前端单测 13 + 2 条、假后端契约 4 条与四条写入的 422 / 204。
- 变异：`mutate-rules-panel.sh` +6、`mutate-exempt.sh` +4，全部杀死。
- **测试抓到两个真实 bug**：`DefenseSourceTotals` 的 SQL 在 `FROM` 前多一个逗号（查询一直失败被吞掉，事件数与最近出现永远是空）；库里的 `host(source)` 对 IPv6 不带掩码，与 `/64` 来源键对不上（IPv6 的事件数永远 0）。前者说明「读失败就按空处理」这种降级写法必须配一条断言真数据的测试，否则查不动也看不出来；后者已用 `sourceTotalsKey` 归一。
- 真实渲染：用户详情「节点防御」区块浅深色 × 桌面 1440 / 窄屏 390（两种有数据的出口 + 空状态拦截 profile 响应模拟未装配）；四处原因弹窗浅深色 × 桌面窄屏（不写原因 → 字段报错、写了 → 成功）。无水平溢出、无页面错误。

DEF-701 至此四项都做完了（按级 / 按池开关、写操作原因、用户详情视图、真实渲染截图），features.json 置 true（35/40）。收尾时把最后一个漏网的一并补上：**新增手工规则（`POST /node-defense/rules`）的原因也改成必填**——它此前只校验长度，后台表单里「备注」是可选的；现在服务端 422 指到 `note`、前端字段红框、假后端同口径，变异 `r-create-note-optional` 杀死。`PUT /node-defense/policy` 在模式没变时回现有值、不写审计——这不是缺原因，而是「没改动就不写审计」，与开关、池覆盖「内容没变不写审计」同一条规则，保持现状。
已知缺口：内核层助手状态仍未在后台展示（协议没有该字段）；用户详情只按 30 天窗口讲「最近出现」，更早的历史在总览里。
下一个：进 P8（DEF-801 对抗套件、DEF-802 混沌套件、DEF-805 独立审计；DEF-803 灰度需用户授权；DEF-804 压测最后）。

## 2026-11-01 DEF-801 对抗套件：六种扫描行为在 CI 里重放

设计 §7 列的六种行为，每条都走**真实入站**（或生产同一条上报入口），断言落在「来源被处置到哪一级」与「耗时量级」两件事上，而不是断言内部计数。文件 `pdnd/kernel/defense_adversarial_test.go`，9 条：

- `TestAdversarialNmapEnumClimbsToDegrade`：nmap 7.94 的真实 ClientHello 向量（`internal/tlsfp/testdata/nmap-enum.hex`）打进真 Trojan TLS 入站。一个 hello 15 分 → L1，第二个 → L2（阈值 5 / 30）。这条同时证明「指纹识别 → 信号 → 评分 → 级别」整条链是通的，而不只是 tlsfp 自己能分类。
- `TestAdversarialWrongSNIOnReality`：**真的 TLS ClientHello** 打 REALITY，SNI 取白名单外的名字（第一版发的是明文 HTTP——那根本不是「错 SNI」，是协议垃圾，被总审指出后改掉）。这里**自己起监听并挂 `SetHandshakeErrorHandler`**，因为夹具 `startScenarioTrojan` 的「握完立刻关连接」会把尝试掐在半路、信号来不及发。reality_reject 权重 1，凑 5 条到 L1；循环最多 20 次，断言「至少 5 条信号且级别 ≥L1」。
- `TestAdversarialUUIDBruteForceClimbsToTarpit`：20 次**真实 TLS 握手 + 真实 Trojan 口令错误**（56 位 hex 行，不是 HTTP 报文——那会变成 `protocol_garbage`，语义是「不像这个协议」而不是「凭据不对」）→ 40 分 L2；再 30 次 → 100 分 L3，且 L3 为 enforce 时新连接实测被拖 ≥200ms。
- `TestAdversarialSlowLorisIsCappedNotHeld`：降级来源的握手并发上限是 4。先占满 4 条只写半截 TLS 记录、不再说话的连接，第 5 条必须**在毫秒级被关掉**（实测远小于 3 秒上界），而不是和其余 4 条一起吊到 10 秒握手超时；断言 `throttledHandshakes` 有计数。
- `TestAdversarialMultiPortSweep`：同一来源在 3 个不同入站标签上失败合成 1 条 `multi_port`（+15）；同一入站重复失败在窗口内不再合成。走的是生产同一条失败漏斗 `reportAdapterConnErrorAddr`（标签就是入站标识），不额外造网络流量。
- `TestAdversarialSharedNATProtectsRealUser`：**这条钉住的是取舍而不是攻击**。同一出口后面既有认证成功的真用户、又有 400 条扫描噪声：`markGood` 之后级别恒为 0、并发不受限、不被拖延，已建连接与新连接都照常收发。写它是为了防止以后有人为了「顺手把 NAT 后的扫描也限了」而拿掉 `markGood`，把真用户一起限掉（I1）。
- `TestAdversarialSynScanFlagReachesL2`：masscan / zmap 不发 ClientHello，在节点上由内核层 `syn_scan`（权重 30）覆盖。这里补的是「内核层标记之后来源真的到 L2、L2 的并发上限 4 真的生效、释放后名额回来」这一跳。
- `TestAdversarialRealClientFromNoisyRangeStaysClean`：对照组。正常 TLS 客户端浏览（带 SNI、带 ALPN、拿回落页面）不该升级来源、不该命中扫描器指纹。只证明「能抓到」不够，必须同时证明「不抓错」。
- `TestAdversarialNmapVectorsAreReal`：钉住向量文件真实存在且逐个能被分类（≥10 个）。否则哪天 `testdata` 被删，第一条测试会静默退化成「没有向量也通过」。

**`-race` 抓到的第一个问题在测试辅助函数里**：`levelOfSource` 用 `entryOf` 拿到 `*sourceEntry` 之后**在锁外**读 `levelOf()`，而 `signal()` 正在入站 goroutine 里改同一个条目。生产代码没问题（引擎所有读写都在分片锁内），是测试的读法越界。已改成持分片锁再读，另加 `handshakesOf` 做同样的事。约束：`entryOf` 只适合「确认条目存在」，任何字段读都必须持锁。

**范围说明**：设计文档里「slow-loris 拖死入站」在节点上还有一道更早的防线——`runAcceptLoop` 里 handle 必须立刻返回、握手在连接自己的 goroutine 里做（`accept_silent_test.go`）。对抗套件测的是**降级来源**的并发名额，两者互补。

## 2026-11-01 DEF-802 混沌套件：每种故障都退化成「没有防御层」，而不是「掉线」

I2 要求「防御层自己的故障不能变成业务故障」。文件 `pdnd/kernel/defense_chaos_test.go`，10 条。统一手法：先制造故障，再让**真实客户端走一次完整往返**（TLS + Trojan 认证 + 字节双向流动），失败即测试失败。

- `TestChaosPanelOfflineKeepsServing`：`ForgetPanelDefense` 删掉面板这张设置（等价于会话断开 / 面板被移除）。已下发规则仍在内存里继续命中；引擎照常对新来源升级；认证成功过的来源不受影响。
- `TestChaosHalfBundleRejectedKeepsOldTable`：截断的包体、截断的签名、没有基线的增量三种「半截」都整份拒收，`ruleStats` 的 seq 与 active 保持原值、旧表继续生效。**空包不在这张表里**——空包是合法的「只同步 key」，不是坏包。
- `TestChaosClockJumpKeepsClientAlive`：往前跳一小时（分数该衰减干净，限制放松）、往回跳十分钟（衰减算 0，更严一点，但不得把级别推到 L2+），两种跳法下真实客户端都照常连通。
- `TestChaosMemoryPressureKeepsClientAlive`：上限压到 1/16，先占住一个在途握手名额，再灌 20000 条噪声把表打满。断言表仍受上限约束、**在途连接的条目没被淘汰**（`hs` 仍为 1，否则 release 会错位），客户端照常连通。
- `TestChaosHelperCrashKeepsServing`：助手的 `status.json` 报 `ok:false` 且 seq 落后、快照停在过期时间点。节点只记一条日志（同一条错误不重复记）、不改写规则文件（内核层继续按最后一份执行）、过期快照不被当成新鲜信号发出去；数据面照常。
- `TestChaosBrokenConfigKeepsLastGood`：五种坏配置（半截 JSON、未知档位、非法上限……）都解析失败，当前生效配置不被影响。
- `TestChaosAllOffEqualsNoDefense`：每级都 off 时，200 条失败信号不产生任何处置计数、没有级别，客户端照常。
- `TestChaosMonitorCountsWithoutActing`：monitor 与 off 的区别必须在故障场景里也成立——不动连接，但 `wouldTarpit` / `wouldDegrade` 要如实记。**顺带澄清一个容易搞错的点**：回落通道的 32 条正常上限在 monitor 下依然真实生效，它是资源保护（fd / goroutine），不是防御处置；测试只断言「降级后的 2 条上限没被执行」。
- `TestChaosEverythingAtOnceKeepsClientAlive`：五个故障叠加（面板失联 + 坏包被拒 + 30000 条把表打满 + 时钟回跳 30 分钟 + 助手崩溃），真实客户端仍走完整往返，且同一会话再连续三次往返。这是 I2 的合成场景。
- `TestChaosDecisionsStayBounded`：防御层的错误路径不能把「拒绝」变成「挂住」。1000 次处置决定（含拖延名额已满的情况）必须在 2 秒内做完，即决策路径上没有阻塞操作。
- `TestChaosNeverBlockOverflowFailsSafe`：认证来源多到装不进助手的放行名单时，内核层必须整层退化成「只标记、不丢包」（见下条），同时记且只记一条日志；进程内防御与数据面完全不受影响。

**总审（DEF-805）抓到一个真实的 I1 缺口，已修**：`fwNeverBlock` 原来把认证来源排序后截断到助手的 8192 条上限——被挤掉的来源在内核里**没有豁免**，而 deny 与扫描判定照样会丢它们的新连接。这直接违反「已认证来源不中断」。这不是测试缺口，是生产缺陷。修法：`fwNeverBlock` 返回「是否发生截断」，`buildFirewallRules` 在截断时把 `Scan.Drop` 置 false 并清空 deny——这一轮内核只标记、不丢包；`syncRules` 记一条 WARN（同一条只记一次），让运维知道内核层此刻没有在拦。进程内防御不受影响（它按来源逐条判，没有这个上限）。变异体 `c-never-truncation-not-reported`、`c-never-overflow-still-drops` 已杀死。

**`-race` 抓到的第二个问题也是测试自身**：`TestChaosEverythingAtOnceKeepsClientAlive` 在入站已经开始接客之后又调了一次 `h.setCfg(...)`。`setCfg` 走 `withDefense`，它把进程级 `defaultSourceGuard` 整个换掉；此时入站 goroutine 正在读这个全局（`inbound_tls.go` 的 `withHandshakeDeadline`）——是**夹具在换全局**，不是生产代码的竞争。修法是不再换：`newTestGuard(t, chaosEnforce)` 已经把 `chaosEnforce`（含 `KernelFW`）装成生效配置，桥接读的就是它。约束记进 `.claude/rules/pdnd-kernel.md`：测试里一旦入站开始接客，就不得再调 `withDefense` / `setCfg`。

**变异检查**：`mutate-guard.sh` 新增 `runp8`（过滤 `TestAdversarial|TestChaos`，跑全量不 `-short`）与 10 个变异体，全杀死——指纹权重置零、syn_scan 权重置零、多端口永不合成、降级并发上限失效、级别阈值抬高、拒收时仍然换表、助手失败也写「成功」、过期快照被接受、淘汰在途条目、monitor 不计数。其中两个第一次跑时 SURVIVED，暴露的是真实覆盖缺口：monitor 的 `wouldTarpit` / `wouldDegrade` 在故障场景里从没被断言过（已补 `TestChaosMonitorCountsWithoutActing`）；另外 `strings.Trim(note, " ")` 存活说明空白测试只用了空格，补了制表符与换行。

**门禁**：`pdnd` 全量 `go test ./...`（rc=0，kernel 包 236s）、`kernel` 全量 `-race` 绿（257s 与 261s 两次，0 竞争）、`go vet ./...` 干净、`gofmt -l kernel/` 干净、`mutate-guard.sh` 39 个变异体全杀死（survivors/bad=0）、`mutate-fwbridge.sh` 60 个全杀死（含 2 个新的 fail-safe 变异体）。
**未覆盖（如实记录）**：DEF-801 的 nmap 向量只覆盖 TLS 指纹这一路，masscan / zmap 的真实行为要等 DEF-803 灰度在真机上验；耗时断言只区分数量级（3 秒上界），不是性能测试，真实开销在 DEF-804；混沌套件的「面板失联」是删掉 consumer 设置，不等于真实网络分区下的 TCP 超时行为；`multi_port` 与 `syn_scan` 用例注入的是生产同一条漏斗 / 内核快照入口，不是真实远端流量（真实链路留 DEF-803）；混沌的「内存打满」是把 `MaxSources` 调小，不是真实 OOM；时钟跳变只覆盖引擎侧的衰减，没覆盖规则包 TTL 与助手快照新鲜度的交叉。这些都在 `DEV-LEDGER.md` 的 V-17 条目里，与 DEF-803 的门禁清单对应。
下一个：DEF-805 独立审计（audit-agent 只读证据 + claude-release 一次性总审）；DEF-803 灰度需用户授权；DEF-804 压测最后。

## 2026-11-01 真工具 / 真内核验证（用户要求「那你验证啊」之后实跑）

上一轮很多结论挂在「待验证」上。这一轮把不需要生产授权的部分全部实跑，环境是 WSL2 Ubuntu 24.04 + root + nft 1.0.9 + nmap 7.94 + masscan 1.3.2 + 真 systemd（PID 1）。

- **真 nft 内核端到端**（`TestKernelFirewallEndToEnd`）第一次真正执行（此前一直因为没有 root 而静默跳过）：14.86s，真实 nft 表 + 真实 TCP 连接，七个场景全过。
- **root 助手的真实 systemd 全链路**：`systemd-analyze verify` 无告警、`systemd-analyze security` 2.1 OK、path 触发应用、规则真进 nft（带 TTL）、坏文件拒收且 `ok:false`、删表后从 `last-good.json` 恢复、跑完清理干净。**顺带修掉**：仓库在 Windows 挂载上时 `cp` 会给单元文件带执行位导致 verify 告警，实验室脚本补了 `chmod 0644`（真实安装器本来就是 0644）。
- **「已知 flaky」的根因找到了，是测试夹具的真实缺陷**：`inNetns` 用「LockOSThread 后不解锁、靠线程丢弃隔离」的写法，而 Go 运行时会把这条 M 收进池里复用，之后跑在它上面的测试就在那个 unshare 的命名空间里。修法是保存 `/proc/self/ns/net`、跑完 `Setns` 切回去、切回成功才解锁。`fwhelper` 与 `kernel` 两份同步改；修后 `fwhelper -race -count=10` 全过。这条以前被当成「无关 flaky」带过去了，其实是会系统性污染门禁的。
- **真实远端扫描**（`defense_remote_scan_test.go`）：扫描方独立命名空间 + veth，服务端真 Trojan 入站。真 nmap 被记成 `scanner_fp` 并升 L2，服务端来源保持 L0；真 masscan 扫描期间真实客户端照常连通、不产生指纹信号。
- **真 masscan 触发 syn_scan**（`TestKernelFirewallRealMasscan`）：本环境跑不出可信样本，**如实跳过**并写明原因。WSL2 的 veth 上 masscan 以千pps 发包时 SYN 大量丢在链路层（逐层排除确认：无条件的 counter 只收到 5 个包）。内核层证据由 `TestKernelFirewallEndToEnd` 与 fwhelper 的真 nft 用例承担。
- **踩到的坑**（写进测试注释）：测试网段不能用 10/8、192.168/16、172.16/12——它们在 never-block 里会被直接放行，扫描自然什么都不标。第一次失败就是这个原因，不是产品问题。

仍未做：真实公网 VPS 的同一套验证、真实客户端协议矩阵、gRPC 真网络分区、灰度与 72h soak（需授权/最后做）。

### 内核层状态上报（2026-11-01，补 DEF-701 的缺口）
后台总览的节点表新增「内核层」一列：运行中 / 待命 / 未启用 / 放行名单已满 / 助手应用失败 / 助手未就绪 / 等待助手 / 未知 / 「—」（旧节点没报）。节点桥接 `fwBridge.state` 归类，经 proto `DefenseStats.kernel_fw`（22）与 `kernel_fw_scan_flags`（23）上报，面板迁移 00082 存两列。**放行名单被截断**这种「以为在拦其实没拦」的情况现在在后台看得见。
- 兼容：新字段只加不改，旧面板忽略、旧节点报空串（`buf lint` / `format` / `generate` 通过）。
- 验证：节点侧 `TestFirewallBridgeStateCodes`（每个码一例，变异 6/6 杀）；面板侧 grpc 转换、真库入账（含伪造码存成 `unknown`）、总览回读、handler 键清单；前端 `kernelFWView` 单测，真浏览器浅 / 深色渲染。
- **没验证**：真节点 → 真面板的 gRPC 端到端（用转换层与库测试拼出来的）；真助手出各个状态时的页面（假后端造的码）。


## 2026-11-09 数据质量 A 批（pdnd 侧；未部署，面板 B 批未做）
线上只读核对（7 天）：207 万条事件、2277 个来源，98% 来自 581 个已认证来源，其中自家中转入口 6 个地址占 92%（4 个香港 ANY 入口全是 `reality_reject`，日本入口与另一个全是 `auth_fail`）；原始行 + 批次 51MB + 20MB（3 天）对小时汇总 2.3MB。结论：数据不是「噪声太多」，是中转入口把所有客户端折成一个已认证（永久免限）的来源，防御对中转后的节点失明，面板里 92% 的行说的都是同一件事。
- **A1 基础设施来源折桶**：`defense.json` 新增 `infrastructure` 网段；命中的信号按网段折一桶（`Infrastructure` 标），不计分、不进来源表、永不丢弃。
- **A2 可信前置的 PROXY protocol**：`defense.json` 新增 `proxy_protocol.from`；来源在名单里的 TCP 连接在自己的 goroutine 里读 v1/v2 头（go-proxyproto，已是依赖），之后整条连接按真实客户端地址说话（防御、设备数、L4/L5 规则都按真实地址）。非可信来源的头只是数据；缺头按前置地址服务；头非法关；等头 5 秒、同时等头 1024 条封顶。入口端用 ANY 中转的 `send_proxy_protocol`。
- **A3 REALITY 拒绝子原因**：`RejectedError.Detail`（不是 TLS / 不是 1.3 / SNI / 无 key share / 认证 / 时间偏差 / short id / 客户端版本），进 `DefenseBucket.detail`（proto 13）。
- **A4 auth_fail 凭据基数**：协议层 `base.MarkAuthAttempt(err, 凭据)`，节点里只留 16 位哈希去重集合（每桶 ≤32），上报 `distinct_credentials`（proto 14）。TUIC / Shadowsocks 没有可取凭据，不改。
- 守卫 `kernel/defense_quality_test.go` 12 条，全经真入站 / 真监听器 / 真 TCP 接客循环；手工变异见 DEV-LEDGER 当日条目。
- **未做**：A5 线上体积归因与上报瘦身；面板 B 批（忽略/消费新字段、去掉原始行表、角色视图、分层保留）。未部署、未在线上验证「入口事件占比 <5%」的验收目标。

## 2026-11-09 面板 B 批（本地提交，未部署）
用户看了总览说「实现太简单、深度不够、看不出哪里有问题」，对照订阅网关 SubSieve 的「待处置事项 + 每条带原因」重做结论层；同日定保留期：主要数据永久，日志类一年，允许 200 GB。
- **存储**（迁移 00122）：删原始行表与批次表，去重改 (服务器, boot_id) 批次号水位；小时汇总键加入站与子原因，列加不同凭据数与基础设施标记，保留 365 天；新表 `node_defense_daily`（按天、按来源角色，永久，每小时重算昨天与今天，迁移回填）；规则历史不再清理。
- **结论层**：总览响应加 `attention`（每台服务器一句话结论 + 需要你看的事项：待确认 L5、节点故障、来源激增、高分没封、自动规则），`totals` 分基础设施 / 认证过 / 陌生三栏，来源排行只看陌生并按风险分排、带生效规则，新增按入站表。
- **画像**：凭据轮换（≥8 种 +25）、过期订阅重试（1 种凭据、0 分线索）、REALITY 不是 TLS / 版本 +10、SNI +5。
- **页面**：「节点防御 › 总览」从上到下 需要你看的 → 来源三栏 → 节点结论（点开看计数器）→ 陌生来源排行（一句话原因、处置与剩余时间）→ 哪个节点被探得最多 → 折叠的趋势与场景。
- **验收未做**：部署后线上库表体积（预期 71 MB → 几 MB）、总览接口延迟、真站页面，都等主会话部署后量。
