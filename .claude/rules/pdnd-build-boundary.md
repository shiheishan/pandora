---
paths:
  - "pdnd/*.go"
  - "pdnd/go.mod"
  - "pdnd/core/**"
  - "pdnd/kernel/capabilities.go"
  - "pdnd/kernel/selfcheck.go"
  - "pdnd/kernel/runtime.go"
  - "pdnd/cmd/**"
  - "pdnd/hostnet/**"
  - "pdnd/clientinput/**"
  - "pdnd/release/**"
---

# pdnd 构建边界与能力矩阵

## 只有 NativeCore，没有兼容层

- 产品 2026-10-10 定：不支持第三方节点端。节点端只有 `kernel/` 的 NativeCore 一个数据面，`main.go` 直接起它；没有构建标签切换，没有 `native_only` 之类的回落开关（留在配置里按未知字段报错）。兼容层（`core/multi`、`core/sing`、`core/xray`、`core/external`、`runtime_compat.go`）已于 10-14 删除，不再恢复。
- pdnd 的任何二进制（含测试）都不许链 `github.com/sagernet/sing-box`：它在 Go 1.27 下用 `go:linkname` 取 x/net 的私有符号，链接失败。守卫：CI `pandora-native.yml` 的「Default dependency boundary」对 `go list -deps -test ./...` 查，`release/build.sh` 对发布物 `go list -deps .` 查。要 sing-box 当参照只能放在独立 go.mod 的 `.agents/skills/subscription-e2e/tools`。
- xray-core、sing-quic、sing-anytls、daeuniverse/outbound 等只在测试里当互通参照客户端，生产代码不 import。
- `core/` 只剩编排层抽象（`core.go`、转发、计数、限速）与 `core/mieru`：`kernel/mieru.go` 把它包成 NativeCore 适配器，出站经注入的 Transport 走 NativeCore 的 DataPlane（没注入时拒绝转发、报 `mieru.ErrNoTransport`，不直接拨号），失败经 `SetConnErrorHandler` 交给 OnConnError。

## 能力矩阵是唯一事实源

- `kernel/capabilities.go` 的矩阵同时供 `--capabilities` 打印、`selfcheck.go` 对照默认适配器注册表自检、面板做编排前协商。不在矩阵里的组合 fail closed，直接报错。
- 增删协议：改 `nodeapi/protocols/protocols.json`（能力矩阵与下发名单的单一事实源）、面板 `protocol/schema.go` 的 `stableSchemas`，再在 pdnd 注册适配器；漂移由 `protocol/helpers_test.go` 与 `kernel/selfcheck.go` 的自检拦住。reserved 预留机制 11-15 已删，hy3 / fless / fraw 均为 stable 并注册适配器，投放另受面板 `proto_*_v1` 能力门约束（见 module-node）。
- CI capability smoke 按字面量检查 `reality-h3-experimental` 与 `external-reality-xhttp-h3-unverified` 两个串，改名要同步 `pandora-native.yml`。
- `cmd/pandora-h3-probe` 只证明「我方客户端 ↔ 我方服务端」，不构成 REALITY+XHTTP+H3 的第三方独立验证；在独立客户端跑通之前不得因它解除 `external-reality-xhttp-h3-unverified` 边界（见 `release/README.md`）。
- 探针只依赖 `internal/reality` 与 `internal/realityquic/http3` 的线协议，刻意不经 NativeCore 运行时，作为日后桌面/移动客户端的验收缝；不要把它改成调 `kernel`。

## 客户端协议出站（11-16 起只经 Pandora 内核）

