# pdnd 旧协议 对 mihomo 服务端入站 性能对照（2026-11-16）

用户要求：「pdnd 的旧协议和 mihomo 的性能你对比一下」，范围定为服务端对比（客户端固定、服务端换），协议 vless-reality-vision、hysteria2、tuic、trojan、ss2022、anytls。本文只记实测数据与据此能下的结论，推测单独标出。没有做任何优化，也没有去查差异原因。

## 方法

- **客户端**：同一个 Pandora 内核（mihomo 分支 `17bebd2`，linux/amd64），每个「协议-服务端」单独起一个只含该节点的进程。
- **服务端**：同一台香港 1 核测试机上同时放两套入站，端口分开：pdnd（main `24498bf1c`，由模拟面板下发 6 个入站）与 mihomo 自带入站（同一个 mihomo 二进制，`listeners`，出站 DIRECT）。流量目标 perfdrv 在服务端本机。
- **对齐**：同一用户 uuid、同一张证书、同一组 REALITY 密钥，tuic 两边都用 bbr；mihomo 不开 DNS 与嗅探。
- **不能对齐的一处**：ss2022 在 pdnd 是多用户（EIH，用户密钥由 uuid 派生），mihomo 的入站只有单用户，所以这一对不完全等价（pdnd 每个连接多一步按用户解 EIH）。
- **模拟面板**：main 的 acceptancepanel 不支持读入站清单文件（只在 feat/hy3 上有），所以模拟面板用 feat/hy3 编的；它只下发配置，不在数据通路上，但它与 pdnd 之间有每秒一次的心跳，会计入 pdnd 的空闲 CPU。
- **指标**：吞吐；服务端每传 1 GB 的 CPU 毫秒（按 250ms 采样 /proc 的 utime+stime，按测试时间窗插值，校正两机时钟差）；客户端每 GB CPU；服务端 RSS 峰值；空闲 120 秒的服务端每分钟 CPU 与客户端唤醒次数。
- **测试项**：TCP 下行 256 MB；TCP 上行 128 MB；4 路并发下行 4×64 MB；UDP 1200 字节 × 3000 pps × 15 秒（约 29 Mbps，经 SOCKS5 UDP，目标回声）；空闲 120 秒。
- **对照与噪声**：vless 在 pdnd、mihomo 两边各多跑一遍（`-b`，同一配置）量同轮噪声；3 轮，每轮顺序按轮次打乱。第 2 轮第一次跑到一半 SSH 断了，作废（原始半截数据留在本机），整轮重跑一次，没有触发单项重试。
- **不能代表的**：更快 CPU 上的绝对数字（1 核下 CPU 就是瓶颈）；真实面板下的空闲开销；手机电量。

## 结果（3 轮中位数；括号内为跨轮范围）

噪声（vless 同配置两遍之差，中位数）：吞吐 ≤1%（UDP 接收速率 ≤0.5%）；TCP 服务端每 GB CPU 约 1–5%，但跨轮范围很宽（单轮可偏 30%+，所以看中位数）；UDP 服务端每 GB CPU 约 1–8%。下面凡是差别落在这个范围里的，都不当作差别。

| 协议 | TCP 下行 Mbps（pd / mh） | 服务端 ms/GB 下行 | 客户端 ms/GB 下行 | UDP 29Mbps 服务端 ms/GB | UDP 丢包 % | 服务端 RSS MB | 空闲服务端 ms/分 |
|---|---|---|---|---|---|---|---|
| vless-reality-vision | 984 / 984 | 1877 / 1981 | 2980 / 3017 | **87213 / 65716**（对照遍 86359 / 60922） | 0.20 / 0.06 | 34 / 52 | 106 / 14 |
| hysteria2 | 476 / 490 | 10005 / 9623 | 10543 / 11064 | 74092 / 85183 | 0.00 / 0.45 | 36 / 60 | 115 / 20 |
| tuic | 435 / 472 | 10637 / 9597 | 10356 / 11474 | 78813 / 82952 | 0.11 / 0.16 | 36 / 59 | 115 / 20 |
| trojan | 989 / 989 | 1861 / 2072 | 2794 / 2794 | 43853 / 48797 | 0 / 0 | 34 / 53 | 105 / 10 |
| ss2022（见上，不完全等价） | 980 / 990 | 1809 / 1654 | **3390 / 2421** | 35998 / 47085 | 0 / 0 | 33 / 52 | 105 / 10 |
| anytls | 989 / 984 | 1988 / 2343 | 2682 / 2719 | **74529 / 61368** | 0.44 / 0.15 | 34 / 49 | 105 / 13 |

