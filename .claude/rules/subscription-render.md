---
paths:
  - "panel/internal/module/subscription/render/**"
  - "panel/internal/module/node/protocol/kernel_config*.go"
  - "pdnd/kernel/grpc_*.go"
  - "pdnd/kernel/host_match*.go"
---

# 订阅渲染与节点传输对口

## 先翻译，再渲染
- 库里 `protocol_config` 是 xboard 表单形状；订阅与下发都用内核字段名。node 在 `DeliverableNodes` 里 `protocol.KernelConfig`（`kernel_config.go` / `toKernelConfig`），与节点配置文档同一映射表
- `render` 包只读已翻译的 `Node.Config`，不碰库、不读 `protocol_config` 原始形状（`render/render.go` 包注释）
- 夹具：`nodeapi/vectors/subscription/nodes.json` 的 form 组是表单形状；legacy 组是翻译后的内核形状。新增跳过必须在 `render/matrix_test.go` 的 `renderMatrix()` 登记

## 格式与 UA
- 拉取路径：`render.DetectFormat(ua, target)` → `render.RenderRequest`（`service/pull.go` 经 `liveRequest` 组 `render.Request`）；sing-box 模板选项来自装配时的 `render.Options`（配置 `subscription.singbox`），渲染包内不读环境变量
- 格式：Clash Meta、Clash Premium、Stash、sing-box、Loon、Surfboard、Surge、Quantumult X、SIP008、Shadowrocket（URI + 开头 STATUS 行）、URI。**Surge 与 Quantumult X 是 2026-10-29 用户明确要求补齐 Xboard 功能后新增的专有格式**，取代之前「Surge、Quantumult X 不单做，照旧给 URI」（xboard-parity 4.2、10-07 产品定、10-16 设计稿「Surge 订阅是笔误」三处旧口径作废）；拉取日志的 `format` CHECK 随迁移 00069 放宽
- 分派顺序（`DetectFormat`）：显式 `target`/`flag` 先认（`clash` 遇 Stash UA 给 Stash；Quantumult X 认 `quantumultx`/`quantumult`/`quanx`/`qx`）；UA 按 sing-box 家族 → shadowrocket → loon → surfboard → surge → quantumult → stash → shadowsocks（不含 shadowsocksx/shadowsocksr，给 SIP008）→ URI 名单 → clash 家族（`clashFlavor`）→ URI。分支全在 `formats_test.go`
- Clash Premium 与 Meta：`clashFlavor`，拿不准的「clash」给 Premium（`render/render.go`）；Nextin（星拓，iOS/macOS，内核 mihomo，2026-11-03）：它的节点 UA 缺省是 `clash/nextin` 或 `meta/nextin`，UA 含 `nextin` 一律给 Meta（否则 `clash/nextin` 会拿到 Premium、VLESS 节点全被跳过、导入后没有节点）；Stash 单独一类（`render/stash.go`，在 Meta 形状上按 Stash 文档改，去掉 naive 与 httpupgrade）
- HY3 的 obfs2 节点（hysteria2 + `obfs.type=obfs2`）只有专属客户端能连，现有格式全是第三方客户端，`filterNodes` 一律去掉（`hy3Only`，守卫 `TestFilterNodesDropsHY3OnlyNodes`）；专属客户端格式已在 `docs/protocols/integration.md` 第 4 节定（请求头 `X-Pandora-Core-Types` + Clash Meta 扩展节点，`render/pandora.go`）；fraw `mode=media` 节点只给另声明了 `fraw-media` 的客户端（`pandoraModes`，守卫 `TestPandoraFrawMediaNeedsDeclaredMode`）；hy3/fless/fraw 节点在其它格式里一律跳过。
- 连不上的组合跳过节点，不让一条坏出站拖垮整份订阅（`render/render.go`）；原因清单在 `matrix_test.go` 的 `renderMatrix()`，新格式的在 `matrix_loon_surfboard_test.go`、`matrix_surge_qx_test.go`、`matrix_stash_sip008_test.go`，form + legacy 夹具每个格式都要有一行
- 前处理（`render/request.go` 的 `prepare`）只改副本：`types`（超过 200 字不过滤）/`filter`（超过 20 字不过滤）参数过滤 → 协议前缀（后台开关；照 Xboard 与名字之间不加空格，如 `[vless]香港 01`）→ 信息节点插最前（后台开关；地址 127.0.0.1:1，Shadowsocks）→ 一行格式（`lineFormat`：Loon、Surfboard、Surge、Quantumult X）名字（`lineSafeName`）去掉 `= , " [ ]`、换行与行首注释符 `#`、`;`、`//` → 去重名。一个真实节点都写不出时信息节点也不写，返回的节点数只算真实节点。单测在 `render/request_test.go`
- Loon/Surfboard 一行里其它字段（路径、SNI、密码等）含换行时跳过该节点（`nodeToLoon`/`nodeToSurfboard` 包的一层）；逗号未处理，这些值只由后台填写。Surge/Quantumult X 更严：路径、Host、SNI 等含逗号或换行都跳过（`hasFieldSeparator`、`nodeToSurge`/`nodeToQuantumultX`），它们的文档没有转义写法
- SS 的 udp：Loon `udp=true`、Surfboard 与 Surge `udp-relay=true`、Quantumult X `udp-relay=true`，与 Clash 的 `udp: true`、sing-box 不写 `network` 同一口径；ShadowTLS 只承载 TCP，Loon 仍 `udp=false`、Surge 仍 `udp-relay=false`
- 共享节点缓存不被改：`render/shared_test.go` 覆盖全部 11 种格式与带前处理（前缀、信息节点、types/filter）的 `RenderRequest`，检查机跑 race