- 客户端唯一使用方式是 Pandora 内核（mihomo 分支，`adapter/outbound/pandora.go`）：它 import `clientinput`（订阅扩展节点严格导入）与 `hostnet`（宿主 socket 控制），连接交给 `outbound` 注册表的 hy3/fless/fraw 出站。11-14 起的 `cmd/pandora-core` 与回环 SOCKS5 中转 `clientcore` 已于 11-16 删除，不再恢复。这两个包在本模块没有 main 入口调用方，出站的 `Validate*Settings` 因此在 deadcode 里豁免（`.deadcode-ignore`）；改它们的导出 API 要同步内核分支（`scripts/sync-pandora.sh` 后改调用处）。现行说明 `docs/protocols/client-outbound.md`。
- 客户端代码（outbound、clientinput、hostnet、协议 wire 包）不得导入 kernel/node/panel/certs/upgrade 启动链。
- `hostnet` 是宿主网络能力的唯一实现：宿主给一个 socket Control（桌面绑网卡、Android 的 VpnService.protect），套到节点 TCP/UDP 与 Fraw ICE 的每个 socket 上，ICE 只暴露宿主放行的网卡，解析器可注入（宿主 TUN 用 fake-ip 时必须注入）；协议层不回退裸 socket，Fraw 缺 `FrawNetworkProvider` 即拒绝。守卫 `hostnet_test.go`。
- `clientinput` 导入本产品HY3原扩展及Fless/Fraw显式pandora.version/settings扩展（Mihomo/Clash Meta、sing-box）；新协议按各自强类型解析后输出JSON对象，拒未知/重复/null，HY3字段与口令字节不变。不是第三方完整配置或原生协议支持；Xray 无已定义映射时拒绝。
- `hy3wire/client` 支持 OpenPacket/DialContext 注入，远端最后路径关闭时通知 Closed；上游连接所有权与主动 Close 分开保证幂等。HY3 出站共享握手、请求可独立取消、Close 中止握手；配置错误不打印秘密。`internal/jsoncheck` 拒绝重复键/多份 JSON/深嵌套；ObjectNoNull另为Fless/Fraw中立配置与显式扩展导入拒绝任意层null，Object/HY3既有语义不变。Fraw候选先Unmap再检查地址类别与重复。
- 可靠性补强：HY3 每路径 64 项有界 DATAGRAM 提交任务隔离不可取消的底层发送，关联关闭/上下文取消打断入队等待；成功只表示本地入队。DialTCP 等服务端确认目标后才返回，CloseWrite 只发 FIN。守卫 `kernel/hy3_tcpfallback_test.go`（显式 TCP 回落的 TCP/UDP）、`hy3_autofallback_test.go`、`hy3_halfclose_test.go`（真实 NativeCore 上的 FIN 收尾），不只是参考客户端自测。

## 发布物

- `release/runtime-acceptance.sh` 的模拟面板是 `release/acceptancepanel`（Go 写的假面板：自签 CA、gRPC 的 Enroll 与 Session，`-channel-listen` 再起 WebSocket / HTTPS 通道），按 pdnd-node-panel 规则文件的通道契约独立实现，不 import 节点代码（帧格式用共享的 `nodeapi/framing`）。
- 主单元带优先级（2026-11-21）：`Nice=-10`、`CPUWeight=200`、`IOWeight=200`、`OOMScoreAdjust=-500`，同机抢 CPU 与内存吃紧时数据面优先；安装脚本模板与发布包单元逐行一致（`TestInstallScriptUnitMatchesPackaged`），改一处两处同改。在线升级不改写已装好的单元，老节点要补需另走一次受控下发。
- `main_test.go` 钉住缺省配置路径与 `release/pandora-native.service` 一致、身份路径缺省值，以及配置严格解析（已删除的字段报错）；改 systemd 单元或安装路径要一起改。
- `build.sh` 写的 `manifest.json` 由 `verify.sh` 校验（`runtime` 必须是 `pandora-native`、Go 工具链与 go.mod 一致、各产物 SHA-256）。

## lint 与死代码

- golangci-lint 配置在 `pdnd/.golangci.yml`（手写，与面板同版本 v2.5.0）：bodyclose、errcheck、govet、ineffassign、staticcheck、unused；不开 gosec（协议实现里整型转换、TLS 选项是常态，噪音盖过信号），依赖边界仍由上面的 `go list -deps` 检查管。fork 来的目录整目录排除（pdnd-forks 规则文件）。CI 是 pandora-native.yml 的 pdnd-lint，只跑 linux 缺省 tag；改了带 build tag（interop、interop_external、interop_mihomo、race）的测试，本机加 `--build-tags=<tag>` 自查。
- 死代码：pdnd-lint 在仓库根跑 `bash .github/scripts/deadcode.sh pdnd . ./cmd/... ./release/...`，从节点端、h3 探测、发布工具与模拟器的 main 出发，只剩测试在调的函数也算死代码。给测试用的构造函数、访问器写在同包 `_test.go`；别的包的测试要用，走生产 API（如 `NewNativeCoreWithLogger`、`upgrade.LoadKeyring`）。误报写进 `pdnd/.deadcode-ignore` 并注明理由。
