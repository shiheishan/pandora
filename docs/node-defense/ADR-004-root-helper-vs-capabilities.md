# ADR-004：内核层用 root 权限小助手 + nft 表，不给主进程 CAP_NET_ADMIN

状态：采纳（DEF-501/502，2026-10-31）。端口扫描侧的实测见 ADR-001（方案 A 胜出，nft 动态集合）。

## 问题

端口扫描（对没有监听的端口发 SYN）到不了用户态的 accept，只能在数据包层面看。要把这件事做成生产可用，需要回答三件事：内核侧谁来改 nft、主进程要不要拿网络权限、助手本身的攻击面怎么收。

## 方案

三段式，权限只落在最小的一段上：

1. **主进程（pdnd，`pandora-native`）不拿任何网络能力**。它把「最终 deny 集合 + 端口扫描参数 + 服务端口集合 + never-block 前缀」写成一份 0600 的固定格式 JSON（`/var/lib/pandora-native/defense/rules.json`，schema 见 `pdnd/fwhelper/rules.go`）。
2. **root 助手（`pandora-native defense-apply`）** 由 systemd path 单元在规则文件变化时触发、timer 每分钟兜底触发。它读那份 JSON、严格校验（固定表名、固定格式、条数与前缀宽度上限、JSON 里不能夹 nft 语法），生成 nft 脚本，**一次事务**替换 `inet pandora_defense` 表；失败时内核里原有规则不动，开机或表被删时退回上一份成功应用的规则。
3. **节点到面板只走原来的 gRPC 长连接**，不新增入站端口、不新增监听。

助手单元（`pdnd/release/pandora-native-defense.service`）的加固清单：

```
User=root
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ReadWritePaths=-/var/lib/pandora-native/defense
CapabilityBoundingSet=CAP_NET_ADMIN CAP_DAC_OVERRIDE
RestrictAddressFamilies=AF_NETLINK
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectKernelLogs=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
RestrictNamespaces=true
RestrictRealtime=true
RestrictSUIDSGID=true
LockPersonality=true
MemoryDenyWriteExecute=true
SystemCallArchitectures=native
SystemCallFilter=@system-service
```

只放行 `AF_NETLINK`（nft 经 netlink 与内核对话）、只留两个能力：`CAP_NET_ADMIN`（改 nft）与 `CAP_DAC_OVERRIDE`（读 pandora 属主的 0600 规则文件，与已有的升级助手同一手法）。**必须留在宿主网络命名空间**，所以不能 `PrivateNetwork`。

## 否决的方案

- **主进程直接拿 `CAP_NET_ADMIN`**：pdnd 处理的是不可信网络输入（TLS 解析、协议解析、大量并发连接），让它带着改防火墙的能力跑，等于把「协议实现里的一个内存漏洞」升级成「可以改本机防火墙」。DF-501 实测表明助手方案的 CPU 增量最小（每百万 SYN 约 +20%，一核扛 80 万 pps 以上），没有为了性能牺牲这个边界的理由。
- **给二进制加 setcap 而不是用 systemd 单元**：`setcap` 的能力跟着文件走，在线升级换二进制时容易丢（或误给错文件）；systemd 单元是声明式的，`CapabilityBoundingSet` 还能同时限制「用不到的能力一律没有」。而且文件能力对「谁执行这个文件」没有约束，单元还能绑 path 触发。
- **NFLOG + 用户态消费者**：实测 CPU 多一倍、洪峰下丢信号（队列满了就看不到），且消费者本身又要特权。见 ADR-001。
- **iptables / nftables 混用**：机器上可能已有 ufw / firewalld 管着 nft，混用会互相覆盖。方案只碰自己那张 `inet pandora_defense` 表，其它表一律不碰；卸载就是删这一张表。

## 代价与已知缺口

- 助手是 root，虽然能力与系统调用都收到了最小集，但它仍是「本机最高权限的一段代码」。对策：输入是固定格式 JSON（不是 nft 语法）、严格校验、失败不动内核现状、可 `--uninstall-kernel-defense` 一键卸掉。
- 只在 Linux + nft 上启用，缺 nft 的机器装不上（安装器显式检查）。
- 只在 WSL 实验室演练过（`docs/node-defense/lab/installer-defense-e2e.sh`），真实 VPS 上的发行版差异（旧内核缺动态集合、非 systemd、已有防火墙交互）没验证，记在 DEV-LEDGER。
- 助手的故障（崩溃、nft 应用失败）目前没有上报字段，防御告警评估不到，靠 systemd 单元状态与 RUNBOOK 第 18 章自查。