## 内置模板与占位替换
- 后台自定义模板 10-21 起整条删掉（编辑接口先删，拉取侧的 `Request.Template` 与表 `subscription_templates` 随迁移 00068 删）；订阅一律用内置模板，URI、Shadowrocket、SIP008 本来就没有模板
- 内置模板：`defaultClashMetaTemplate`（Clash Meta 专用，`render/clash_meta.go`，2026-11-03 起对照 mihomo 文档、狗狗与糖果云/红杏的配置做成完整的：通用选项 `ipv6: true`（2026-11-09 起：只有 AAAA 的入口域名要它才连得上，关着时连 IPv6 字面量与每节点 `ip-version` 都不走 IPv6，`TestClashMetaEnablesIPv6` 守着；`dns.ipv6` 同开）、`unified-delay`、`tcp-concurrent`、`profile.store-selected`、`sniffer`（端口用 mihomo 文档的缺省，不用全端口）；`dns` 用 redir-host（2026-11-10 起：fake-ip 的假地址会让手机上其他 App 联网异常，`TestClashMetaDNSFollowQiqiyunTemplate` 守着；sniffer 开 `override-destination`（redir-host 下用嗅探到的域名代替可能被污染的 IP 去连；2026-11-10 实测本机系统 DNS 会把 google.com、chatgpt.com 解析到假地址），不带 `store-fake-ip`、`fake-ip-range`、`fake-ip-filter`、`prefer-h3`），2026-11-09 起沿用七七云旧模板（Xboard 库里那份）的写法：2026-11-10 起（用户「照瑶瑶他们的配置，我们只多几个备用 DoH」）不写 `nameserver` 与 `nameserver-policy`，普通域名走系统 DNS，只有节点域名走 `proxy-server-nameserver`（我们自己的 DoH）与 `proxy-server-nameserver-policy`、`cache-algorithm: arc`；策略组（用户 2026-11-09 要求沿用旧模板，并定「这一版去掉 AI 服务」「策略保留默认自动选择故障转移」，取代 11-03 的四组）：节点选择（手动，含自动选择、故障转移、信息节点与 DIRECT）/ 自动选择（url-test，间隔 600、tolerance 300、lazy，连通性检查只认 HTTP 204（`expected-status: 204`，故障转移同一检查））/ 故障转移（fallback）/ 流媒体（跟节点选择，可单独指定）；没有 AI 服务与 AI自动，AI 域名、Copilot 与 AI 域名的 DoH 都落节点选择；规则另有 Copilot 域名走节点选择（必须排在 microsoft.com 直连之前）；旧模板的 11 个外部规则集（Lan、Advertising、OpenAI、Claude、Gemini、Copilot、Telegram、YouTube、Netflix、GitHub、China）**不沿用**，规则仍是内联的（理由见下：移动端内核启动下载规则集慢或失败会让 VPN 起不来），Telegram、GitHub 本来就落在兜底的节点选择；守卫 `render/clash_meta_template_test.go`；规则：内网与几条广告域名、AI（OpenAI、Claude、Gemini，走节点选择）与流媒体（Netflix、Disney、HBO、YouTube、Hulu、Spotify）两组上游规则、苹果、微软、国内常用站点直连、`GEOIP,CN`，兜底节点选择。AI 与流媒体两组规则来自 blackmatrix7/ios_rule_script，由 `go run ./tools/clashrulesgen`（上游不通时加 `-src <目录>` 读已下载的文件）生成 `render/clash_meta_rules_data.go`，内联进订阅，上游更新后手动重跑、看 diff 再提交。自己写的规则只用域名后缀，不用关键字（会误伤）；不用 geosite、`geodata-mode`、`geo-auto-update` 与外部规则集（移动端内核启动要下载，慢或失败会让 VPN 起不来；Nextin 文档也建议去掉 geosite）；模板里没有任何注释或备注。以后要托管规则集再放仓库、由我们的订阅域名下发，现在不做）、`defaultClashTemplate`（Premium、Stash 共用的精简版）、`defaultSurfboardTemplate`、`defaultSurgeTemplate`（与 Surfboard 共用 `renderManagedProfile` 骨架，节点写法各自一份）、`defaultLoonTemplate`；Quantumult X 只出节点行（`quantumultx.go`），没有模板；sing-box 不走文本模板，直接 `singboxFrame` 出 JSON（见下一节）
- 占位是纯文本替换（`fillTemplate`，`render/request.go`）：Clash 系、Surfboard 与 Surge 的 `{{proxies}}`、`{{proxy_groups}}`，Surfboard 与 Surge 的 `{{subscribe_url}}`（订阅链接为空时 `dropLinesWith` 去掉那行；Surge 自动更新时 UA 是 Surge，链接不用带 flag），Loon 只有 `{{proxies}}`

