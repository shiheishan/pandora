# Fless 设计收敛与定稿条件

状态：设计审查稿，不是已冻结的线协议 v1。本工作树只有面板预留；旧手册中的具体 Ticket 常量和状态机不能直接作为跨端契约。

## 0. 已核实的设计与源码来源（补充核对）

本仓库历史分支 `refs/heads/claude/nervous-noyce-e608a3`，核对时 HEAD=`06ffcfda4`，包含：

- `docs/fless-reality-asymmetric-design.md`：Fless 专项设计，强调双端 REALITY 443、carrier 收编和非对称上下行；是功能设计来源，不等于无歧义的可互通 wire 规范。
- `pdnd/kernel/fless.go`：早期 FTPS 文本外壳 + AnyTLS 服务端适配器。
- `pdnd/kernel/fless_relay.go`、`pdnd/cmd/fless-lab/main.go`：独立实验用的连接配对与双向桥。
- `fless_loopback_test.go` 等测试源码：有 explicit TLS + AnyTLS 回环测试及实验室路径；本次只读检查，未重跑该分支测试，不声称现阶段仍通过。

### 源码与新设计的差异

| 项 | 已读源码行为 | 规范处理 |
|---|---|---|
| 端口 | 接受 1–65535，不强制 443 | 与设计冲突保留待定，不能借文档改现有规则 |
| 外层 | `security=tls`（缺省）或 `reality` | 后续目标为 REALITY，但旧样稿不等于该目标已收敛 |
| TLS 模式 | `mode=explicit` 缺省；REALITY 只收 implicit | 与面板 `ftps_mode`/缺省需明确转换及迁移 |
| carrier | `handleAccepted` 总进入 `ftpSession` | 尚未看到 direct/webdav 的选择分支，不宣布支持 |
| FTP 文本 | USER/PASS 回固定应答，PROT P 后交 AnyTLS | 文本 USER/PASS 不是用户认证；真实用户认证由内层 AnyTLS 完成 |
| 用户凭据 | AnyTLS 的 Name/Password 均使用用户 UUID | 不能改写成 PASS(DeviceKey) 已认证；需锁定 AnyTLS 字节协议 |
| 目标与计量 | AnyTLS 子流经 DataPlane.DialTCP、用户会话/限速/在线计量 | 可复用服务端薄适配思路；不据此宣称 UDP/UoT 已接通 |
| UDP | 未见专门 UoT 处理分支 | 需补独立 UDP 接线与互通证据 |
| 配对 | Relay 按 sessionID 等另一连接，再双向 io.Copy | 不等于带方向票据的上下行拆分/下行迁移 |
| 实验入口 | `fless-lab` relay 从一行文本读 ID 后 Pair | 非生产认证通道，不用于证明安全票据实现 |
| 非对称扩展 | 未见 UpTicket/DownTicket 验证、carrier/topology 调度 | 不能将后期设计功能标为代码已实现 |

未合入本分支、不直接迁入历史代码，也不改其它工作树。复用前需按当前服务端的握手限时、资源上限、分层与用户撤销约束重新审查。

## 1. 已有意图，不等于已验证实现

现有面板预留/历史设计表达了：

| 维度 | 已有意图 | 尚不能据此承诺 |
|---|---|---|
| 产品名 | `fless` | 官方 Mihomo/sing-box/Xray 原生识别 |
| 基础承载 | TCP + REALITY，端口建议 443 | 端口本身获得特殊 QoS，或所有目标站都兼容 |
| 会话复用 | 旧设计倾向复用 AnyTLS 会话 | 自定义载荷天然兼容原版 AnyTLS |
| carrier | `direct` / `ftps` / `webdav` | 后两者属于标准 FTP/HTTP 隧道且与任意服务互通 |
| topology | `standard` / `asymmetric` | 上下行跨地址自动配对、无损迁移或不可关联 |
| fragment | 客户端首包分写开关 | TCP Write 与线上分段一一对应、避免网卡合并或普遍有效 |

端口“推荐 443”与旧手册“一律强制 443”不一致。当前预留表单允许普通端口范围，不能用文档擅自收紧产品规则；端口强制策略须定稿后同步 schema/服务端/客户端。

## 2. 推荐收敛顺序（提案，不自动启用）

先定义并打通 **standard + direct**：

```text
TCP -> REALITY 已认证连接 -> 已选定的会话协议 -> 目标 TCP/UDP
```

- 先明确复用哪一个 AnyTLS 版本/实现，还是定义自有会话；两者只能选一种权威 wire contract。
- 若复用现有 AnyTLS：引用具体 upstream/fork 基线与帧定义、padding、认证、UoT 版本、握手顺序，不复制改造出一个同名不兼容版本。
- REALITY 只负责外层握手，不能用它替代多用户身份与面板账户授权；用户认证、设备键、计量仍走现有节点数据面。
- `ftps/webdav/asymmetric/fragment` 在对应语义和测试完成前是待定扩展，不因面板有字段就列入支持能力。

