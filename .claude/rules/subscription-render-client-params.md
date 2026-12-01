---
paths:
  - "panel/internal/module/subscription/render/clash_client_params*"
  - "panel/internal/module/subscription/render/hysteria2_hop*"
  - "panel/internal/module/subscription/render/opts*"
---

# 订阅渲染：自签证书指纹、client_* 参数、hysteria2 端口跳跃

## 自签证书指纹与 client_* 参数（2026-11-03）
- 线路 Config 带 `cert_fingerprint` 且 `cert_mode=self` 时（`selfCertPin`），`tlsHints` / `streamOpts` 的 `CertPin` 非空并让 `Insecure` 为真：Clash 系写 `fingerprint`（mihomo 按它钉扎）加 `skip-cert-verify`（Stash 等不钉扎的客户端兜底）；其余格式按 `Insecure` 跳过校验，行为同手填自签。sing-box 暂不写钉扎字段（`certificate_public_key_sha256` 要 1.13+）。
- `client_*` 参数（面板 `protocol/client_params.go`）：Clash 在 `clash_client_params.go` 翻成 mihomo 字段；sing-box 翻 tuic 的 `udp_relay_mode` / `zero_rtt_handshake`、anytls 的 `idle_session_*` / `min_idle_session`。
- 多路复用 `client_mux_*`（2026-11-10）：vless / vmess / trojan / shadowsocks 上，Clash Meta 写 `smux: {enabled, protocol, max-connections, padding}`，sing-box 写 `multiplex: {enabled, protocol, max_connections, padding}`；没填的不写（客户端默认）；Premium、Stash（`stash.go` 删 `smux`）及其余格式不写；VLESS 带 flow 不写。守卫 `TestMuxRendering`。节点端 sing-mux 互通见 pdnd-kernel。**没有真客户端验证**（mihomo、sing-box 本体），只用 sing-mux 库自己的客户端测过；上线后用真 mihomo 连一次。

- Shadowsocks UDP over TCP `client_udp_over_tcp`（批 5a）：Clash Meta 写 `udp-over-tcp: true` + `udp-over-tcp-version: 2`，sing-box 写 `udp_over_tcp: {enabled: true, version: 2}`；Premium、Stash（`stash.go` 删两项）及其余格式不写。守卫 `render/ss_uot_test.go`。**没有真客户端验证**。

## hysteria2 端口跳跃（2026-11-11）
- `render/hysteria2_hop.go`，只出官方文档与源码确认过的写法：Clash Meta `ports`（主端口在前、区间用横线）+ `hop-interval` 整秒数（mihomo 不认 "30s"）；sing-box 只给 UA 认得出内核 ≥ 1.11 的（`singboxHy2Hop`，在 `renderSingbox` 里调）：`server_ports` 用冒号区间（单个端口写 `c:c`、带主端口），删掉互斥的 `server_port`，`hop_interval` 写 `Ns`。hysteria2:// 链接（官方多端口写在 host 里、`mport` 不是官方参数）、Stash（`stash.go` 删 `ports` / `hop-interval`）与其余格式不出。Config 里有没有 hop_ports 由 node 投放侧按节点端能力决定（module-node-protocol「端口跳跃」）。守卫 `render/hysteria2_hop_test.go`。**没有真客户端验证**，第二阶段真机验收时补。

> 从 `subscription-render.md` 拆出，按路径单独加载，文字未改。
