---
paths:
  - "panel/internal/module/subscription/render/*cover*"
  - "panel/internal/module/subscription/render/clash_meta_dns*"
  - "panel/internal/module/subscription/render/stash*"
---

# 订阅渲染：伪装域名与私有 DoH

## 伪装域名与私有 DoH（Clash Meta 与 sing-box，迁移 00084）
- 目的：订阅文件里不出现入口 IP。`Request.Covers`（入口地址 → 伪装域名）与 `Request.DoHURL`（这份订阅专属的 DoH 地址）都有时，**只有 Clash Meta**（`FormatClash`）把 `n.Host` 命中的节点 `server` 写成伪装域名，并在 Meta 模板 dns 段的 `proxy-server-nameserver`（公共 DoH 写成带 `#DIRECT` 的国内地址，固定直连）后面写 `proxy-server-nameserver-policy: {伪装域名: [DoH 地址]}`（`clashMetaDNSPolicy`，`render/clash_meta.go`）；没有伪装域名时没有这一段。私有 DoH（`ResolveDoH`，`doh_dns.go`）A 回 IPv4、AAAA 回 IPv6：这份订阅命中的伪装域名，加上表里挂在同一个域名下的另一族地址（只补已命中的域名，不泄露别的条目）；没有对应族的地址时回空答案 NOERROR。Meta 模板本身的 dns 与 `unified-delay` 一直都有，不再只在有伪装域名时才出现。
- **必须是 `proxy-server-nameserver-policy`**：模板设了 `proxy-server-nameserver` 时，`nameserver-policy` 对节点域名不生效（mihomo v1.19 实测）。私有 DoH 不通时 mihomo 连不上、不回落公网解析（实测），所以不会把握手发给伪装域名背后的真实站点。`system` 让没命中的域名解析与没有 dns 段时一致。
- 只有成功写出的节点才把它的伪装域名记进 dns 段（跳过的节点不记）；Premium 与下面没列的格式（Surge、Surfboard、Quantumult X、URI、Shadowrocket、SIP008 等）不写伪装域名也不写 dns 段（`TestCoverHostOnlyForClashMeta` 守着），它们仍是真实地址。能不能支持按各客户端文档判断：**Surge**（手册明写代理服务器的主机名从不匹配 `[Host]`，防解析死循环）、**Quantumult X**（节点订阅只带节点行，`[dns]` 在用户自己的配置里）、**URI 类**（没有解析指令）做不到；Surfboard 文档只写了 `[Host] 域名 = server:IP`，没写 DoH 地址与代理服务器主机名是否适用；Hiddify（2026-11-03 用 hiddify-core 5.4.0 的 `build` 实测：sing-box 格式里的 `dns` 段被丢掉，出站的 `domain_resolver: dns-cover` 报 `domain resolver not found`，所以 Hiddify 拿不了；响应头 `DNS` 是全局 DNS，私有 DoH 只认伪装域名，不能用）。Surfboard 没有文档依据，不写。
- **sing-box**（`render/singbox_cover.go`，`singboxCoverFor`）：命中的出站 `server` 写伪装域名并带 `domain_resolver: {server: dns-cover, strategy: ipv4_only}`，`dns.servers` 多一项 `{type: https, tag: dns-cover, server, server_port, path}`（取自订阅专属的 DoH 地址；主机是域名时再带 `domain_resolver: dns-direct`，1.14 的 `sing-box check` 要求，IP 形式不带）。ShadowTLS 的 `domain_resolver` 写在外层出站上，内层 Shadowsocks 不写。实测 1.13.21 与 1.14.4：解析走 DoH 的 POST、路径带令牌，DoH 不通时解析直接失败、不回落别的 DNS 服务器；`sing-box check` 对生成的配置通过。**只给 UA 里认得出 sing-box 内核且 >= 1.12 的客户端**（`singboxCoreVersion`）：Hiddify、Karing 这类第三方客户端只取出站、DNS 用自己的，给它们写一个它们没有的 dns-cover tag 会让整份配置失效，所以它们与认不出版本、低于 1.12 的客户端照旧拿真实地址（`TestSingboxCoverNeedsOfficialCore` 守着）。模板本来就按 1.12 起的新写法出 DNS，所以不再为旧内核另写。
- 伪装域名挂在入口地址上（表 `node_cover_hosts`，node 模块），按 `Node.Host` 匹配，所以同一地址的节点与中转线路共用一个伪装域名、端口各自不同；Host 要和表里的地址写法一致才匹配（IPv6 行只用于 DoH 的 AAAA 答案）。表由 subscription 经 `NodeSource.CoverHosts` 取，不进 node 的线路缓存。
- **Loon**（`render/loon_cover.go`，依据 nsloon.app 的 Subscription Node Configuration）：命中的节点 `server` 写伪装域名，输出改成带 `[Host]`、`[Proxy]` 两段的订阅文件，`[Host]` 里每个伪装域名一行 `域名 = server:<DoH 地址>`；文档写明订阅节点的服务器域名先按订阅文件的 `[Host]` 解析、选定节点专用 DNS 后失败不回落。没有伪装域名时仍是只有节点行的无分段写法。**没有真机验证**，`[Host]` 对「订阅文件里的节点」生效的写法取自文档；上线后要用真机的 Loon 导入一次。
- **Stash**（`withStashCoverDNS`，依据 stash.wiki 内置 DNS 服务）：Stash 的 dns 段没有按域名指定的写法，只有整份 `proxy-server-nameserver`（专门解析代理服务器域名、不走代理规则、支持 DoH）与只能写 IP 的 `default-nameserver`。所有代理服务器域名都会问这个 DoH，而它只认伪装域名，所以只在每个节点地址要么是 IP 字面量、要么是伪装域名时才写（`stashCoverUsable`），否则整份保持真实地址。**没有真机验证**，且文档没写 `proxy-server-nameserver` 失败时是否回落，上线后要用真机的 Stash 导入一次。
- **Nextin**（iOS/macOS，内核 mihomo，UA 缺省 `clash/nextin`、`meta/nextin`）：用户 2026-11-03 实测能用伪装域名；它没连上 VPN 时测不出延迟、连上才有（官方文档说没连也能测，实际不是），不是订阅的问题。曾一度因为后台日志里分不出 DoH 查询是谁发的、把它排除出伪装域名（`1e4ef5ea`），证据不足，已撤销（用户要求 Nextin 也要隐藏真实 IP）。
- 渲染包对 `Covers` 只读不改；节点副本改 `Host` 只在 `renderClash` 的 `convert` 里发生。
- 备用解析（`Request.DoHBackups` / `DNSBackups`，2026-11-09）：Clash Meta 的 `proxy-server-nameserver-policy` 每个伪装域名写成 `[主 DoH, 备用 DoH…, 明文 DNS…]`，Stash 的 `proxy-server-nameserver` 写 `[主 DoH, 备用 DoH…]`（`renderCtx.coverNameservers(plain)`，`render/clash_cover.go`）；没配备用时输出不变。来源与取舍见 `module-subscription.md` 的私有 DoH 一节。

