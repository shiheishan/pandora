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
