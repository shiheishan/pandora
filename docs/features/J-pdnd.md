# J 节点端 pdnd

协议、内核、防御执行、通道、升级。独立 Go module。

| 功能 | 日期 | 状态 | 依据 |
|---|---|---|---|
| 协议：VLESS（REALITY）、VMess、Trojan、Shadowsocks、ShadowTLS、hysteria2、TUIC、Juicity、AnyTLS、Naive、Mieru、SOCKS、HTTP | 10 月 | 已上线 | `nodeapi/protocols/protocols.json` |
| Juicity / AnyTLS 限速 | 11-09 | 已上线 | |
| splice 零拷贝、缓存解析器、fd 耗尽演练 | 11-09 | 已上线 | |
| 防御执行与数据质量 A 批 | 11-09 | 已上线 | |
| 三条通道互备（gRPC / WebSocket / HTTPS） | 11-09 | 已上线 | |
| sing-mux | 11-10 | 已上线（部分节点） | 其余节点进行中 |
| VLESS / VMess mux 子流带来源地址 | 11-11 | 已上线（9 台节点），合 main 中 | `rel-mx` `29ca5a424` |
| hy2：强制 BBR、UDP 逐包路由、mod.5、端口跳跃两批、自建 Transport | 11-09～11 | 分支 | `feat/hy2-upgrade`，hop 第二批闸门「可合」 |
| hy2 HY3 超集 P0（能力协商、Brutal 封顶） | 11-11 | 已合进 `feat/hy3` | `claude/brave-mendeleev-b0d822` |
| HY3 五项能力：obfs2、fec、mp、portpool、tcp-fallback（只给专属客户端，`docs/features/hy3.md`） | 11-13 | 分支，未上线 | `feat/hy3` |
| WireGuard 出站、DNS 规则、geosite、WS early data、VLESS Encryption | — | 计划 | 没排期 |
| 不做：Hysteria v1；适配其他节点后端 | 10-29 | — | 见 decisions |