TCP 上行与 4 路并发下行与单路下行结论一致（吞吐差在噪声里，仅 tuic 见下）。所有配置 0 错误。

## 结论

1. **TCP 吞吐与服务端 CPU：基本持平。** 六个协议两边吞吐都贴着各自的链路上限（TLS/TCP 类约 1 Gbps，QUIC 类约 450–500 Mbps），服务端每 GB CPU 差别落在噪声内。
2. **服务端内存 pdnd 明显小**：33–40 MB，mihomo 49–68 MB（峰值，两边每种协议都如此）。
3. **vless-reality-vision 的 UDP，pdnd 比 mihomo 贵约 33–42%**：服务端每 GB CPU 87213 对 65716，对照遍 86359 对 60922，三轮范围基本不重叠；丢包 0.2–0.5% 对 0.06–0.25%（都很低）。anytls 的 UDP 同方向，贵约 21%（74529 对 61368，丢包 0.44 对 0.15）。**这是 pdnd 在旧协议上唯一明确落后的地方。**
4. **ss2022 TCP 下行，客户端更费 CPU，约 +40%**（3390 对 2421 ms/GB，范围 3316–3539 对 2384–2459 不重叠；4 路并发 3465 对 2831，约 +22%；上行持平）。服务端 CPU 持平。因为 ss2022 这一对不等价，这条不能直接当 pdnd 的缺陷。
5. **ss2022 的 UDP，pdnd 比 mihomo 省约 24%**（35998 对 47085）；hysteria2 的 UDP 也低约 13%（74092 对 85183，范围有重叠，把握较低）。
6. **tuic TCP 吞吐 pdnd 略低**：下行 435 对 472（约 −8%），4 路 463 对 500（约 −7%），两处范围都不重叠，上行持平；服务端 ms/GB 差在噪声内。幅度小，只当线索。
7. **空闲：pdnd 服务端每分钟多花约 90–100 ms CPU**（105–115 对 10–20），约一个核的 0.15–0.2%；客户端空闲 CPU 与唤醒两边一致。包含模拟面板每秒一次的心跳，真实面板间隔不同，不能直接当线上数字。

## UDP 差距的原因（读代码 + 本机剖析）

用户 11-16 要求查 vless、anytls 的 UDP。没有再上测试机，在本机 WSL 做了剖析（i7-13700K，Go 1.26.10；脚本、profile 在维护者本机 `Temp/pdcmp/udp-profile/`，临时基准不进仓库）。

**vless：测试里的 UDP 走的是 xudp（mux），不是 command=UDP。** 客户端内核对 vless 的 UDP 默认用 xudp（`packet-encoding` 缺省即 xudp），所以服务端走 `kernel/vless_mux.go` 的 `handleVLESSMux`，不是 `vless_udp.go`。这条路径**每个上行 UDP 包都**：
1. 起一个新 goroutine（`handleVLESSMux` 里 `go func` → `forwardUDP`）；
2. `plane.ListenUDP` 新建一个上游 UDP socket（socket、bind、注册 epoll），收到一个回包或 2 秒超时后 `Close`；
3. 分配一个 64 KB 的接收缓冲（`make([]byte, vlessUDPMaxPacket)`）；
4. 只读一个回包，之后回包一律不收。

本机基准（1200 字节包、同步往返、回环回声，3 次）：直接用已建好的 UDP socket 每包约 5.2 µs、2 次分配、52 B；pdnd 的 mux 路径每包约 68–75 µs、**46 次分配、约 70 KB**。profile 里 `forwardUDP` 占全部 CPU 的约 39%：新建 socket（`net.ListenUDP`）约 11%、大块分配约 5% 加上它造成的 GC（`gcDrain` 约 16%）、写上游 `writeTo` 约 7.6%、`Close` 约 3.3%。这与测试机上 pdnd 服务端 CPU 高出约 35% 方向一致。限制：本机用的是测试数据面（直接 `net.ListenUDP`），真实数据面的 `ListenUDP` 还多一步路由，所以没有把本机微秒数和测试机的毫秒/GB 直接换算。

