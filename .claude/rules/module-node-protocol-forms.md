---
paths:
  - "panel/internal/module/node/protocol/schema_form*"
  - "panel/internal/module/node/protocol/schema_field_hints*"
  - "panel/internal/module/node/protocol/schema_hints*"
  - "panel/internal/module/node/protocol/client_params*"
---

# 节点协议配置：表单元数据、字段说明与客户端专属参数

## 表单元数据（10-16）
- `Schema.Note` 与 `Schema.Fields`（`schema_form.go` 的 `protocolForms`，`Schemas()` 经 `withForms` 挂上；不写进 `schema.go` 的字面量，免得碰对齐门）。`Fields` 按显示顺序、每个 `AllowedProperties` 恰好一项：`label` 中文名、`advanced` 高级参数（默认折叠）、`show_if`（键是另一字段路径，值按表单字符串比较，布尔 "true"/"false"、未填 ""，各键同时满足才显示）、`default`、`placeholder`、`option_labels`（"" 键是选填枚举「不选」项的文字）。
- `default` 给推荐且能通过校验的值（uxfix-node 10-21 改）：照缺省预填、折叠隐藏字段后，`Validate` 只许在没有缺省、必须由管理员填的字段（REALITY 目标站 / SNI / 密钥对 / short id、Shadowsocks 加密方式之类）上报错，守卫 `TestSchemaFormDefaultsValidate`。现行：VLESS `tls=2`（REALITY）+ `network=tcp` + `flow=xtls-rprx-vision`；Trojan `tls=1` + `cert_mode=acme`；tuic 拥塞控制缺省 cubic 只写进选项文字；shadowtls method 缺省按 pdnd 是 aes-256-gcm、`wildcard_sni` 缺省 off。改 pdnd 的缺省要同步这里；`note` / `hints` 写清哪种组合「保存会被拒绝」，前端照原文显示。
- 严格解码（`validateKernelShape`）的结构体要收下 `AllowedProperties` 里的每个键：漏收的键表单一填就整份 422「包含不支持的字段」（10-21 前 shadowtls 的 `wildcard_sni` 就是这样，缺省 off 也存不进去）。`wildcard_sni` 只认 off / authed / all（与 pdnd `shadowTLSWildcardSNI` 同组）。
- `Validate` 的 422 键已映射回表单路径（如 REALITY 报 `protocol_config.reality_settings.server_name`，不是内核的 `server_names`），假后端照这个键写。
- 表单表里的额外说明经 `withForms` 补进 `Hints`（只补没有的键）；`schema_form_test.go` 钉住：路径集合与 `AllowedProperties` 相同、必填不能高级、`show_if` / `option_labels` / `default` 的取值合乎枚举与类型。加字段要同时登记表单元数据。

## 字段说明（2026-11-03，用户：「协议参数说明」）
- 每个常用（非高级）字段都要有一句大白话说明，守卫 `TestEveryPrimaryFieldHasHint`（非空、≤260 字）。通用说明按字段路径写在 `protocol/schema_field_hints.go` 的 `fieldHintDefaults`，个别协议用 `fieldHintOverrides` 覆盖（vless / vmess / trojan 的传输方式讲套 CDN，hysteria2 / tuic / juicity 的传输方式写固定 UDP，vmess 的加密方式，trojan 的 tls，tuic 的拥塞控制，mieru 的传输方式）；`withForms` 末尾调 `withFieldHints`，只补还没有的键，`schema.go` 与 `protocolForms` 里单独写的说明优先。新加协议字段要么有通用路径、要么在 `protocolForms` 的 hints 里写，否则这条守卫红。
- 说明只写能确认的事实；拿不准的字段写「不懂就保持默认」，不编效果。改 schema 说明后要 `-update` 重导前端假后端 `node-schemas.ts`。
- 后台节点详情「协议参数」只读摘要每一项下面也显示这句说明（`SummaryRow.hint`，来自 schema hints），编辑表单里本来就显示。

## 客户端专属参数 client_*（2026-11-03，pdnd 优化步骤 2）
- 只进订阅、节点端不读的参数，键一律以 `client_` 开头，表在 `protocol/client_params.go` 的 `clientParams`（按协议：键、中文名、说明、取值范围，取值抄 mihomo 文档）。`withClientParams` 补进 schema（允许的键、枚举、类型、说明），`clientParamFields` 补进表单（全部高级参数）；`validateForm` 用 `takeClientParams` 先剥出来单独校验（别的协议的 `client_*` 键报错），再交严格解码的内核校验器；`buildNodeConfigDoc` 调 `StripClientParams`，不下发到节点。
- 现有：hysteria2 `client_bbr_profile`；tuic `client_udp_relay_mode`、`client_reduce_rtt`；anytls `client_idle_session_check_interval`、`client_idle_session_timeout`、`client_min_idle_session`；mieru `client_multiplexing`、`client_handshake_mode`；vless / vmess / trojan / shadowsocks 共用 `muxClientParams`（2026-11-10）：`client_mux_protocol`（h2mux / smux / yamux，空 = 关）、`client_mux_max_connections`（1–64，用户实测 h2mux 12–16 最好）、`client_mux_padding`（默认关），后两项 `show_if` 复用开着才显示。shadowsocks 另有 `client_udp_over_tcp`（批 5a，布尔）：服务器不是所有在线实例都报 `ss_uot_v1` 时，node 线路 `gateSSUoT`（`service/ss_uot_gate.go`）去掉这一项、节点照常出。VLESS 带 `flow` 又开复用 → 422 `client_mux_protocol`（客户端不许 Vision 与复用同开）。节点端 pdnd 自动认 sing-mux，不需要节点配置。渲染侧对应表在 `subscription/render/clash_client_params.go`（只输出填了的，非 Premium），键名两边一一对应；复用写 Clash Meta `smux`、sing-box `multiplex`（`muxOptions`，渲染侧再挡一次 Vision），Stash 删掉 `smux`，其余格式不写。加参数两处一起改，再 `-update` 重导前端假后端。

> 从 `module-node-protocol.md` 拆出，按路径单独加载，文字未改。
