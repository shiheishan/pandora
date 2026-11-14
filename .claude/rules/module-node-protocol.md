---
paths:
  - "panel/internal/module/node/protocol/**"
---

# 节点协议配置

## 协议名单的单一事实源
- 协议名单、传输与安全能力、DNS-01 托管商及凭据方案在 `nodeapi/protocols/protocols.json`（语言无关数据，`nodeapi/protocols` 包 embed 读入）。pdnd 的 `kernel/capabilities.go`、面板的 `stableTypes`、`DNSProviders` 都从它读，不再各存一份，也没有源码正则对齐脚本。
- 预留协议（2026-11-14，hy3 / fless / fraw）：`protocols.json` 里 `status: reserved`，`protocols.All` / `Names` 跳过（不进 pdnd 能力矩阵与 `stableTypes`），`ReservedNames` 单列。面板 `protocol/reserved.go`：`reservedSchemas` 的字段是占位（hy3 抄 hysteria2 加 `hy3_mode`，fless 是 REALITY + 承载方式 + 非对称下行，fraw 只有 network），表单在 `reservedForms`（`withForms` 回落到它），`Validate` 走宽松的 `validateReservedRaw`（键、类型、枚举，hy3 查能力名与 masque/auto 不配 obfs）；`ListenL4` 见 `port_l4.go`；handler 的 schema 接口与假后端导出是 `Schemas()` 加 `ReservedSchemas()`。能存草稿，上线与批量启用 409 `nodeReservedActivateMsg`（`service/nodes_lifecycle.go`，假后端逐字副本），订阅不出。前端 `logic.isSelectable` 收 stable 与 reserved，下拉标「（预留）」（`protocolOptionLabel`）。转正：pdnd 实现适配器后把状态改 stable、字段搬进 `stableSchemas` 并接严格校验，删掉 reserved 里那一份。守卫 `protocol/reserved_test.go`、`nodeapi/protocols` 的 `TestReservedProtocolsSeparated`。
- 加协议：改 `protocols.json`、`protocol/schema.go` 加 `stableSchemas` 项、pdnd 注册适配器；`protocol/helpers_test.go` 检查名单与 schema 一致，`kernel` 的自检检查名单与适配器注册表一致。加 DNS 托管商：改 `protocols.json` 与 pdnd `certs/dnsproviders.go`（`certs/dnsproviders_names_test.go` 检查）。

## 敏感键与 PATCH
- 读接口用 `Redact`（`protocol/protocol.go`），键表 `sensitiveProtocolKey`（`schema.go`）；须覆盖各 schema 的 `SensitiveProperties`（`schema_test.go` 的 `TestSensitivePropertiesAreRedacted`）。
- PATCH 的 `protocol_config` 整体替换；缺席的敏感键由 `PreserveSecrets` 从旧值补回（`secrets.go`），规则与 `Redact` 对称；显式给的值（含空）以请求为准；数组长度变了不补；`secretGates`（如 `mask_password`↔`mask`）开关变了不补。
- 开关键本身不要进 `sensitiveProtocolKey`（`secrets_test.go` 的 gated 用例）。

## 校验与内核
- 收紧规则在 `validate_policy.go`、`validate_kernel.go` 等。节点没有 `kernel` 字段（2026-10-14 迁移 00034 删列）：节点端只有 NativeCore，`Validate` 不再收内核参数。
- `fallback` 形状与 pdnd `kernel/probe_fallback.go:parseProbeFallback` 一致（`validate_policy.go` 注释）；面板另拒回环/私网；Trojan 回落只在 tcp（`validateTrojanFallbackNetwork`）。回落只进节点配置文档，不进订阅（`policy_test.go` 下发形状断言）。
- mKCP MTU 576–1460 与 `validate_mkcp.go` 的 `mkcpMinMTU`/`mkcpMaxMTU` 须与 pdnd `kernel/mkcp_transport.go` 一致；`TestMKCPMTUBoundsMatchNodeAgent` 数值写死，改一边要改另一边。

## Shadowsocks 加密方式
- `shadowsocksMethods` = 经典 AEAD 三种（`shadowsocksAEADMethods`）+ `ss2022Methods`（`2022-blake3-aes-128-gcm` 16 字节、`2022-blake3-aes-256-gcm` 32 字节，`protocol/ss2022.go` 的 `SS2022KeyLen`）。`2022-blake3-chacha20-poly1305` 不开放：多用户靠 SIP023 身份头，身份头用 AES 块加密，chacha20 版做不了，客户端给多段密钥直接报错。
- ShadowTLS 的内层 `method` 只收经典三种（schema 枚举与 `validate_kernel.go` 都用 `shadowsocksAEADMethods`）。
- schema 仍不收 `password`：2022 的服务端身份密钥由 node service 派生后只进配置文档与订阅线路（`node/service/ss2022.go`）。表单说明 `ss2022CipherHint`（`schema_hints.go`）。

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

