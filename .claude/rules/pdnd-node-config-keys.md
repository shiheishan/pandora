---
paths:
  - "pdnd/node/config_*"
  - "pdnd/node/server_config*"
  - "proto/pandora/node/**"
  - "panel/internal/module/node/protocol/kernel_config*"
---

# 节点配置文档（NodeConfig.config_json）里节点端读取的键

面板按这张表组装文档；这里没有的键节点端不读。协议由 `NodeConfig.node_type` 决定（文档里的 protocol 不读）。
文档整份作为 `core.InboundConfig.Raw` 交给内核；内核的 `rawString` 类帮手对下划线与大小写宽容，面板一律用下划线小写。

通用（`node/config_apply.go`）：

| 键 | 类型 | 说明 |
|---|---|---|
| `server_port` | 整数 1–65535，必填 | 入站端口。 |
| `listen_ip` | 字符串，可选 | 入站监听的本机 IP（批 3c，节点协议表单高级参数，所有协议通用）：IP 字面量，拒组播、带 zone；空、通配或缺省 = 全部地址。属入站键，改了重建入站；要节点报 `listen_ip_v1`，面板据此设门；面板另不收通配写法。 |
| `bandwidth_limit_mbps` | 整数，可选 | 节点总带宽上限（批 2b，节点协议表单高级参数，所有协议通用）：1–100000 Mbps，这个入站全部上游连接共用一个令牌桶、上下行合计，与按用户限速叠加；缺省或不合法 = 不限。属入站键，改了重建入站；要节点报 `bandwidth_limit_v1`，面板据此设门。 |
| `outbounds` | 数组，可选 | 每项 `tag`、`type`（字符串，必填）、`settings`（对象，可选，按出站类型解析）。`type: group` 是出站组（批 3a，要节点报 `outbound_group_v1`）：settings 只认 `members`（1–16 个同份配置里的普通出站或 `direct`，不能是 block、不能是组）、`strategy`（`fallback` 默认 / `hash` 按用户号 rendezvous 固定）、`probe_url`（只收 http，默认 cp.cloudflare.com/generate_204）、`probe_interval_s`（5–600 整数，默认 30）；成员非法整表拒绝。任意非组、非拦截出站的 settings 可带 `send_through`（批 3c，源 IP，要节点报 `send_through_v1`，面板据此设门）：`direct` 出站的 socket 绑这个 IP，socks / http / shadowsocks 连上游那一跳从它发出；IP 字面量，拒通配、组播、带 zone，非法整表拒绝。 |
| `routes` | 数组，可选 | 每项 `outbound`（必填，引用 outbounds 的 tag）、`matcher`（对象，可选）。匹配器键见 `pdnd/route/rule.go`；`app_protocol`（嗅探出的应用层协议，批 1d-1）要节点报 `sniff_v1`，面板据此设门。`audit`（正整数，可选，批 1e）是审计编号：命中这条规则的连接按（订阅, 编号）计次数，经 `audit_v1` 上报；负数整表拒绝。 |
| `final` | 字符串，可选 | 没命中规则时走的出站。outbounds / routes / final 都不给 = 没配分流（直出）；给了空的 = 清空已有规则。 |
| `chain` | 对象，可选 | 入口链式组（11-18）：`group_id`、`members:[{code}]`。节点端给每个用户对每个编号多派生一个别名凭据（`HMAC(用户UUID, "pandora-chain-v1\0组\0编号")` 成 UUID，面板 `render.ChainCredential` 同算法），别名与本人同 uid，认到别名的连接带 `ChainCode`；与 outbounds/routes 一样属分流键，成员增减只热换别名、不重建入站。路由 matcher 用 `chain_code`（正整数）。mieru 入口不支持。 |
| `rule_sets` | 对象，可选 | 分流规则集（批 1b）：`{名字: 摘要}`，摘要是 64 位小写 hex，内容经会话 `RuleSets` 消息单独下发（见 `pdnd-node-panel.md`「分流规则集」）。路由 matcher 用 `rule_set`（名字或名字数组，命中任一集合即可；集合内域名类与网段是或关系）。引用的名字不在 `rule_sets` 里整表拒绝；本机还没有对应内容时配置失败、原因 `rule_set_missing`，规则集到了立即重试。属分流键，只改它走热换。geoip / geosite matcher 已删，大列表一律经规则集。 |
| `cert_mode` | 字符串，可选 | `acme`（节点端自动申请）/ `file`（缺省）。只对带证书的协议有意义（见下「TLS 证书」）。 |
| `cert_identifier` | 字符串，acme 时必填 | 证书名字：SNI，没有就用节点地址（面板 `config_docs.go` 写入，协议配置里夹带的会被删掉）。 |
| `cert_challenge` / `dns_provider` / `dns_env` | 字符串 / 字符串 / 对象，可选 | 仅 `cert_mode=acme` 时有意义：`cert_challenge=dns` 走 DNS-01，`dns_provider` 选托管商，`dns_env` 是它要的环境变量（名 → 密钥）；缺省 HTTP-01。面板只在 acme+dns 时写这三个键。 |
| `ech_keys` | 数组，可选，≤8 项 | ECH 服务端密钥（迁移 00045）：每项 `config`（base64，单个 ECHConfig，版本 0xfe0d）、`private_key`（base64，32 字节 X25519）、`send_as_retry`（布尔，只有当前钥为 true）。面板只给能用 Go 标准库 TLS 的入站下发（vless/vmess/trojan 普通 TLS、AnyTLS、naive 等，不含 REALITY 与 QUIC 类）；节点端在 `loadInboundTLSConfig` 与 AnyTLS 的 TLS 配置上装 `EncryptedClientHelloKeys`，开了即只收 TLS 1.3（`kernel/inbound_tls_ech.go`）。轮换后旧钥在过渡期内仍下发，供拿着旧订阅的客户端解密。 |