## Surge 与 Quantumult X 的写法（2026-10-29）
- 只按公开文档写（Surge 手册 Proxy Policy 一节、Quantumult X 仓库 `sample.conf` 的 `[server_local]`），文档没有的写法跳过节点、不近似；本机没有真机，未经客户端导入验证，上线前要拿真机导入一次（见下）
- Surge：ss（经典 AEAD）、vmess/trojan（tcp、ws，TLS 带 sni 与 skip-cert-verify，Trojan 不写 tls 开关）、hysteria2（带 salamander 混淆的跳过）、tuic-v5、anytls、socks5/socks5-tls、http/https、ShadowTLS（ss + `shadow-tls-*`，version=3）。没有 vless、REALITY、grpc、httpupgrade、xhttp、SS2022（多用户 iPSK:uPSK 写法没有依据）
- Quantumult X：shadowsocks（经典 AEAD）、vmess（`method=chacha20-ietf-poly1305`）、vless、trojan、http、socks5；传输只有 tcp/ws。TLS 写法：tcp 是 `obfs=over-tls`（Trojan 是 `over-tls=true`），ws 是 `obfs=wss`；`tls-verification` 取 `allow_insecure` 取反，`tls-host` 写 SNI（没配 SNI 而 ws Host 是别的域名时写服务器地址，因为 wss 的 SNI 缺省会跟着 `obfs-host`）。IPv6 地址加方括号（`net.JoinHostPort`）
- Quantumult X 的 VLESS 参数 `vless-flow`、`reality-base64-pubkey`、`reality-hex-shortid` 是按社区转换器的写法，不在 `sample.conf` 里，**没经真机确认**；真机连不上就把 REALITY 分支改成跳过。Surge 的 anytls、hysteria2 要较新的 Surge 版本，旧版导入遇到不认识的类型会整份报错
- 过期提示：Surge 与 Surfboard 共用 `renderExpiredSurfboard`；Quantumult X 是一行 shadowsocks 占位节点，提示写在 `tag=`
- 内置 Clash 模板必须与 golden 逐字节一致（`defaultClashTemplate`）

## sing-box 附带模板（用户 2026-10-07）
- 只有 `FormatSingbox` 走 `singbox_template.go`：TUN、DNS 分流、`strategy: ipv4_only` + `default_domain_resolver` 的 `prefer_ipv4`、远程 rule-set
- 规则集下载出口：`singboxDialectFor(ua)` — 认得出 sing-box ≥1.14 用 `http_clients` + `default_http_client`，否则 `download_detour`（`render/singbox_template.go`）
- 引用必须可解析；无节点时出站退回 `direct`（`template_test.go` 的 `assertSingboxReferencesResolve`）

