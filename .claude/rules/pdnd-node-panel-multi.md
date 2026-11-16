---
paths:
  - "pdnd/panels*"
  - "pdnd/tenants*"
  - "pdnd/addpanel*"
  - "pdnd/core/scoped*"
---

# 节点端：多面板（pdnd/panels.go、tenants.go、addpanel.go、core/scoped.go）

一个 `pandora-native` 进程接多个面板，每个面板的流量与在线人数各自精确入账，互不串。

- 配置：`config.json` 的 `panel` 段是主面板（名字固定 `main`，安装器只管它，向后兼容）；其余面板写在 `panels` 数组，或每个面板一个文件放配置文件同目录的 `panels.d/<名字>.json`
  （`pandora-native add-panel --name <名> --panel <host:port> --ca-sha256 sha256:<hex> --token-file|--token-stdin` 接入并写这个文件，重启后生效，以 root 运行）。名字 `^[a-z0-9][a-z0-9-]{0,31}$`，不许叫 `main`。
  接入顺序：主面板、数组、抽屉文件（按文件名排序）；同机端口先到先得，所以顺序就是冲突时谁赢。
- 各面板独立：身份目录（缺省 `<cache_dir>/panels/<名>/identity`）、`node.Server`（单 goroutine 主循环）、会话、流量缓冲与上报节拍、证书管理器与 `acme/`、落盘缓存（主面板仍是 `cache_dir` 本身，与升级前一致）。
  共用的只有一个 NativeCore 和进程级端口登记表。只有主面板有升级器、声明 `upgrade_v1`；额外面板不声明（一个进程只有一个二进制可换）。
- 隔离靠 `core.ScopedCore`：每个面板拿到内核的一个视图，入站 tag 统一加前缀 `hex(sha256("pandora-tag\n"+serverID)[:4])+"/"`（固定 9 字符，各面板的前缀互不为前缀）。
  装卸入站、增删用户、`GetTraffic`、`OnlineIPs`、`InboundReady`、`SetInboundOwner` 都只作用于本视图前缀下的入站，所以两个面板可以用相同的节点 id 与 uid 而不串账。
  视图上的 `Start`/`Close` 是空操作（内核生命周期归进程）；关停时 `CloseAndDrainTraffic` 在内核上做一次，再用 `Filter` 按前缀拆给各面板收尾上报。
  单面板部署不加前缀、日志里没有 `panel_name`，行为与升级前一致。
- 跨面板端口冲突只说「本机其他服务」，不泄露对方面板的节点 id；内核证书源取各面板 `certSources` 里 NotAfter 最新的；
  HTTP-01 挑战进程内串行（`certs/issuer.go` 的 `http01Mu`，都要占 80 端口）；lego 的全局 logger 只由第一个 Manager 接管（`certs.Options.KeepLegoLogger`）。
- 日志里面板名的字段叫 `panel_name`（`panel` 已被会话用来记面板地址）。
- 测试：`core/scoped_test.go`（前缀形状、互不为前缀、Filter 拆分）；`node/multipanel_kernel_test.go` 用真 NativeCore 加 SOCKS 客户端证明同 node id / 同 uid 两个面板的字节数各自精确；`panels_test.go`、`addpanel_test.go`。

> 从 `pdnd-node-panel.md` 拆出，按路径单独加载，文字未改。