## 其它
- 前端假后端的 `panel/frontend/dev/mock/admin/node-schemas.ts` 是 schema 响应的原样导出：改了 schema 或 handler 的 DTO，`TestMockNodeSchemasMatchGo`（node/handler）会红，按它的提示加 `-update` 重导。
- 表单说明在 schema `Hints`（`schema_hints.go`）；`policy_test.go` 的 `TestSchemaEnumsMatchPolicyLists` 要求 hint 指向真实字段。
- ECH（`protocol/ech.go`）：`GenerateECHKey` 出的 ECHConfigList 与 Xboard 同格式（版本 0xfe0d、X25519、套件 (1,1)(1,3)、max_name_len 0、扩展为空，只放一个 ECHConfig）；`ECHCapable` / `ECHUnsupportedReason` 按**翻译后的内核配置**判（vless/vmess/trojan 要 `tls == true` 且非 REALITY、network 非 xhttp-h3/mkcp；anytls 要有证书；naive 要 TLS），节点端 `kernel/inbound_tls_ech.go` 的取值范围与它一致。
- `country_code` 只在管理端节点 DTO 输出（`panel/internal/module/node/handler/dto_inventory_nodes.go`）；门户与订阅（`panel/internal/module/subscription/`）的任何接口都不得输出（产品「保留规则 3」）。

## 证书来源 cert_mode（10-20）
- 带证书的 10 个协议（hysteria2、juicity、socks、http、naive、tuic、anytls、trojan、vless、vmess）有 `cert_mode`：`acme` / `file`，缺省按 file（旧数据不迁移）。vless / vmess 的证书只在普通 TLS（xboard `tls=1`，翻译成内核 `tls=true`，不带 `security`）时用，`UsesCertificate` 与 trojan 同判；校验在 `validate_policy.go` 的 `validateStreamTLS`（要证书来源、`cert_path`/`key_path` 成对、自动申请只在开了 TLS 时有意义；VLESS 的 TLS 不支持 xhttp / xhttp-h3，节点端 `vless.go` Validate 同口径）；Vision 流控在 tcp 上 REALITY 或普通 TLS 都可（`validateVLESSFlow`，面板不自动填）。xhttp-h3 自带 QUIC、证书仍只手填（API 写入），表单不出现。
- anytls 默认也是证书 TLS（`requireAnyTLSCertificate`），但选了 `security=reality` 就不要证书：`UsesCertificate` 为假、不开 ECH、校验拒绝同时填 `cert_mode` / 证书路径 / `tls=true`（`validate_kernel.go` anytls 分支）。没有照 vless / trojan 把 `tls` 改成 0/1/2 三态，是为了不动存量节点里的布尔 `tls`。
- h2 传输（vless / vmess / trojan）：`validateH2NeedsTLS` 要求 TLS 或（仅 VLESS）REALITY；`realityNetworks` 含 h2；`path`/`host` 走和 ws 一样的 `network_settings.path` / `headers.Host` → 内核 `path` / `host`。
- schema 的 `Required` 含 `cert_mode` 与证书路径，只给前端用：被 `show_if` 藏起来的必填不拦保存；后端在 `validate_kernel.go` 按模式校验（`certModeOf`：acme 时填了路径反而报错，取值只认两种）。表单新建默认 acme，路径与 `allow_insecure` 只在 file 时显示（`certModeFields`、`clientTLSFieldsForCertMode`）；acme 不许 `allow_insecure=true`（`takeClientTLSHints`）。
- `protocol/cert.go`：`UsesCertificate` / `CertMode` / `CertIdentifier`（SNI 否则节点地址）/ `NormalizeCertIdentifier`（与 pdnd `core` 同口径）/ `CertIdentifierProblem`（拦内网与保留 IP、单段名、通配符、内网后缀）/ `ValidateCertIdentity`（service 保存节点时按地址再查）。