## ShadowTLS / 协议写法
- Shadowsocks 节点同端口 TCP、UDP 都听（用户 2026-10-14 定）：Clash 系 `udp: true`，sing-box 不写 `network`，URI（SIP002）无 UDP 开关（矩阵 `ss-aes128`、`ss-chacha`）
- sing-box：外层 `shadowtls` + 内层 ss `detour`；握手端口在 `kernel_config.go` 的 shadowtls 分支折进 `server`（监听 `server_port` 占住）；ShadowTLS 只承载 TCP，Clash 仍 `udp: false`、sing-box 内层仍 `network: tcp`
- Shadowsocks 2022（SIP022 + SIP023 多用户，共用约定 2026-10-14）：node 在 `DeliverableNodes` 里给 2022 节点的 `Node.Config` 注入 `password` = base64(服务端身份密钥 iPSK)（与节点配置文档同键同值，`node/service/ss2022.go`；中转浅拷贝父节点 Config，用父节点那把）。render 的 `ssPassword`（`render/opts.go`）拼客户端密码 `base64(iPSK):base64(uPSK)`，uPSK = SHA-256("pandora/ss2022/user-psk/v1" || 0x00 || 小写代理 UUID) 取前 keyLen 字节，与 pdnd 各自实现，向量钉在 `render/ss2022_test.go`；iPSK 缺失或长度不符跳过节点
  - 格式：Clash Meta、sing-box、Shadowrocket/URI、SIP008 写冒号密码；Clash Premium 跳过（不认 2022）；Surfboard 跳过（文档要求 2022 密码是单个定长 base64）；Loon、Stash 暂时跳过（官方文档的 2022 只有单个 password，没提 SIP023 冒号多密钥写法；真机确认能连后再放开，放开时记下客户端版本与证据，同步改 `ss2022CipherHint`）；`2022-blake3-chacha20-poly1305` 一律跳过（SIP023 身份头用 AES，chacha20 版做不了多用户，面板 schema 也不开放）。
  - URI（SIP002）：2022 的 userinfo 不做 base64，`url.QueryEscape(method) + ":" + url.QueryEscape(password)`；经典 AEAD 仍是 base64url
  - 夹具：nodes.json 的 form 组 `ss2022-aes128`/`ss2022-aes256` 的 config 带 `password`（低熵虚构值，免得 gitleaks 误报；KernelConfig 不产出，`kernel_config_parity_test.go` 对照时剥掉），legacy 组 `ss2022-chacha` 钉住跳过
- httpupgrade 在 Clash 里常写 `ws` + `v2ray-http-upgrade`；URI 里 mKCP 用 `type=kcp`（矩阵 `vless-mkcp`）
- h2（`parseStream` 的 `h2` 分支，Host 回落节点地址）：Clash `network: h2` + `h2-opts: {host: [..], path}`、sing-box `transport: {type: http, method: PUT}`、URI / vmess JSON `type=h2` / `net=h2`；没有 TLS 也没有 REALITY 的存量 h2 节点各格式一律跳过（`Unsupported`）。**mihomo 的 trojan 出站不认 h2（官方 v1.19.32 实测）→ Clash 跳过 trojan+h2**，Premium 只给 vmess；Stash、Surge、Loon、Surfboard、Quantumult X 都跳过（矩阵 `vless-tls-h2` 等四行）。真连证据：`pdnd/kernel/mihomo_protocols_interop_test.go` 的 `vless-h2-tls`、`vmess-h2-tls`、`vless-reality-h2`，以及订阅 E2E 里的 sing-box
- AnyTLS + REALITY（`security=reality`，`isAnyTLSReality`）：**只有 sing-box 渲染**（`singboxStreamTLS` 的 `tls.reality`）；Clash / Stash 跳过（mihomo v1.19.32 的 anytls 出站不认 `reality-opts`，实测握手失败），URI、Surge、Loon、Surfboard 跳过（没有通行写法）。矩阵行 `anytls-reality`
- naive + `allow_insecure`：sing-box / URI 跳过（`naive-insecure`）；TLS+gRPC 且 SNI≠Host：Clash/sing-box 跳过，URI 可用 `authority`（`trojan-tls-grpc-sni`）

