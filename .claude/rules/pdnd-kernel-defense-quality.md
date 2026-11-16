---
paths:
  - "pdnd/kernel/defense_config*"
  - "pdnd/kernel/accept_proxyproto*"
  - "pdnd/kernel/defense_quality*"
  - "pdnd/kernel/defense_signal*"
---

# NativeCore 节点侧防御：数据质量

- 防御数据质量一批（2026-11-09，背景：线上 7 天 207 万条事件里 92% 来自自家中转入口这 6 个已认证来源，防御对中转后的节点失明；设计见 `docs/node-defense/progress.md` 当日条目）：
  - **基础设施来源折桶**：`defense.json` 的 `infrastructure`（网段列表，最多 256 条，`parsePrefixList`）与 `proxy_protocol.from` 都算基础设施（`DefenseConfig.infrastructurePrefix`）。`signalEx` 一进来先查：命中就把信号按 (网段地址, 场景, 入站, 子原因) 记进上报窗口（桶带 `Infrastructure`），**不计分、不进来源表**，`neverBlocked` 与内核层 `fwNeverBlock` 也放行。入口机本来就是 markGood 的，折桶只是让面板看到「入口后面有多少失败」而不是几千条按入口地址散落的事件。
  - **可信前置的 PROXY protocol**（`accept_proxyproto.go`，用 `github.com/pires/go-proxyproto`）：来源落在 `proxy_protocol.from` 的 TCP 连接，accept 循环把它交给 `acceptProxyProtocol` 在连接自己的 goroutine 里读 v1 / v2 头（限时 `proxyHeaderTimeout` 5 秒，同时等头的连接数上限 `proxyPendingMax` 1024，超出直接关），之后整条连接的 `RemoteAddr()` 是头里的客户端地址，防御、设备数、路由来源一行不改。非可信来源的字节一律当协议数据，谁也伪造不了来源；可信来源没带头按前置地址服务并 Warn（第 1 次与每 1000 次）；头非法关连接；LOCAL 命令（健康检查）保留前置地址；读出真实地址后再 `denyBySourceRules` 一次（accept 循环那次判的是入口地址，入口永不丢）。`proxyConn` 实现 `core.TransparentConn`：bufio 吐完后交出底层 TCP，Vision 直通的 splice 照走。UDP 入口（hy2 / TUIC / Juicity）不带头，来源仍是入口地址。入口端对应 ANY 中转的 `send_proxy_protocol`。
  - **REALITY 拒绝子原因**：fork 的 `internal/reality/handoff.go`（我们自己的文件，不是上游的）在 `RejectedError.Detail` 带 `RejectDetail`（NotTLS / Version / SNI / NoKeyShare / Auth / TimeSkew / ShortID / ClientVer），`signalExtraOf` 取出来进 `bucketKey.detail`。
  - **auth_fail 的凭据基数**：各协议认证失败时用 `base.MarkAuthAttempt(err, 凭据原文)` 代替 `MarkConnError(ConnErrAuth, …)`（VLESS uuid、Trojan 口令摘要、VMess authID、hy2 Auth 头、Juicity uuid、Naive / SOCKS5 / HTTP 用户名口令；TUIC 与 Shadowsocks 没有可取的凭据，不改），错误类型仍归 auth。节点里只留 16 位 FNV 哈希的去重集合（`credSet`，每桶最多 `credSetMax` 32 个），上报的只有个数。一个来源拿一把错钥匙反复试与拿几十把钥匙轮着试，面板现在分得开。
  - 守卫 `defense_quality_test.go`（配置解析、折桶、子原因经真 REALITY 监听器、凭据基数经真 Trojan 入站、PROXY v1 / v2 / 缺头 / LOCAL / 非法头 / 不可信来源 / 超时不卡 accept / 真实地址过 L4 规则 / 等头名额 / 经真 Trojan 入站来源记成头里的客户端）。

> 从 `pdnd-kernel-defense.md` 拆出，按路径单独加载，文字未改。