## 3. carrier 必须补齐的语义

### direct

必须确定 REALITY 之后的首个字节是谁、何时认证用户、何时确认目标、如何检测错误与超时。
若不增加自有前言，就用已选协议的完整版本/认证格式；不能同一端口用未认证的模糊猜测在多种帧格式间切换。

### FTPS

旧草图 `USER -> PASS -> PBSZ/PROT -> 任意二进制` 不足以构成 FTPS 文件传输规范：

- FTP 控制与数据连接有明确语义，不能只用几条文本命令就宣称是标准 FTPS。
- 必须确定隐式/显式 TLS 与 REALITY 的顺序。显式 AUTH TLS 不能直接套在现有“先 REALITY 握手”的端口上当作同一种路径。
- 写清命令行上限、CRLF、命令/响应顺序、拒绝状态、二进制切换边界、管线请求和超时。
- 明确此 carrier 是私有隧道外壳，还是要与标准 FTPS 对端互通；两种验收标准不同。
- USER/PASS 字段不得放“客户端自报 DeviceKey 即可信”的身份判断。设备来源由服务端现有事实计算。

### WebDAV

HTTP `207 Multi-Status` 仅是 WebDAV 响应状态，不会自动升级双向任意字节通道。

必须先选实际传输机制：标准 CONNECT、经过明确定义的请求/响应流、或现有受支持的 HTTP 传输；再定义 method/path/headers/body/结束方式、HTTP/1 与 h2 的差别。
不能复用“207 后直接裸二进制”的草图，也不自动新写一套 HTTP 解析器绕过现有长度/超时约束。

## 4. asymmetric 不是两个地址字段就能完成

这是独立的高风险协议扩展，先与 standard 分开验收。

### 会话绑定的最低要求

票据必须具备：
- 认证用户与服务端可验证的密钥来源；不能只有未认证 SessionID。
- 随机会话标识、方向、版本、目标服务/实例作用域、过期时间的明确绑定。
- 规范化编码和 MAC 输入边界、长度、端序、域分离，以及恒定时间认证比较。
- 重放窗口、重复上/下行、配对超时、待配对数量与内存上限。
- 密钥轮换与撤销、同用户多会话、跨用户碰撞和错误票据拒绝语义。

历史设计存在 `FL-REALITY-UP-443` 与 `FLESS-UP-V1` 两套 HMAC 标签，且把 HMAC 写成 HKDF。它们不是同一公式，不能任选一套当成已定协议。

### 拓扑与迁移的最低要求

- 两个地址是同一进程多监听，还是跨进程/跨机器？后者没有共享内存，必须另定义可信内部转发与配对架构。
- “上下行分离”指应用载荷，不意味着 TCP ACK、TLS 握手和控制消息是物理单向。
- 下行替换需要旧/新路径代次、字节偏移、确认/去重、在途缓存、重传与窗口预算；只换 socket 会丢失/重复数据。
- 如果第一版没有上述机制，必须明确“不支持迁移，重连会断开现有流”。
- 不承诺多 IP + 方向 Ticket 能抵御时序/流量大小关联分析。

## 5. 规范冻结前必须填写

| 问题 | 需要的产物 |
|---|---|
| 源码迁入基线 | 历史分支来源已核实（第 0 节）；继续固定复用提交、依赖与许可证，重新审查/跑测试 |
| 外层 REALITY | 实现基线、SNI、公钥/short-id、时钟及握手错误语义 |
| 用户认证 | 凭据字节格式、服务端查找、撤销与重放处理 |
| 会话协议 | 固定版本、首包、控制帧、开/关流、最大帧、流控、padding |
| TCP/UDP | 地址格式、目标确认、半关闭、UoT 或原生包通道、最大数据报 |
| 扩展 | carrier/topology 的协商或配置一致性，不能静默换 direct |
| 外部参数 | Mihomo/sing-box/Xray 字段映射及错误组合 |
| 安全与资源 | fd/会话/队列/握手/配对/票据预算、取消和清理 |
| 独立向量 | 首包与帧 Golden、正确/错误票据、边界与跨端互通 |

没有冻结线上字节前，不编造 `FLESS/1` 前言、Ticket 算法或所谓官方客户端格式。

## 6. 验收顺序

1. standard/direct 双端真实往返、认证失败、删用户、计量/设备/路由原有守卫。
2. 已选会话协议的对照实现；若有私有扩展，要明确与上游不兼容的边界。
3. 各 carrier 单独验收，不能用 direct 路径测试替代。
4. asymmetric：错误配对/跨用户/超时/满额/重放/替换中断等故障测试。
5. Windows/Android 低权限网络路径与平台 protect，Mihomo 经 SOCKS5 TCP/UDP。

本轮只把规范缺口写实，不实现这些扩展，不修改面板占位字段的行为。