## 节点地址替换映射（2026-11-16，用户定）
- 后台「替换映射」像查找替换：设置键 `subscription.host_rewrites`（`settings/service/subscription_rewrites.go`，最多 100 条，每条 `find` / `replace` / `formats` / `enabled` / `note`；地址收 IP 或至少两段的域名，转小写，不带协议端口）。拉取时 `hostRewritesFor(format, 规则)`（`subscription/service/pull_extras.go`）挑出对本次格式启用的，同一地址取表里靠前的，经 `Request.HostRewrites` 交给渲染；`prepare` 在过滤之后、对自己的节点副本做一次精确匹配（不区分大小写，不连环替换，`render/rewrite.go`），只换 `Host`，规则、分组、SNI 不动。
- 与伪装域名的关系：替换发生在伪装域名查表之前，所以某个地址在 Clash Meta、Stash、Loon、sing-box 上被替换后，不再命中伪装域名（也就不写 DoH 解析）；想让这些客户端继续用伪装域名就别给它们选这条。后台的「选中不支持 DoH 的」预设是 clash-premium、shadowrocket、surge、surfboard、quantumultx、sip008、uri；sing-box 里低版本与 Hiddify 同一格式分不开，需要时自己勾选。
- 设置组写在 `SetSubscriptionExtras`（整张表替换、只在有改动时写审计，`diff` 改用 `reflect.DeepEqual`）；格式清单 `HostRewriteFormats` 与 `render.Format` 取值一致，守卫 `TestHostRewriteFormatsMatchRender`。没有 IPv6 的客户端网络连不上只有 AAAA 的目标域名，界面说明里写了。

> 从 `subscription-render.md` 拆出，按路径单独加载，文字未改。
