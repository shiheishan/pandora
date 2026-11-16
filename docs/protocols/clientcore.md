# Pandora 客户端核心：HY3 / Fless / Fraw 开发中接线

状态：开发实现，尚未发行/部署，不代表 Windows/Android App 已接入。协议线格式见 [HY3 基线](hy3.md)。

## 架构与实际支持

```text
cmd/pandora-core -> clientcore（回环认证 SOCKS5）
                -> outbound（现有注册与 TCP/UDP 生命周期）
                -> HY3 / Fless / Fraw 共享协议层
                -> 注入 Dialer / WebRTC 网络 -> NativeCore 服务端
```

- 中立config v1入口已接 `hy3`、`fless`、`fraw`，使用各协议实际构造与同一无网络settings校验器。`outbound.Types` 为出站注册表，与服务端入站/面板 reserved 清单分开；客户端types不表示整个协议已完整落地。
- HY3只支持 turbo、可选 FEC/obfs2、显式 TCP fallback；严格拒绝 masque/auto、portpool、MP、adaptive-cc 和 salamander 等尚未接入本入口的能力。
- Fless支持standard/asymmetric、direct/ftps/webdav及可选fragment，完整参数见[Fless](fless.md)。显式下行迁移目前仅出站API提供，统一CLI不声明迁移控制能力。
- Fraw接动态HTTPS/WSS的DataChannel与媒体模式（mode=media，11-15）、TCP/UoT，完整参数见[Fraw](fraw.md)。features列media；预共享不在features里，媒体模式不许预共享信令。CLI通过显式userNetwork提供用户态WebRTC网络，不代表TUN绕行/Android protect完成；内嵌宿主缺少FrawNetworkProvider必须拒绝。
- TCP fallback 是单独选择的承载，不能叠加 UDP obfs2，也不自动迁移已有连接。
- Mihomo/Clash Meta 与 sing-box 的单节点扩展导入见 [导入契约](client-input.md)，不是第三方完整配置兼容；Xray 尚无已定义的 HY3 映射，明确拒绝。下列仍是中立启动配置，不能直接用原始第三方 JSON/YAML 代替。
- 本地监听就绪不代表远端认证完成；首个请求才共享握手。HY3/Fraw失败后1秒内不重复拨号，下一请求可再试；Fless沿用AnyTLS会话池，不承诺相同冷却策略。没有自主改选节点或协议回落循环。
- TCP/UDP请求复用各协议节点的会话（HY3为QUIC，Fless为AnyTLS，Fraw为WebRTC）；不同节点不共用身份和session。

## 命令与配置

`pandora-core --version` 输出 core=`pandora`、构建版本（缺省 dev）、实际入口可用 types、config_version=1，以及按协议列出的 features。features 来自协议实现，不代表平台已验收或远端已协商。
`pandora-core --config <文件>` 读取不超过 1 MiB 的 JSON，未知字段/重复键/多份 JSON/过深嵌套拒绝。
`pandora-core --check --config <文件>` 共用启动的完整校验（含协议 settings），成功输出 `{"code":"config_valid"}`，不绑定端口、不解析节点域名、不连接远端。预检成功不保证启动时端口可用。

CLI 失败向 stderr 写单行 JSON `{"level":"error","code":"…"}`，不回显参数、配置路径或底层错误。退出码：2 参数错误，3 配置读取/语义错误，4 本地绑定失败，1 其它启动/输出失败；成功为 0。稳定 code 分别是 `arguments_invalid`、`config_read_failed`、`config_invalid`、`listen_failed`、`startup_failed`、`output_failed`，未知内部错误用 `internal_error`。

实际启动后 stdout 输出 `{"code":"local_ready","mode":"user"}`，仅表示所有回环监听已绑定；宿主还需逐个做 SOCKS5 认证探测，不代表远端认证/健康。运行失败诊断在 stderr，以 `level/code/node` 标识，node 是从 0 开始的配置数组下标，不记录节点名或目标。支持 `local_auth_failed`、`upstream_auth_failed`、`upstream_tls_failed`、`upstream_connect_failed`、`target_unconfirmed`；只有可可靠识别的 TLS/认证错误才细分，不能识别的握手错误保留连接类。运行诊断不是进程退出码，也不触发自动改选节点。同一节点的同一类诊断每秒最多报一条（11-15，断网时上游每次重试都失败，不限频实测 70 秒刷一万多行），省略的条数以 `suppressed` 随下一条同类诊断带出（没有省略时不出现该字段；最后一段省略要等下一次同类诊断才报）。

```json
{
  "version": 1,
  "nodes": [
    {
      "name": "HY3 示例",
      "type": "hy3",
      "listen": "127.0.0.1:31001",
      "username": "<随机本地用户名，16至255字节>",
      "password": "<随机本地密码，16至255字节>",
      "settings": {
        "server": "node.example.test",
        "server_port": 443,
        "password": "<远端用户凭据>",
        "server_name": "node.example.test",
        "certificate_sha256": "<证书DER的64位SHA256十六进制>",
        "mode": "turbo",
        "caps": "fec",
        "fec_group": 8
      }
    }
  ]
}
```