共用块（`kernel/`）：

- `network`：tcp（缺省）/ ws / httpupgrade / grpc / h2 / xhttp / xhttp-h3 / mkcp / udp，按协议取值，见 `kernel/capabilities.go` 的能力矩阵。
  - ws、httpupgrade：`ws_path`（没有就读 `path`）、`host`（没有就读 `server_name`）。
  - h2（vless / vmess / trojan，`kernel/h2_transport.go`）：`path`（缺省 `/`）、`host`（可逗号分隔多个，没配就不查 :authority；REALITY 下另外接受 REALITY server name）。TLS 按 ALPN 协商 h2，REALITY 与明文由客户端直接发 HTTP/2 前言；HTTP/1.1、错路径、错 host 一律 404。请求体是上行、响应体是下行，不分帧（不同于 gRPC）。面板只放行 TLS / REALITY 上的 h2。
  - grpc：`grpc_service_name` 或 `grpc_path`、`host`。
  - xhttp / xhttp-h3：`host`、`path`、`mode`、`sc_max_buffered_posts`、`sc_max_each_post_bytes`、`sc_min_posts_interval_ms`、
    `sc_stream_up_server_secs`、`server_max_header_bytes`、`uplink_http_method`、`uplink_chunk_size`、
    `session_placement` / `session_key`、`seq_placement` / `seq_key`、`uplink_data_placement` / `uplink_data_key`；
    xhttp-h3 不走 REALITY 时要 cert_path、key_path。
  - mkcp：`kcp_settings` 对象（`mtu`、`tti`、`uplink_capacity`、`downlink_capacity`、`congestion`、`read_buffer_size`、
    `write_buffer_size`、`seed`、`header.type`、`mask` / `mask_password`，或 mask 数组每项的 `type` 与 `settings.password`）。
- TLS 证书：`cert_mode` 为 `acme` 时要 `cert_identifier`（面板算好的证书名字，域名或 IP，已规整），不许带 `cert_path` / `key_path`；
  否则（`file` 或缺省）`tls`（布尔）为真时要 `cert_path`、`key_path`（节点机上的文件路径）。检查与取证书在 `kernel/inbound_cert.go`；file 证书握手时每 60 秒最多查一次两个文件的修改时间与大小，变了重新加载，失败保留旧证书只记日志（批 4，`inbound_cert_reload.go`）。规整口径
  `core.NormalizeCertIdentifier` 与面板 `protocol.NormalizeCertIdentifier` 必须一致。vless / vmess 的普通 TLS（`tls=true`）面板已开放 acme 与 file 两种来源（vless 的 TLS 只在 tcp / ws / httpupgrade / grpc / mkcp 上，`vless.go` Validate 拒绝 xhttp；xhttp-h3 的证书只手填）。