**这不只是性能问题，也是行为限制（读代码得出，没有实测）：**
- 一个请求只收一个回包，多回包的 UDP（QUIC、游戏、STUN 之类）第二个回包起会丢。回声式测试看不出来。
- 只发不回的 UDP 包（日志、遥测、很多游戏上行）每个包会占一个 goroutine、一个 socket 2 秒。3000 pps 的单向流同时占约 6000 个 socket，可能撞 fd 上限。
- mihomo 一侧的 xudp 服务端实现没有读过，不能说它有没有这两点。

**anytls：UoT 路径每包多了几处固定开销（读代码推测，没有剖析）。** `kernel/uot_bridge.go`：下行每包 `append([]byte(nil), data[:n]...)` 复制一份（1200 B 分配）、经 channel 交给另一个 goroutine；上下行每包各 `time.Now()`（`touch`）、各过一次限速器 `hy2WaitTokens`、每包 `resolveUDPAddr` 与 `SocksaddrFromNet`，读侧有读截止时还每包起一个 `time.Timer`。socket 是按目标复用的（不是每包新建），所以代价比 vless 小，约 21% 与此相符。

**ss2022 UDP 反而省**：它用会话表 + 单读循环 + 每包 0 分配的快路径（`ssUDPHub`），和 pdnd 其余 UDP 路径设计不同，这正好是上面两条的参照。

## vless mux UDP 改动后的本机复测（2026-11-16）

改法：UDP 子流按流持有 `uotRoutedPacketConn`，每目标复用一个上游 socket，上行入队、单 goroutine 写，下行单 goroutine 逐包回写；多回包与只发不回两个行为问题一并修掉（单测 `vless_mux_udp_test.go`）。

本机 WSL（i7-13700K），真 mihomo xudp 客户端 → pdnd → 本机回声，1200 B × 3000 pps × 15 s，新旧二进制交替 3 轮（旧 = main `0613cc340f0ae4ba`，新 = `f996436ee025371a`）：

| 轮 | 新 服务端 CPU ms | 旧 服务端 CPU ms | 新 / 旧 丢包 % |
|---|---|---|---|
| 1 | 4220 | 5850（旧版该轮丢包 37%，异常） | 1.47 / 37.48 |
| 2 | 4200 | 8780 | 1.65 / 1.60 |
| 3 | 4020 | 8810 | 1.48 / 1.77 |

旧版正常两轮对比，服务端 CPU 约降 52%；丢包持平。RSS 36–37 MB 两边一致。限制：本机回环、非 1 核测试机，绝对值与前文 ms/GB 不可直接对照；测试机同机 A/B 与 Xray/mihomo xudp 互通测试未做。

## 其他推测（未验证）

- ss2022 客户端 CPU：pdnd 下行写出的 AEAD 分块更小，客户端要解的块更多。
- 空闲差：心跳 + 状态上报的固定开销。

## 可行的改法（没动代码，要用户定）

- vless mux：UDP 子流按流保持一个上游 socket 和一个下行 goroutine（参照 `ssUDPHub` 或 `uotRoutedPacketConn`：按目标复用 socket、空闲回收、名额计数），去掉每包 goroutine 与 64 KB 分配。同时修多回包与只发不回两个行为问题。属于协议路径改动，要有互通测试（mihomo / Xray 的 xudp 客户端）和同机 A/B 复测。
- anytls UoT：去掉下行每包复制（用池化缓冲或直接把 `results` 换成带缓冲回收的结构）、`touch` 改成按计数或粗粒度时间。收益预计小（约 20% 的差距里只是一部分），优先级低于 vless。

## 复现与数据

脚本不进仓库，在维护者本机 `Temp/pdcmp/`：`gen.mjs`（生成两套服务端与 12 份客户端配置）、`deploy.sh`、`srv-start.sh`、`perf-one.sh`、`round.sh <轮次>`、`analyze.mjs`、`stopall.sh`；原始数据与汇总在 `Temp/pdcmp/results/`。服务端 `/root/pdcmp-srv`、客户端 `/root/pdcmp-cli`，进程已全部停掉。pdnd 二进制 SHA256 前 16 位 `0613cc340f0ae4ba`，mihomo `71cadbb55d73f760`。总流量约 30 GB（估算）。
