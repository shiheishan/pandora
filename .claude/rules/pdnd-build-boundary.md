---
paths:
  - "pdnd/*.go"
  - "pdnd/go.mod"
  - "pdnd/core/**"
  - "pdnd/kernel/capabilities.go"
  - "pdnd/kernel/selfcheck.go"
  - "pdnd/kernel/runtime.go"
  - "pdnd/cmd/**"
  - "pdnd/clientcore/**"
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

## 统一客户端核心（2026-11-14，首批 HY3）

- `cmd/pandora-core` 是客户端薄入口，`clientcore` 负责回环认证 SOCKS5、资源与生命周期，协议出站复用 `outbound` 注册表，不另建平行 Adapter 框架。客户端不得导入 kernel/node/panel/certs/upgrade 启动链。配置与剩余边界见 `docs/protocols/clientcore.md`。
- 客户端入口已接HY3 turbo、Fless standard/asymmetric（三carrier）、Fraw动态HTTPS/WSS DataChannel，各自settings由出站同一解析器做无网络预检；features只列实际模式（Fraw 11-15 起含 media），不包含Fraw预共享或stable。服务端入站与面板 11-15 已转正，客户端 types 本身不构成投放依据。CLI显式注入仅用户态的WebRTC网络，内嵌/TUN/移动端仍必须注入宿主网络能力，不能在协议层回退裸socket。宿主网络能力的唯一实现是 `clientcore/hostnet`（11-15）：宿主给一个 socket Control（桌面绑网卡、Android 的 VpnService.protect），它套到节点 TCP/UDP 与 Fraw ICE 的每个 socket 上，ICE 只暴露宿主放行的网卡，解析器可注入（宿主 TUN 用 fake-ip 时必须注入）；守卫 `hostnet_test.go`。CLI 的 `--bind-interface`（`cmd/pandora-core/network_bound.go`）给桌面 TUN 模式用，就是 hostnet 加 sing 的 BindToInterface，守卫 `network_bound_test.go`；`--bind-interface auto`（仅 Windows，`uplink*.go`）每个 socket 现取物理出口网卡（同 mihomo auto-detect-interface，换网不重启），选网卡规则与 Windows 客户端的虚拟网卡判断一致，守卫 `uplink_test.go` 与 Windows 上的 `uplink_windows_test.go`；Android 把 clientcore 编进 libclash.so，用 hostnet 接 mihomo 的 socket hook。`clientinput` 导入本产品HY3原扩展及Fless/Fraw显式pandora.version/settings扩展（Mihomo/Clash Meta、sing-box）；新协议按各自强类型解析后输出JSON对象，拒未知/重复/null，HY3字段与口令字节不变。不是第三方完整配置或原生协议支持；Xray 无已定义映射时拒绝。TUN/Android/Windows 宿主集成未完成，不得当作已兼容这些客户端。
- `hy3wire/client` 支持 OpenPacket/DialContext 注入，远端最后路径关闭时通知 Closed；上游连接所有权与主动 Close 分开保证幂等。HY3 出站共享握手、请求可独立取消、Close 中止握手；配置错误不打印秘密。`internal/jsoncheck` 拒绝重复键/多份 JSON/深嵌套；ObjectNoNull另为Fless/Fraw中立配置与显式扩展导入拒绝任意层null，Object/HY3既有语义不变。Fraw候选先Unmap再检查地址类别与重复。
- 可靠性补强：HY3 每路径 64 项有界 DATAGRAM 提交任务隔离不可取消的底层发送，关联关闭/上下文取消打断入队等待；成功只表示本地入队。TCP 出站 confirmed dial 后才回 SOCKS success，转发复用 core.Relay 保留半关闭。`kernel/hy3_clientcore_test.go` 与 `hy3_halfclose_test.go` 验证统一入口 fallback TCP/UDP 和真实节点 FIN 收尾，不只是参考客户端自测。
- `--check --config` 与 Start 共用各协议 settings 的无网络校验，先校验全部节点再绑定。版本 features 来自协议实现；本地 ready 不代表远端健康。CLI 错误仅输出稳定 JSON 类别，运行诊断只记录节点数组下标，不打印参数、路径、节点名、目标或原始错误。宿主首版更新采用预检+监督重启，不承诺无损热更新。
- 测试：`clientcore` 用真 HTTP/3 HY3 服务端（目标回声替身）走认证 SOCKS5 TCP/UDP、obfs2/FEC、指纹拒绝、来源绑定、截止更新、关停、多节点；不代替外部 Mihomo 和真机移动端验收。

## 发布物

- `release/runtime-acceptance.sh` 的模拟面板是 `release/acceptancepanel`（Go 写的假面板：自签 CA、gRPC 的 Enroll 与 Session，`-channel-listen` 再起 WebSocket / HTTPS 通道），按 pdnd-node-panel 规则文件的通道契约独立实现，不 import 节点代码（帧格式用共享的 `nodeapi/framing`）。
- `main_test.go` 钉住缺省配置路径与 `release/pandora-native.service` 一致、身份路径缺省值，以及配置严格解析（已删除的字段报错）；改 systemd 单元或安装路径要一起改。
- `build.sh` 写的 `manifest.json` 由 `verify.sh` 校验（`runtime` 必须是 `pandora-native`、Go 工具链与 go.mod 一致、各产物 SHA-256）。

## lint 与死代码

- golangci-lint 配置在 `pdnd/.golangci.yml`（手写，与面板同版本 v2.5.0）：bodyclose、errcheck、govet、ineffassign、staticcheck、unused；不开 gosec（协议实现里整型转换、TLS 选项是常态，噪音盖过信号），依赖边界仍由上面的 `go list -deps` 检查管。fork 来的目录整目录排除（pdnd-forks 规则文件）。CI 是 pandora-native.yml 的 pdnd-lint，只跑 linux 缺省 tag；改了带 build tag（interop、interop_external、interop_mihomo、race）的测试，本机加 `--build-tags=<tag>` 自查。
- 死代码：pdnd-lint 在仓库根跑 `bash .github/scripts/deadcode.sh pdnd . ./cmd/... ./release/...`，从节点端、h3 探测、发布工具与模拟器的 main 出发，只剩测试在调的函数也算死代码。给测试用的构造函数、访问器写在同包 `_test.go`；别的包的测试要用，走生产 API（如 `NewNativeCoreWithLogger`、`upgrade.LoadKeyring`）。误报写进 `pdnd/.deadcode-ignore` 并注明理由。