占位字符串必须替换后才可运行。配置包含秘密，使用平台私有目录和相应权限，不放公开仓库、不写日志。

| settings 字段 | 规则 |
|---|---|
| server/server_port | 必填节点主机、1–65535 整数端口 |
| password | 远端用户口令，保留空白字节，不是本地 SOCKS5 密码 |
| server_name | 缺省按 server 验证 TLS 名字 |
| certificate_sha256 | 可选证书 DER SHA-256 钉扎，不能填 ClientHello 指纹名字 |
| insecure | 缺省 false；若有钉扎，true 也不绕过钉扎 |
| mode | 缺席或 turbo；其它值拒绝 |
| obfs/obfs_password | 同时设置 `obfs2` 与非空密码；其它混淆拒绝 |
| caps | 只允许本入口已接入的 fec/obfs2/tcp-fallback；不是“支持所有能力”的别名。含 tcp-fallback 而没写 tcp_fallback 时自动回落：先走 UDP，4 秒内建不成（运营商封 UDP）再改走同端口 TCP（回落承载不叠 obfs2） |
| fec_group | 仅在 caps 包含 fec 时设置 2–32，0 为线协议缺省 |
| tcp_fallback | 强制只走 TCP 包承载（逐包套 TLS，吞吐约为 UDP 的一半、服务端 CPU 约三倍），不与 obfs 同用；面板订阅不写，只供手工排障 |

本格式不同于早期 sidecar 的 `{nodes:[{raw:...}]}`；正式接 Windows sidecar 时必须修改配置生成及测试，不留两个宽松解析器猜字段。

## 资源与关闭行为

- 1–128 节点，每节点最多 256 个在途本地 TCP 控制连接，超额关闭新连接。
- 本地监听必须是回环 IP 字面量，禁止通配地址/主机名；端口 0 仅为内嵌/测试分配，sidecar 应给固定端口。
- 本地用户名/密码必须非空且长度 16–255 字节；宿主负责生成密码学随机值，核心不能从长度证明随机性。
- SOCKS5 协商 10 秒，远端共享握手 15 秒；运行时主动关闭会打断未完成握手与流。
- UDP 关联由控制 TCP 拥有；首个合法 UDP 来源固定后不接受另一个端口抢占。首包绑定不是本机恶意进程隔离的替代品。
- UDP 上行空闲 5 分钟回收；应用数据报上限 4096，FRAG!=0/非法 RSV/目标/超界包丢弃，不截断。
- 参考 HY3 每客户端 UDP 关联上限 1024，接收队列 256；本地适配额外接收队列 16；重组最多 8 槽，每组累计至多 4096 字节，5 秒过期在后续分片到达时清理。
- `net.PacketConn` 支持更新/清除读截止并唤醒已等待读者；非零写截止明确返回不支持，不假装底层 QUIC DATAGRAM 写可以独立取消。
- 每条 QUIC 路径有一个发送任务与 64 项本地队列，入队等待受关联关闭/上下文取消约束；尚未进入底层发送的已取消包跳过。WriteTo 成功只表示进入本地队列，UDP 不承诺送达；已进入 QUIC/FEC 的数据不能单独撤回，不为取消某关联关闭共享 QUIC。整体关闭先关闭 QUIC 再等待发送任务。
- TCP 出站等待服务端目标状态后才报告 SOCKS5 success（最长 15 秒或请求更短期限）；不能在超时后假装成功，旧版延迟到首个目标数据才响应的服务端可能不兼容。参考探针仍可选择惰性 DialTCP。
- 客户端与服务端均支持 FIN 半关闭，复用 core.Relay 的空闲收尾（默认半关闭后另一方向空闲 1 秒）；完整关闭会中止读写，不能把 Close 当成 CloseWrite。服务端 HY2 同样适用这项收尾改动，未改变线格式。
- 远端主动关闭帧可唤醒 UDP 读者；静默断网仍依 QUIC 存活/空闲检测，不能承诺 3 秒识别。

## 独立 Mihomo 验收（2026-11-14）

`kernel/hy3_mihomo_interop_test.go` 以 `interop_mihomo` tag 显式启用，需 `MIHOMO_BIN/MIHOMO_SHA256` 与 `PANDORA_CORE_BIN/PANDORA_CORE_SHA256`。测试启动两个独立进程和回环 NativeCore/真实 TCP、UDP 目标，不接管系统流量。