## pdnd 与订阅同一口径
- gRPC 传输是 gun 帧（`pdnd/kernel/grpc_stream.go`）；不要当裸流读写。REALITY+gRPC 时客户端 `:authority` 是 REALITY server name
- `requestHostMatches`（`pdnd/kernel/host_match.go`）：Host / `:authority` 不比端口、IPv6 去括号、大小写不敏感；没配 host 不检查
- 改 gun 或 Host 匹配后跑 subscription-e2e 实连（见 `.claude/rules/pdnd-kernel.md` 互操作一节）

## ECH 与中转（迁移 00045）
- `Node.ECHConfigList` 非空才写 ECH：Clash Meta `ech-opts {enable: true, config: base64(ECHConfigList)}`，sing-box `tls.ech {enabled: true, config: PEM 行数组}`（与 Xboard `ManageController` 生成的同格式）；只给 vless/vmess/trojan 的普通 TLS（非 REALITY）、AnyTLS、naive（sing-box），Clash Premium 与 Stash 不写（`render/clash.go`、`singbox.go`、`stash.go`，单测 `render/ech_test.go`）。node 侧只在 `protocol.ECHCapable` 时填它，渲染侧再按协议挡一次。
- 中转线路在 node 侧由父节点派生（`relayRenderNode`），渲染层看到的就是普通 `Node`。节点标签只在后台用，`render.Node` 不带标签，订阅文件与门户预览都不出。

## 与 subscription 模块的边界
- 配置名：`render.ProfileName` + `render.ContentDisposition`（`render/profile.go`，调用处 `service/pull.go`、`service/portal.go`）；门户 `client_name` 同口径。配置名：有备注名只显示备注名，没起备注名是「站点名 · 套餐名」（用户 2026-11-11 定，取代 11-09 的「不带套餐名」；套餐名经 30 秒缓存取，拉取多不了往返）；清空备注回到默认；守卫 `TestProfileName`、`TestPullProfileNameDefaultNoteCleared`、golden `manifest.json`。改名不 `notifyRoster`
- 主人账号非 active：拉取 `ErrPullDenied`（伪装 404），不给过期提示（`service/pull.go`）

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

## 自签证书指纹与 client_* 参数（2026-11-03）
- 线路 Config 带 `cert_fingerprint` 且 `cert_mode=self` 时（`selfCertPin`），`tlsHints` / `streamOpts` 的 `CertPin` 非空并让 `Insecure` 为真：Clash 系写 `fingerprint`（mihomo 按它钉扎）加 `skip-cert-verify`（Stash 等不钉扎的客户端兜底）；其余格式按 `Insecure` 跳过校验，行为同手填自签。sing-box 暂不写钉扎字段（`certificate_public_key_sha256` 要 1.13+）。
- `client_*` 参数（面板 `protocol/client_params.go`）：Clash 在 `clash_client_params.go` 翻成 mihomo 字段；sing-box 翻 tuic 的 `udp_relay_mode` / `zero_rtt_handshake`、anytls 的 `idle_session_*` / `min_idle_session`。
- 多路复用 `client_mux_*`（2026-11-10）：vless / vmess / trojan / shadowsocks 上，Clash Meta 写 `smux: {enabled, protocol, max-connections, padding}`，sing-box 写 `multiplex: {enabled, protocol, max_connections, padding}`；没填的不写（客户端默认）；Premium、Stash（`stash.go` 删 `smux`）及其余格式不写；VLESS 带 flow 不写。守卫 `TestMuxRendering`。节点端 sing-mux 互通见 pdnd-kernel。**没有真客户端验证**（mihomo、sing-box 本体），只用 sing-mux 库自己的客户端测过；上线后用真 mihomo 连一次。

## hysteria2 端口跳跃（2026-11-11）
- `render/hysteria2_hop.go`，只出官方文档与源码确认过的写法：Clash Meta `ports`（主端口在前、区间用横线）+ `hop-interval` 整秒数（mihomo 不认 "30s"）；sing-box 只给 UA 认得出内核 ≥ 1.11 的（`singboxHy2Hop`，在 `renderSingbox` 里调）：`server_ports` 用冒号区间（单个端口写 `c:c`、带主端口），删掉互斥的 `server_port`，`hop_interval` 写 `Ns`。hysteria2:// 链接（官方多端口写在 host 里、`mport` 不是官方参数）、Stash（`stash.go` 删 `ports` / `hop-interval`）与其余格式不出。Config 里有没有 hop_ports 由 node 投放侧按节点端能力决定（module-node-protocol「端口跳跃」）。守卫 `render/hysteria2_hop_test.go`。**没有真客户端验证**，第二阶段真机验收时补。
