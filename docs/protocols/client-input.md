# 客户端单节点导入契约（Pandora 扩展 v1）

状态：本地开发，不改变面板下发、UA 或客户端现有订阅导入策略。

## 范围

`pandora-core --import-node mihomo|clash-meta|sing-box` 从 stdin 读一个不超过 1 MiB 的节点，stdout 输出 `{name,type,settings}` 中立远端节点。输出含远端口令，**必须由宿主捕获或重定向至私有文件，不进入普通日志**。它不是完整 config v1；宿主还要分配回环 listen 和随机本地认证，不能直接拿输出当启动配置。

`--import-node` 与 `--version/--check/--config` 互斥；错误只输出 `node_input_invalid`（退出码 3），不回显输入。普通启动失败代码见 [核心契约](clientcore.md)。输入只接受单节点；拒绝完整 proxies/outbounds、DNS、规则、策略组、provider 和脚本，不自动下载引用内容。

Mihomo/Clash Meta 共用 YAML 输入适配；sing-box 用 JSON。两者的 `type: hy3` 和 `pandora` 对象都是**本产品扩展**，不是 stock 第三方核心已经支持的协议。这里的版本 1 是我们自己的节点扩展契约，不是第三方内核版本；尚未建立跨第三方版本全面兼容认证。

Xray/XrayR：尚无已冻结的自研协议节点表达，`--import-node xray` 明确拒绝。不编造 settings.servers 或把 XrayR 服务端配置当客户端格式。Fless/Fraw 使用下节的显式Pandora扩展导入；这不改变服务端入站/面板reserved状态。

## Fless / Fraw 显式扩展（开发中）

两协议不猜测第三方原生字段。Mihomo/Clash Meta外层只接受 `name`、`type`、`pandora`；sing-box把 `name` 换成 `tag`。`pandora` 必须是 `{"version":1,"settings":{…}}`；settings分别严格解码为FlessConfig/FrawConfig，再交给实际出站解析器校验。未知字段、重复键、任意层null、小数整数、错误版本与尚未实现的模式全部拒绝；不忽略外层server、TLS或其它安全字段。

```yaml
name: Fraw 示例
type: fraw
pandora:
  version: 1
  settings:
    endpoint: https://signal.example.test
    user: '<用户标识>'
    password: '<远端凭据>'
    candidate_ips: ['192.0.2.1']
    mode: datachannel
    signaling: https
    wire_version: 1
```

Fless settings使用[协议配置](fless.md)中的server/server_port=443/password/server_name/public_key/short_id/carrier/wire_version，以及显式topology/scope/user_id/downlink/fragment；每条路径独立校验。Fraw只接受[Fraw动态DataChannel配置](fraw.md)，不导入尚未接线的预共享/媒体。示例均是虚构数据，正式凭据必须由宿主私有输入。

中立输出的settings仍为JSON对象，不因Go内存表示改为RawMessage而变成字符串或base64；各协议输入先经强类型转换，不直接透传未知JSON。原HY3输入和输出JSON保持不变，口令首尾空白保留。该扩展不是stock Mihomo/sing-box已原生实现自研协议的声明。

## HY3 字段矩阵

| 语义 | Mihomo / Clash Meta 单节点 | sing-box 单出站 | 中立字段及规则 |
|---|---|---|---|
| 名称 | name | tag | name，非空，≤256 字节 |
| 协议 | type | type | 仅 hy3 |
| 服务器 | server | server | server，不在导入时解析 DNS |
| 端口 | port | server_port | 1–65535 整数；小数拒绝，不截断 |
| 远端凭据 | password | password | 原字节保留，含首尾空白 |
| TLS 名称 | sni | tls.server_name | server_name；缺省回落 server |
| TLS 启用 | HY3 隐含 TLS | tls.enabled=true 必填 | 不允许降为明文 |
| 跳过链验证 | skip-cert-verify | tls.insecure | insecure，缺省 false |
| UDP | 缺席或 true | 不接受 network 限定 | 暂不支持导入禁用 UDP 语义 |
| 私有协议设置 | pandora | pandora | 下表；未知字段拒绝 |

`pandora` 子对象：`mode`、`caps`、`fec_group`、`obfs`、`obfs_password`、`tcp_fallback`、`certificate_sha256` 对应同名中立字段，所有合法组合继续经过现有 HY3 配置校验，不建立第二套协议规则。

- `mode` 仅 turbo；能力仅 FEC/obfs2/显式 TCP fallback；fec_group 是 2–32 整数，需 fec。
- `obfs` 仅 obfs2，与 obfs_password 成对；TCP fallback 不叠加 obfs。
- `certificate_sha256` 是证书 DER 的 64 位十六进制 SHA-256。不是 ClientHello 指纹，也不是 SPKI 公钥哈希。
- `fingerprint`、`client-fingerprint`、`certificate_public_key_sha256`、REALITY/ECH、detour、拨号接口、带宽单位、端口跳跃等未映射字段均拒绝，不能忽略它们后连到不同的安全/网络语义。
- 不设置多种别名；未知字段、重复键、多份文档、错误类型拒绝。JSON 及规范化 YAML 限嵌套 32 层；YAML 使用现有库的严格键检查/别名限制，标量转 JSON 后严格类型解析，防止 yaml.v2 将小数端口转成整数。

## 示例（虚构数据）

```yaml
name: HY3 示例
type: hy3
server: node.example.test
port: 443
password: '<远端凭据>'
sni: node.example.test
udp: true
pandora:
  caps: fec
  fec_group: 8
```

```json
{"tag":"HY3 示例","type":"hy3","server":"node.example.test","server_port":443,"password":"<远端凭据>","tls":{"enabled":true,"server_name":"node.example.test"},"pandora":{"caps":"fec","fec_group":8}}
```

## 验收边界

Fless/Fraw扩展的等价输入/拒绝矩阵见 `clientinput/protocol_test.go`，CLI实际入口见 `cmd/pandora-core/import_test.go`。`kernel/protocol_clientcore_test.go`将导入结果送入真实认证SOCKS5核心，`fless_integration_test.go`三carrier与`fraw_integration_test.go` HTTPS/WSS路径已通过Linux三轮race，含TCP FIN、UDP64/1200/3000、拒绝/撤销/计量；Fraw两种CLI导入又经独立Mihomo/pandora-core进程各三轮race验收通过（TCP/UDP/测速/错凭据与pin/核心退出），见[核心验收](clientcore.md#fraw-动态模式独立进程验收)；Fless独立Mihomo仍未验。

等价输入与拒绝矩阵见 `pdnd/clientinput/input_test.go`；CLI 实际入口见 `cmd/pandora-core/import_test.go`；导入后到真实 HTTP/3 服务端的 TCP/UDP 回环见 `clientcore/input_interop_test.go`。这些不是外部 Mihomo 二进制或 Windows/Android 真机验收。真实进程用例在 `kernel/hy3_mihomo_interop_test.go`，必须提供审核过的外部二进制/哈希才执行；skip 不能算已互通。2026-11-14 已用官方 Mihomo v1.19.33 Linux 验证两种扩展格式经实际 CLI 导入后进入独立 pandora-core，再经 Mihomo 完成 TCP/UDP/测速及失败路径，各3轮 PASS。版本、摘要和边界见 [核心验收记录](clientcore.md)。这不是 sing-box 原生执行 HY3，也不是 Windows/Android App 验收。