- `security`：vless 是 none / reality（TLS 用 `tls` 键）；trojan 是 tls / reality；anytls 缺省是证书 TLS、`reality` 时走 REALITY（不要证书，不许同时 `tls=true`）；vmess 里是加密方式。
- REALITY（`security: reality`）：`dest`、`server_names`、`private_key`、`short_ids`、`max_time_diff`、`xver`。
- 探测回落 `fallback`：`"host:port"` 字符串（trojan、anytls、naive）。

按协议：

| 协议 | 读的键 |
|---|---|
| vless | network、security、tls / cert_path / key_path、REALITY 块、传输块 |
| vmess | network、security（加密方式）、tls / cert_path / key_path、`alterId`（只接受 0）、传输块 |
| trojan | network（tcp / ws / httpupgrade / grpc / h2 / mkcp）、security、tls / cert_path / key_path、REALITY 块、fallback、传输块 |
| shadowsocks | `method`（经典 AEAD 五种；2022 只认 `2022-blake3-aes-128-gcm` / `2022-blake3-aes-256-gcm`，`2022-blake3-chacha20-poly1305` 没有 SIP023 身份头，按「不支持的加密方式」拒绝启动入站）、`password`（只 2022 方法有：标准 base64 的服务端身份密钥 iPSK，解出长度必须等于方法的密钥长度，否则入站不启动；用户的 uPSK 由 UUID 算，见 pdnd-kernel 规则文件）；同端口总是 TCP+UDP，带 `network` 键即拒绝；`plugin` 非空即拒绝 |
| hysteria2 | network（只 udp）、cert_path、key_path（必填）、`obfs`（对象：`type: salamander`、`password`）、`up_mbps`、`down_mbps`、`ignore_client_bandwidth`（布尔，强制 BBR：服务端无视客户端声明的带宽、一律 BBR 并让客户端也走 BBR；与 sing-box 同名同义，为真时不能再带正的 `up_mbps` / `down_mbps`，面板与节点端都拒绝；每用户限速与它无关，hy2 / TUIC 的 TCP 子流与 UDP 会话都套用户桶）、`udp_timeout`、`udp_queue_size` |
| tuic | network（只 udp）、cert_path、key_path（必填）、`congestion_control`（cubic / new_reno / bbr）、`alpn`、`zero_rtt`、`auth_timeout`、`heartbeat`、`udp_timeout`；出现 `udp_over_stream` 即拒绝 |
| anytls | network（只 tcp）、security（缺省证书 TLS；`reality` 时读 REALITY 块、不读证书）、cert_path、key_path、`tls`、`padding_scheme`、fallback |
| juicity | network（只 udp）、cert_path、key_path（必填）、`congestion_control` |
| naive | network（只 tcp）、security、tls / cert_path / key_path、fallback |
| socks、http | network（tcp；socks 另可 udp）、security、tls / cert_path / key_path |
| shadowtls | network（只 tcp）、`password`、`version`（缺省 3）、`strict`、`server` 或 `handshake_server`（必须写成 host:port：配置文档摊平后 `server_port` 永远是入站端口）、`wildcard_sni`、`method`（内层 shadowsocks 方法） |
| mieru | `transport`（tcp / udp） |

数字一律经 `internal/confnum` 解析（JSON 数字与数字串都认）；时长类键（udp_timeout、auth_timeout、heartbeat、max_time_diff）
接受秒数或 Go 时长串。改内核读的键要同步这张表与面板的配置组装。

## 配置文档的 cert_mode=self（2026-11-03）
- `cert_mode: "self"` 时文档带 `cert_pem` / `key_pem`（面板生成的自签证书，PEM 文本），不带 cert_path / key_path；`core.InboundCertMode` 返回 `CertModeSelf`，`kernel/inbound_cert.go` 入站启动时 `tls.X509KeyPair` 解析一次，各协议共用。私钥只在面板（封存）、mTLS 通道与节点内存里，日志不得打印配置文档。

> 从 `pdnd-node-panel.md` 拆出，按路径单独加载，文字未改。
