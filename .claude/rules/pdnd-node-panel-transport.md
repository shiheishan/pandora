---
paths:
  - "pdnd/panel/transport*"
  - "pdnd/panel/session*"
  - "pdnd/panel/enroll_channel*"
---

# 节点端：三条通道互备（pdnd/panel/transport*.go、session.go）

- 线格式不变：三条通道搬同一套 `SessionRequest` / `SessionResponse`；gRPC 是原来的双向流；WebSocket 与 HTTPS 用 `nodeapi/framing` 的帧
  （1 字节种类 + 4 字节大端长度 + protobuf；状态帧 = 2 字节码 + 原因，码表与面板 `wire.Code` 一致）。面板侧路径与头名写死在 `transport.go`
  （`/pandora/node/v1/ws/session`、`/ws/enroll`、`/enroll`、`/poll/{open,send,recv,close}`、`X-Pandora-Session`），与 `panel/internal/module/node/channel/server.go` 两边一起改。
- 抽象：`transport`（`Kind` / `Open(ctx, requestID) wireStream` / `Probe(ctx)`）与 `wireStream`（`Send` / `Recv` / `Close`）。会话层 `runStream` 只认它们；
  身份失效由各实现翻成 `errReenrollRequired`（gRPC 看 PermissionDenied + trailer，帧通道看状态码 `CodeReenroll`），其余结束原因原样返回。`helloSendError` 对三种流同样：Send 回 io.EOF 就再 Recv 一次拿真实原因。
- WebSocket（`transport_ws.go`）：外层 wss（直连钉面板 CA 并出示客户端证书；`Channel.ViaCDN` 为真时按系统根验通信域名、不出示证书，CDN 只见密文），
  帧内再跑一层 TLS 1.3 + 客户端证书（`Identity.ClientTLSConfig(<通道主机>)`，面板内层证书的 SAN 带通信域名），身份永远是内层 mTLS。
- HTTPS 长轮询（`transport_https.go`）：外层 mTLS 直连、不经 CDN；第一次 Send（Hello）才 `open` 换会话号，之后 `send` 一帧一请求、`recv` 最长挂 25 秒（空体就再挂）、`Close` 尽力 `close`。非 2xx 响应体里的状态帧翻成错误；`X-Pandora-Reenroll: required` 也认。还没拿到会话号时 `Recv` 直接回 `io.EOF`，不等：收包 goroutine 在 Hello 发成之后才起，走到这里只会是 open 失败后 `helloSendError` 再读一次；以前在这里等会话号，面板重启时 open 回 EOF 就死锁、进程不重启永不重连（11-13 线上一台节点，守卫 `TestSessionHTTPSOpenEOFReconnects`）。
- 切换规则（`Run` / `noteStreamEnd`）：按优先序 `order` 用通道；同一条通道连续 `switchAfterFailures`（2）条流拿不到 Welcome 就换下一条配置了地址的通道（绕回；退避不复位）；拿到 Welcome 清计数。
  在备用通道上每 `primaryProbeEvery`（10 分钟）`Probe` 一次优先序第一的通道（计时记在会话的 `probeAt` 上：备用通道上的流断了又在备用通道上重建，不清零重计；回到优先通道时清零。2026-11-12 B13，原来按流计时，面板一要求重连就推迟一整个周期，演练里解封后约 18 分钟才回 gRPC；守卫 `TestSessionPrimaryProbeSurvivesBackupReconnect`），探通就以 `errPrimaryBack` 结束这条流并立刻在优先通道上重建（不等退避；与 TASKS 里「等自然断流再切回」不同，是实现时定的：重建只是一次 Hello 对齐，代价小）。
- 优先序：缺省 `grpc, websocket, https`；`Welcome.transport_policy` 非空就换成面板给的（缺的补在末尾），当前这条流不断，并落盘 `PolicyFile`（主面板 `<cache_dir>/transport.json`，其余 `<cache_dir>/panels/<名>/transport.json`）；启动先读它，面板不可达时也按上次优先序试。测试可用 `SessionOptions.TransportOrder` 覆盖。
  `Hello.transport` 自报本条流走的通道，面板后台据此显示「经 gRPC / WebSocket / HTTPS 轮询」。
- 配置：`panel.channels` / `panels[].channels` 是一个串 `ws=<host:port>,https=<host:port>`（`wscdn=` 表示 WebSocket 经 CDN；缺省端口 9444；`panel.ParseChannels` / `FormatChannels`），空即只有 gRPC；
  `enroll` / `add-panel` 有 `--channel`，安装器 `--channel` 写进 `config.json`（旧配置没有 `channels` 键时紧挨 `address` 前插一个）。
- 接入（`enroll_channel.go`）：gRPC 接入失败依次经 `Channels` 里的 HTTPS（POST 一帧）、WebSocket（内层只验面板的 TLS）接入，同一个 request_id，三条路都按 CA 指纹钉住面板、握手不过令牌不发出。
- 测试：`panel/transport_test.go` 用 `transport_fake_test.go` 的假通道服务（真 TLS 监听，WebSocket 内层 mTLS、长轮询、两种接入）与按地址分发的 `routeDialer`；`release/acceptancepanel/channel.go` 按契约独立实现同一套（`-channel-listen`、`-transport-order`，状态里 `transports` 按 Hello.transport 计数），`runtime-acceptance.sh` 加了「gRPC 地址不通 → 经 ws / https 接上」两轮；`nodesim --channel` / `--transport`。

> 从 `pdnd-node-panel.md` 拆出，按路径单独加载，文字未改。