- 官方 Mihomo Meta v1.19.33 linux amd64（Go 1.26.10），发行压缩包 SHA-256 `132f6f3edf9a65e62f04853aed3358472e0b2b7666daa8419edfa2ddf5bb6323` 与 GitHub Release digest 一致；解压后二进制 SHA-256 `09c2cb429cf45fb56884ceb91a0e5b17cc8b2c866c07811bcf75dfb59fef7662`。
- turbo、FEC、obfs2、显式 TCP fallback、Mihomo 扩展导入、sing-box 扩展导入共 6 组，各 3 轮 PASS。后两组通过实际 CLI 导入，再由 Mihomo 经本地 SOCKS5 使用，不是 stock sing-box 自己执行 HY3。
- 每组覆盖认证就绪、真实测速及 DIRECT 对照、TCP 上传 FIN 后响应、UDP 64/1200/3000 字节、错误远端凭据/证书 pin 拒绝、核心退出无目标数据/测速失败/手动选择不变。
- Mihomo 的 SOCKS 入站先回复本地成功，再拨上游，且 v1.19.33 有 5 秒拨号重试期限。因此退出负例检查实际数据和测速，并留 8 秒读截止，不能以本地握手成功判断绕行，也不能凭空要求 3 秒关闭。这不改变 pandora-core 自身 confirmed dial 契约。
- 证据只覆盖 Linux 回环隔离互通，不证明 Windows/Android App、TUN、外网链路性能、多版本第三方兼容或生产部署就绪。

### Fraw 动态模式独立进程验收

`kernel/fraw_mihomo_interop_test.go`复用同一已核验Mihomo与业务断言。HTTPS、WSS、Mihomo扩展CLI导入、sing-box扩展CLI导入共4组，各3轮race PASS；覆盖真实测速、TCP FIN后响应、UDP64/1200/3000、错凭据/pin及核心退出不绕行、选择不变。首轮客户端制品SHA256为 `871fee030fd27a6a9b581e149f0a40b87e2c8900fb8b2cd06528cec881b308e8`；严格拒null/映射候选补强后的最新版客户端 `766a4ae53fcc18392617140dcc57809811f2edd30b9748a07e65d39046517909` 与测试制品 `3bbf161e0c833f92dd838a96044111a4e0ac97dbe1eed48bd20e6d85ec42d3b6` 摘要核验后，同样四模式各三轮race PASS。

该证据仅覆盖动态DataChannel模式；不是独立Fraw协议实现、预共享或媒体验收。Fless独立进程验收仍未完成：隔离测试机443已被现有服务占用，未停服务、抢端口或放宽生产443约束。

## 平台边界和剩余工作

- HY3 的 UDP/TCP fallback 均经过 `outbound.Options.Dialer`。CLI 默认网络仅用于用户态系统代理，不配置系统 TUN。
- `--bind-interface <网卡名或序号>`（11-15，只能和 `--config` 一起用）：到节点的 TCP、UDP 与 Fraw 的 ICE socket 全部绑到这块网卡（Windows `IP_UNICAST_IF`、Linux `SO_BINDTODEVICE`、macOS `IP_BOUND_IF`，用 sing `control`），ICE 只看得到这块网卡；网卡不存在或未启用以 `bind_interface_invalid`（退出码 3）退出，就绪行为 `{"code":"local_ready","mode":"bound"}`。域名仍经系统解析器：宿主 TUN 用 fake-ip 时会解析出假地址，节点地址应是 IP（Pandora 订阅即如此）。Windows 本机实证（开着 Clash Meta TUN）：默认模式到节点的 TCP 落在 TUN 网卡，绑定后落在物理网卡、节点看到的来源随之改变；Fraw 的 ICE UDP 绑定后 6/6 在物理网卡（默认模式有 2 个在 TUN）。
- `--bind-interface auto`（11-15，仅 Windows，其他平台以 `bind_interface_invalid` 拒绝）：不定死网卡，每建一个 socket 现读 IPv4 路由表，取已启用、非虚拟网卡（类型限以太网/Wi-Fi/WWAN，名字带 wintun/tunnel/wireguard/vpn/meta 的排除）上「路由跃点 + 网卡跃点」最小的整段默认路由所在网卡，ICE 也只看得到它；就绪行为 `{"code":"local_ready","mode":"bound-auto"}`。做法同 mihomo 的 auto-detect-interface：换网后新连接自动走新网卡、进程不重启，旧连接随旧网卡断开；启动时没有网络照常就绪，拨号失败到网络回来。每个 socket 多一次路由表读取，本机实测约 0.1 ms（只在建 socket 时，不在收发路径上）。
- Android protect 仍需宿主注入（clientcore 的 `Dialer` + `FrawNetworkProvider`）并实测；Windows 宿主在 TUN 模式传 `--bind-interface auto`。
- 当前 UDP 用 connected net.Conn 薄封装提供 PacketConn，会失去裸 UDP 的部分批量能力；未作吞吐优化承诺，后续需要同机测量再优化。
- 初次启动任一节点配置/绑定失败返回错误并清理已准备资源，不保留一个静默缺节点的核心；启动后单个远端失败不影响其它节点。
- 首版配置更新由宿主预检后监督重启并保留旧代恢复；核心没有无损热更新，重启会断连接。结构化启动/连接失败诊断已接入；单节点扩展导入已接 CLI；官方 Mihomo v1.19.33 Linux 独立进程互通已验，Windows/Android 宿主与移动端互操作仍待验收。
- 构建依赖检查需确认客户端不含 kernel/node/panel/certs/upgrade 启动链；服务端默认构建继续回归，新增出站不能当面板入站已转正。
