---
paths:
  - "panel/internal/module/node/protocol/hysteria2*"
  - "panel/internal/module/node/protocol/newproto*"
---

# 节点协议配置：hysteria2 端口跳跃与 HY3 超集字段

## hysteria2 端口跳跃 hop_ports / hop_interval（2026-11-11）
- 规则在 `protocol/hysteria2_hop.go`：`Hy2HopPorts`（逗号分隔的端口或 a-b 区间，去重、去掉主端口后最多 `MaxHy2HopPorts` = 64 个，用户 11-11 定；外部 DNAT 模式未做）、`Hy2HopInterval`（5s–1h 的整秒，因为 mihomo 的 hop-interval 只认秒数）；`validateHysteria2HopPorts` / `validateHysteria2HopInterval` 只调它们，同机端口门禁读存量用 `NodeHopPorts`。两项都只收字符串。
- 能力门：节点端在 Hello.features 报 `hy2_hop`（`node/service/hy2_hop.go` 的 `FeatureHy2Hop`，进 `panelFeatures`）才算支持；判定 `hy2HopSupported`：至少一个在线会话、每个在线实例都报了。新建、换绑、跳跃端口有变时不支持就 422 `protocol_config.hop_ports`；投放装载时 `gateHy2Hop` 把不支持的服务器上的 hop_ports / hop_interval 从配置里去掉（线路缓存 5 秒）；中转线 `relayRenderNode` 一律去掉（中转只转发主端口）。节点端没升级前这些字段在订阅里一律不出。
- 同机冲突：库里唯一索引只管主端口，跳跃端口在 `claimNodePort` 末尾的 `checkHy2Hop` 里查（同一把服务器行锁）：跳跃端口逐个过保留表；本节点听 UDP 时，跳跃端口不能撞同机别的节点的 UDP 主端口或跳跃端口，主端口也不能落在别人的跳跃端口上（`repo.NodeUDPPortClaims` 一条 SQL，比较在 Go），冲突 409 标在 `protocol_config.hop_ports`。守卫：`hy2_hop_test.go`、`hy2_hop_pg_test.go`。

## HY3 超集字段（hysteria2，2026-11-11）
- 不新开协议名：HY3 是 hysteria2 的能力协商超集，三个字段挂在 hysteria2 的 `AllowedProperties` 下，`validate_kernel.go` 的严格解码结构体收 `bandwidth_cap_mbps`（`json.RawMessage`，非负整数、≤1e6，与 `ignore_client_bandwidth` 为正时互斥）、`adaptive_brutal`（bool，缺省 false，与 `ignore_client_bandwidth` 互斥）、`hy3_caps`（string，逗号分隔能力名，白名单 `adaptive-cc`/`obfs2`/`fec`/`mp`/`portpool`/`tcp-fallback`，空项与拼错都报 `protocol_config.hy3_caps`）。
- 键名不能以 `client_` 开头：`takeClientParams` 把 `client_*` 当「只进订阅、节点端不读」的参数，节点端读不到的配置会被拦成「这个协议没有这项客户端参数」。`bandwidth_cap_mbps` 是节点端要读的，所以是这个名字。
- 面板白名单 `hy3CapNames`（`validate_kernel.go`）与 pdnd `internal/nativewire/hy3/caps.go` 的 `capNames` 同口径，改一边改另一边；`hy3_caps` 只进节点配置，不进订阅。
- 表单：`bandwidth_cap_mbps` / `adaptive_brutal` 用 `showHy2Bandwidth`（强制 BBR 时藏起来），`hy3_caps` 高级参数；说明在 `schema_form.go` 的 hints（`adaptive_brutal` 写的是按实测延迟调速率，节点端判据见 pdnd-forks 的 RTT 那条）。`toKernelConfig` 原样透传这三个键，节点 `kernel/hysteria2.go` 的 `hysteria2ClientBandwidthCap` / `hysteria2AdaptiveBrutal` / `hysteria2ServerCaps` 解析。
- 2026-11-13 五项能力上线后：`obfs.type` 枚举加 `obfs2`（表单选项文字「obfs2（HY3，仅专属客户端）」，混淆密码对两种都显示）；`hy3CapsDependencyProblem` 查前提（portpool 要 `hop_ports`；`obfs2` 不许写进能力，只能在混淆类型里选），与 pdnd 同口径；开了 tcp-fallback 的 hysteria2 节点 `ListenL4` 是 `tcp+udp`（同端口再听 TCP，与 pdnd `inboundPortKeys` 对照，`TestListenL4MatchesPdndPortClaims` 读 pdnd 用例表）。订阅一律不出 obfs2 节点（见 subscription-render）。
- 守卫：`validate_edges_test.go` 的 `TestEdgeValidateHysteria2`（HY3 段）、`schema_form_test.go` 的 show_if / default 断言、pdnd `kernel/hysteria2_hy3_test.go`、`internal/nativewire/hysteria2/adaptive_brutal_test.go`、`internal/nativewire/hy3/caps_test.go`。

> 从 `module-node-protocol.md` 拆出，按路径单独加载，文字未改。
