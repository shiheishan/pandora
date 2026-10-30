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
