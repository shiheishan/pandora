---
paths:
  - "pdnd/node/status*"
  - "pdnd/node/reality_probe*"
  - "pdnd/node/report*"
  - "pdnd/panel/status*"
  - "pdnd/panel/heartbeat_metrics*"
---

# 节点端：心跳与运行状态

- 心跳带 `HostMetrics`（整数口径：CPU 万分比、负载 ×100、字节）与每个节点的 `NodeRuntime`：
  RUNNING；DEGRADED（新配置装不上、旧配置在服务：`config_apply_failed` 或内核原因；靠缓存服务：`serving_cached_config`）；
  DOWN（入站没起来：`not_started` 或内核原因）。证书：`cert_pending`（acme 证书还没到：没在服务就 DOWN，旧配置在服务就 DEGRADED）、
  `cert_expired`（DEGRADED：在服务的证书过期了，继续服务、只如实上报，用户 10-20 定）。
- `NodeRuntime.cert`（`CertStatus`）：acme 节点报证书管理器的状态（标识符、到期、最近失败的原因码与详情、下次尝试），
  因 cert_pending 装不上时报新配置的标识符；file 节点只报装上时从 `cert_path` 读出的到期时间；不用证书的不带。
- `Hello.configured_transports` 是节点本机已配置地址、可以尝试的通道种类（含 gRPC，不含主机与端口），与当前 `Hello.transport` 分开：前者说明故障时有候选，后者说明本条流实际走哪条。没有备用地址的旧节点只报 gRPC；不支持该字段的旧版本在面板显示「通道配置未上报」。面板只保存当前会话事实，不把它当每条备用通道已切换验收。
- `NodeRuntime.reality_target`（`RealityTargetStatus`，2026-11-10）：REALITY 入站的目标站自测。节点自己和 dest 握手
  （`node/reality_probe*.go`）：先带混合组 + X25519（记版本、站点选的组、h2、耗时），是 TLS 1.3 再只带 X25519MLKEM768 握一次（`hybrid_only_ok`）；
  失败只报原因码 `dial_failed` / `tls_failed` / `not_tls13` / `timeout`。调度在主循环内务里：按 (dest, SNI) 去重，每 6 小时加抖动一次，
  最多 4 个并发，结果经带缓冲的 channel 回主循环；目标换了丢掉旧结果。dest 与 SNI 由 `core.InboundRealityTarget` 从内核配置取。
  只看握手参数、不校验证书，不是可用性探测；同一站点不同地区结果可能不同，所以只能在节点上测。没测过的入站不带这个字段。
- 内核端口冲突原因 `port_in_use:<端口>/<tcp|udp>:<占用者节点 id 或 other>` 上报时拆成 `reason=port_in_use:<端口>/<L4>`
  与 `reason_node_id`（同一台服务器的节点才写得出 id：入站归属按服务器身份哈希登记）。
- 在线地址按 (节点, uid) 上报，设备键口径由内核保证（IPv4 按地址、IPv6 按 /64，`core.DeviceKey`）；一条消息至多 5000 条。
- `HostMetrics.peer_loss`（字段 14，2026-11-19，只加字段）：按客户端网段的 TCP 重传增量。pdnd 经 netlink INET_DIAG 读已建立连接的 tcp_info（`pdnd/panel/peer_loss*.go`，仅 Linux），按套接字 cookie 与上一节拍相减，首个节拍只记基线；网段 IPv4 /16、IPv6 /32（IPv4 映射先还原），回环为空不计；每节拍最多 10 个网段加一条 prefix 为空的「其余」。读不到就不带，不算 partial。不带完整 IP、不关联用户。

> 从 `pdnd-node-panel.md` 拆出，按路径单独加载，文字未改。
