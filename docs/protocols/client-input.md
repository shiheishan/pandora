# 客户端单节点导入契约（Pandora 扩展 v1）

状态：本地开发，不改变面板下发、UA 或客户端现有订阅导入策略。

## 范围

`pandora-core --import-node mihomo|clash-meta|sing-box` 从 stdin 读一个不超过 1 MiB 的节点，stdout 输出 `{name,type,settings}` 中立远端节点。输出含远端口令，**必须由宿主捕获或重定向至私有文件，不进入普通日志**。它不是完整 config v1；宿主还要分配回环 listen 和随机本地认证，不能直接拿输出当启动配置。

`--import-node` 与 `--version/--check/--config` 互斥；错误只输出 `node_input_invalid`（退出码 3），不回显输入。普通启动失败代码见 [核心契约](clientcore.md)。输入只接受单节点；拒绝完整 proxies/outbounds、DNS、规则、策略组、provider 和脚本，不自动下载引用内容。

Mihomo/Clash Meta 共用 YAML 输入适配；sing-box 用 JSON。两者的 `type: hy3` 和 `pandora` 对象都是**本产品扩展**，不是 stock 第三方核心已经支持的协议。这里的版本 1 是我们自己的节点扩展契约，不是第三方内核版本；尚未建立跨第三方版本全面兼容认证。

Xray/XrayR：尚无已冻结的 HY3 节点表达，`--import-node xray` 明确拒绝。不编造 settings.servers 或把 XrayR 服务端配置当客户端格式。Fless/Fraw 不导入、不注册。

## 字段矩阵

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

等价输入与拒绝矩阵见 `pdnd/clientinput/input_test.go`；CLI 实际入口见 `cmd/pandora-core/import_test.go`；导入后到真实 HTTP/3 服务端的 TCP/UDP 回环见 `clientcore/input_interop_test.go`。这些不是外部 Mihomo 二进制或 Windows/Android 真机验收。真实进程用例在 `kernel/hy3_mihomo_interop_test.go`，必须提供审核过的外部二进制/哈希才执行；skip 不能算已互通。2026-11-14 已用官方 Mihomo v1.19.33 Linux 验证两种扩展格式经实际 CLI 导入后进入独立 pandora-core，再经 Mihomo 完成 TCP/UDP/测速及失败路径，各3轮 PASS。版本、摘要和边界见 [核心验收记录](clientcore.md)。这不是 sing-box 原生执行 HY3，也不是 Windows/Android App 验收。
