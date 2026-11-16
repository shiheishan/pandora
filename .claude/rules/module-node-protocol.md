---
paths:
  - "panel/internal/module/node/protocol/**"
---

# 节点协议配置
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 表单元数据、字段说明、客户端专属参数 `client_*` → `module-node-protocol-forms.md`（`protocol/schema_form*`、`schema_field_hints*`、`schema_hints*`、`client_params*`）
> - 证书来源 cert_mode、DNS-01、自签证书、ECH → `module-node-protocol-certs.md`（`protocol/cert*`、`ech*`）
> - hysteria2 端口跳跃与 HY3 超集字段 → `module-node-protocol-hysteria2.md`（`protocol/hysteria2*`、`newproto*`）

## 协议名单的单一事实源
- 协议名单、传输与安全能力、DNS-01 托管商及凭据方案在 `nodeapi/protocols/protocols.json`（语言无关数据，`nodeapi/protocols` 包 embed 读入）。pdnd 的 `kernel/capabilities.go`、面板的 `stableTypes`、`DNSProviders` 都从它读，不再各存一份，也没有源码正则对齐脚本。
- 三协议 hy3 / fless / fraw（2026-11-15 转正，合同 `docs/protocols/integration.md`）：schema、表单、严格校验、翻译都在 `protocol/newproto.go`。hy3 由 hysteria2 的 schema 派生、多 `hy3_mode`（只有 hy3 收，masque/auto 不配混淆），校验共用 hysteria2 分支；fless 固定 443、REALITY 一组 + `carrier` + `topology`，非对称的 `additional_listeners` 表单只填 `{listen, carrier}`（`flessFormProblems`），翻译时 `expandFlessListeners` 补齐主入口 REALITY 参数，`security`/`wire_version` 固定；fraw 要 `candidate_ips`（只进订阅）与证书，`mode` 是 datachannel / media（media 另要 `fraw_media_v1`，11-15）。只给订阅的键经 `StripSubscriptionOnly` 不进配置文档（fless `public_key`，fraw `candidate_ips`/`server_name`/`allow_insecure`），pdnd 两协议是白名单严格校验。非对称 scope 不存库：`FlessScope(节点 id)`，向量钉在 `newproto_test.go`。原 reserved 预留机制已删（nodeapi `ReservedNames`、`reserved.go`、前端「（预留）」）。投放能力门在 node service `proto_gate.go`（见 module-node）。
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

## 其它
- 前端假后端的 `panel/frontend/dev/mock/admin/node-schemas.ts` 是 schema 响应的原样导出：改了 schema 或 handler 的 DTO，`TestMockNodeSchemasMatchGo`（node/handler）会红，按它的提示加 `-update` 重导。
- 表单说明在 schema `Hints`（`schema_hints.go`）；`policy_test.go` 的 `TestSchemaEnumsMatchPolicyLists` 要求 hint 指向真实字段。
- `country_code` 只在管理端节点 DTO 输出（`panel/internal/module/node/handler/dto_inventory_nodes.go`）；门户与订阅（`panel/internal/module/subscription/`）的任何接口都不得输出（产品「保留规则 3」）。