## DNS-01 验证 cert_challenge / dns_provider / dns_env
- 只在 `cert_mode=acme` 的 10 个协议上有：`cert_challenge`（`http` 缺省 / `dns`）、`dns_provider`（`protocol/cert_dns.go` 的 `DNSProviders`，读自 `nodeapi/protocols/protocols.json`，16 家，键与 pdnd `certs/dnsproviders.go` 一致，节点端测试守着）、`dns_env`（JSON 对象：环境变量名 → 密钥）。三个属性由 `withDNSChallenge` 统一补进 schema（含 `Enums` / `PropertyTypes=json` / `SensitiveProperties` / `Hints`），不写进各协议字面量。
- 内核校验器是严格解码，不认这三个键：`validateForm` 先 `takeCertChallenge` 剥出来单独校验（同 `takeClientTLSHints`），错误键直接用表单路径。规则：file 模式带它们报错；`dns` 必须选托管商并带齐该托管商某一组必填变量（`dnsCredentialsComplete`，变量名取自 lego v5.5.2 源码）；变量名 `^[A-Z][A-Z0-9_]{0,63}$` 且不是进程级变量（`dnsEnvDenied`，与 pdnd `certs/dnsproviders.go` 同口径），≤16 项、值是 ≤2048 字节的字符串；选 http 时不许带 `dns_provider` / `dns_env`。
- 证书名字是 IP 时 dns 不可用：`ValidateCertIdentity` 与 `config_docs.go` 都查（`CertDNSProblem`）。
- `dns_env` 是敏感键（`sensitiveProtocolKey`）：读接口抹掉，`preserveSecrets` 在编辑时补回，但受 `secretGates` 约束——`cert_challenge` 或 `dns_provider` 变了、或不再是 acme，就不补，免得旧凭据被带进 http 或别的托管商。前端 `REDACTED_KEYS` 同步含 `dns_env`。
- 配置文档只在 acme+dns 时带这三个键，其余一律删（`buildNodeConfigDoc`），凭据不会多下发。

## 客户端专属参数 client_*（2026-11-03，pdnd 优化步骤 2）
- 只进订阅、节点端不读的参数，键一律以 `client_` 开头，表在 `protocol/client_params.go` 的 `clientParams`（按协议：键、中文名、说明、取值范围，取值抄 mihomo 文档）。`withClientParams` 补进 schema（允许的键、枚举、类型、说明），`clientParamFields` 补进表单（全部高级参数）；`validateForm` 用 `takeClientParams` 先剥出来单独校验（别的协议的 `client_*` 键报错），再交严格解码的内核校验器；`buildNodeConfigDoc` 调 `StripClientParams`，不下发到节点。
- 现有：hysteria2 `client_bbr_profile`；tuic `client_udp_relay_mode`、`client_reduce_rtt`；anytls `client_idle_session_check_interval`、`client_idle_session_timeout`、`client_min_idle_session`；mieru `client_multiplexing`、`client_handshake_mode`；vless / vmess / trojan / shadowsocks 共用 `muxClientParams`（2026-11-10）：`client_mux_protocol`（h2mux / smux / yamux，空 = 关）、`client_mux_max_connections`（1–64，用户实测 h2mux 12–16 最好）、`client_mux_padding`（默认关），后两项 `show_if` 复用开着才显示。VLESS 带 `flow` 又开复用 → 422 `client_mux_protocol`（客户端不许 Vision 与复用同开）。节点端 pdnd 自动认 sing-mux，不需要节点配置。渲染侧对应表在 `subscription/render/clash_client_params.go`（只输出填了的，非 Premium），键名两边一一对应；复用写 Clash Meta `smux`、sing-box `multiplex`（`muxOptions`，渲染侧再挡一次 Vision），Stash 删掉 `smux`，其余格式不写。加参数两处一起改，再 `-update` 重导前端假后端。

## 自签证书 cert_mode=self（2026-11-03，新建节点的缺省）
- `cert_mode` 取值 `self` / `acme` / `file`，表单与新建缺省是 `self`（存量节点不动，没有 cert_mode 的旧数据仍按 file）。`certModeOf` 对 self 与 acme 都返回 true（都不要证书路径），带路径报错；self 不能带 DNS 验证三件套（`takeCertChallenge` 只许 acme）。
- 证书由面板生成，不是节点：`node/service/self_cert.go`（ECDSA P-256、10 年、私钥经 echSealer 封存，表 `node_self_certs`，迁移 00095）。节点保存（建、改协议配置）时 `ensureSelfCert` 在事务里生成，**只在没有证书时生成，节点地址变了不重签**（客户端按指纹钉扎、不看名字，重签会换指纹）。配置文档 `cert_mode=self` + 内联 `cert_pem` / `key_pem`（保留键，协议配置不能顶替）；没有证书的 self 节点文档生成失败，该节点被跳过。
- 订阅：线路 Config 带 `cert_fingerprint`（证书 DER 的 SHA-256 小写 hex，`repo.DeliveryNodes` 标量子查询取），渲染侧 `selfCertPin`：Clash 写 `fingerprint`，同时 `skip-cert-verify: true` 兜底给不能钉扎的客户端；sing-box 只写 `insecure`（`certificate_public_key_sha256` 要 1.13+，老核心见到未知字段整份失败，暂不写）。
- 节点端（pdnd）需要认识 `self`：旧版 pdnd 把它当 file，会因缺路径起不来入站，所以 self 节点所在服务器须先升级 pdnd。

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
