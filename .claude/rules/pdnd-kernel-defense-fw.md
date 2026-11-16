---
paths:
  - "pdnd/fwhelper/**"
  - "pdnd/kernel/defense_fw*"
---

# NativeCore 节点侧防御：内核层助手与桥接

## 内核层助手（fwhelper，DEF-502）

- 主进程没有网络管理权限，只写 `/var/lib/pandora-native/defense/rules.json`（`fwhelper.Rules`：严格固定格式 JSON，字段见 `rules.go`，永远不是 nft 语法）。root 助手 `pandora-native defense-apply` 由 `pandora-native-defense.path`（PathChanged）与 `.timer`（60 秒）触发：校验 → `Compile(now)` → 渲染脚本 → `nft -c` 预检 → 单事务应用；表缺失时退回 `/var/lib/pandora-native-defense/last-good.json`。结果写 `status.json`，被标记的扫描来源写 `scanners.json`（都是 0644，节点只读）。
- 新加规则字段要同时改 `Validate`/`Compile` 的上限与前缀下限（IPv4 /8、IPv6 /16）、`render.go`、`mutate-fwhelper.sh`；封禁项用绝对时间 `expires_unix`，不要写相对 TTL（助手重跑会把相对 TTL 续命）。嵌套前缀由 `prefix.go` 拆成互不相交，总元素数上限 40 万，超了整份拒绝而不是截断。
- 检测集合在重复应用时保留（不 flush），静态集合 flush 后重填；集合类型不兼容时只在预检通过后才删除重建。IPv6 的扫描键是 /64。观察模式（`Scan.Drop=false`）只标记，不丢包。
- 单元不能开 PrivateNetwork（要改宿主的表）；只放 AF_NETLINK，能力集 CAP_NET_ADMIN + CAP_DAC_OVERRIDE，`ReadWritePaths=-/var/lib/pandora-native/defense`。`defense_unit_test.go` 守着这些加固项，改单元要同步。
- 真 nft 的测试在新网络命名空间里跑，没有 root 会跳过（变异会存活），所以 `mutate-fwhelper.sh` 要 root 下跑。端到端：`docs/node-defense/lab/defense-helper-e2e.sh <仓库根>`（会占用 `/var/lib/pandora-native*` 与 `/usr/local/bin/pandora-native`，结束时清理）。
- 方案对比与参数的来龙去脉见 `docs/node-defense/ADR-001-port-scan-detection.md`。

## 内核层桥接（DEF-503，`kernel/defense_fw.go`、`defense_fw_run.go`）
- 节点侧只做两件事：把「本机配置 + 各面板规则表 + 认证成功过的来源 + 自己在服务的 TCP 端口」合成助手认的 `fwhelper.Rules`（纯函数 `buildFirewallRules`），内容变化才原子写出（0600，最短间隔 `fwMinWrite`=15 秒）；读助手的 `status.json` 与 `scanners.json`，把新标记的来源作为 `syn_scan` 信号（权重 30，一次到 L2）送进来源守卫与上报窗口。`main.go` 里 `go kernel.RunKernelFirewall(ctx, log)`，本机配置没开时每轮只是一次原子读。
- 开关只看本机文件 `defense.json` 的 `kernel_fw.enabled`（缺省关；面板打不开它）。`fwActive`：`kernel_fw` 开且 L4 或 L5 的生效状态不是 off。关闭（含从开到关、含上个进程留下启用文件而这次关着）时把文件改写成 `enabled:false`，助手据此拆表；从没用过且没有文件就什么都不写。节点退出不拆表：重启期间内核里的丢弃继续有效，条目自带 TTL。
- 映射：L4 enforce → 扫描判定会丢（`Scan.Drop`）；monitor → 只标记；deny 只收 L4/L5 级、该级生效状态是 enforce、没带 `ReasonObserve`、没过期的条目，到期时刻取规则自己的墙钟 `Deadline.Unix()`（同一份规则每次合成结果一致，不会因取整抖动被当成「变了」），条数超过上限留到期最晚的。never-block 先放固定网段（本机、内网、链路本地、组播）、本机配置 `never_block`，再放认证成功过的来源（IPv4 /32、IPv6 /64，排序后截断到助手的 8192）。没有任何服务端口时扫描判定关掉（否则每个 SYN 都算打到没监听的端口）。
- **放行名单溢出必须整层退化**（I1）：认证来源超过 `fwhelper.MaxNeverBlock` 时，被截断的那些在内核里没有豁免，而 deny 与扫描判定照样会丢它们的新连接。所以 `fwNeverBlock` 返回「是否截断」，`buildFirewallRules` 在截断时把 `Scan.Drop` 置 false 并清空 `Deny`——这一轮内核只标记、不丢包；`syncRules` 用 `warnOnce("neverblock-truncated", …)` 记一条 WARN（同一条只记一次）。**不要**把这里改回「照样丢」：宁可这一刻不拦，也不能赌溢出的是哪些来源。进程内防御按来源逐条判，没有这个上限，不受影响。守卫 `TestFirewallNeverBlockOverflowFailsSafe`、`TestChaosNeverBlockOverflowFailsSafe`，变异体 `c-never-truncation-not-reported`、`c-never-overflow-still-drops`。
- 助手的 never-block 不设前缀宽度下限（放得再宽也只会少丢，且 `fc00::/7` 本来就比 deny 的 /16 下限宽）；deny 仍是 IPv4 ≥/8、IPv6 ≥/16。
- 助手没装、目录不可写、快照过期都只记一条日志（同一条错误只记一次，恢复后清掉），不影响进程内的防御。`FirewallStatsNow()` 已删（没有调用方，DEF-701 要展示时再按需加）；上报里只带 `KernelFWScanFlags`。
- 真内核端到端 `TestKernelFirewallEndToEnd`（root + nft，新网络命名空间，回环上加几个源地址）：扫描者被标记并发信号、之后什么都被丢；普通新用户、宿主上别的服务（节点不知道的端口）、认证过的用户、本机回环不受影响；L4 规则丢与撤；规则覆盖认证过的用户时他仍放行；只观察与 monitor 不进内核；关闭后表被拆。变异检查 `docs/node-defense/mutate-fwbridge.sh`（root 下跑，不得有 SURVIVED）。

> 从 `pdnd-kernel-defense.md` 拆出，按路径单独加载，文字未改。
