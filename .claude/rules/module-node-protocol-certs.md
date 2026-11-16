---
paths:
  - "panel/internal/module/node/protocol/cert*"
  - "panel/internal/module/node/protocol/ech*"
---

# 节点协议配置：证书来源、DNS-01、自签证书与 ECH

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

## 自签证书 cert_mode=self（2026-11-03，新建节点的缺省）
- `cert_mode` 取值 `self` / `acme` / `file`，表单与新建缺省是 `self`（存量节点不动，没有 cert_mode 的旧数据仍按 file）。`certModeOf` 对 self 与 acme 都返回 true（都不要证书路径），带路径报错；self 不能带 DNS 验证三件套（`takeCertChallenge` 只许 acme）。
- 证书由面板生成，不是节点：`node/service/self_cert.go`（ECDSA P-256、10 年、私钥经 echSealer 封存，表 `node_self_certs`，迁移 00095）。节点保存（建、改协议配置）时 `ensureSelfCert` 在事务里生成，**只在没有证书时生成，节点地址变了不重签**（客户端按指纹钉扎、不看名字，重签会换指纹）。配置文档 `cert_mode=self` + 内联 `cert_pem` / `key_pem`（保留键，协议配置不能顶替）；没有证书的 self 节点文档生成失败，该节点被跳过。
- 订阅：线路 Config 带 `cert_fingerprint`（证书 DER 的 SHA-256 小写 hex，`repo.DeliveryNodes` 标量子查询取），渲染侧 `selfCertPin`：Clash 写 `fingerprint`，同时 `skip-cert-verify: true` 兜底给不能钉扎的客户端；sing-box 只写 `insecure`（`certificate_public_key_sha256` 要 1.13+，老核心见到未知字段整份失败，暂不写）。
- 节点端（pdnd）需要认识 `self`：旧版 pdnd 把它当 file，会因缺路径起不来入站，所以 self 节点所在服务器须先升级 pdnd。

## ECH
- ECH（`protocol/ech.go`）：`GenerateECHKey` 出的 ECHConfigList 与 Xboard 同格式（版本 0xfe0d、X25519、套件 (1,1)(1,3)、max_name_len 0、扩展为空，只放一个 ECHConfig）；`ECHCapable` / `ECHUnsupportedReason` 按**翻译后的内核配置**判（vless/vmess/trojan 要 `tls == true` 且非 REALITY、network 非 xhttp-h3/mkcp；anytls 要有证书；naive 要 TLS），节点端 `kernel/inbound_tls_ech.go` 的取值范围与它一致。

> 从 `module-node-protocol.md` 拆出，按路径单独加载，文字未改。
