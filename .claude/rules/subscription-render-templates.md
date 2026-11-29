---
paths:
  - "panel/internal/module/subscription/render/request*"
  - "panel/internal/module/subscription/render/clash_meta*"
  - "panel/internal/module/subscription/render/surge*"
  - "panel/internal/module/subscription/render/quantumultx*"
  - "panel/internal/module/subscription/render/singbox_template*"
  - "panel/internal/module/subscription/render/expired*"
  - "panel/internal/module/subscription/render/surfboard*"
---

# 订阅渲染：内置模板、Surge / Quantumult X、sing-box 附带模板

## 内置模板与占位替换
- 后台自定义模板 10-21 起整条删掉（编辑接口先删，拉取侧的 `Request.Template` 与表 `subscription_templates` 随迁移 00068 删）；订阅一律用内置模板，URI、Shadowrocket、SIP008 本来就没有模板
- 内置模板：`defaultClashMetaTemplate`（Clash Meta 专用，`render/clash_meta.go`，2026-11-03 起对照 mihomo 文档、狗狗与糖果云/红杏的配置做成完整的：通用选项 `ipv6: true`（2026-11-09 起：只有 AAAA 的入口域名要它才连得上，关着时连 IPv6 字面量与每节点 `ip-version` 都不走 IPv6，`TestClashMetaEnablesIPv6` 守着；`dns.ipv6` 同开）、`unified-delay`、`tcp-concurrent`、`profile.store-selected`、`sniffer`（端口用 mihomo 文档的缺省，不用全端口）；`dns` 用 redir-host（2026-11-10 起：fake-ip 的假地址会让手机上其他 App 联网异常，`TestClashMetaDNSFollowQiqiyunTemplate` 守着；sniffer 开 `override-destination`（redir-host 下用嗅探到的域名代替可能被污染的 IP 去连；2026-11-10 实测本机系统 DNS 会把 google.com、chatgpt.com 解析到假地址），不带 `store-fake-ip`、`fake-ip-range`、`fake-ip-filter`、`prefer-h3`），2026-11-09 起沿用七七云旧模板（Xboard 库里那份）的写法：2026-11-10 起（用户「照瑶瑶他们的配置，我们只多几个备用 DoH」）不写 `nameserver` 与 `nameserver-policy`，普通域名走系统 DNS，只有节点域名走 `proxy-server-nameserver`（我们自己的 DoH）与 `proxy-server-nameserver-policy`、`cache-algorithm: arc`；策略组（用户 2026-11-09 要求沿用旧模板，并定「这一版去掉 AI 服务」「策略保留默认自动选择故障转移」，取代 11-03 的四组）：节点选择（手动，含自动选择、故障转移、信息节点与 DIRECT）/ 自动选择（url-test，间隔 600、tolerance 300、lazy，连通性检查只认 HTTP 204（`expected-status: 204`，故障转移同一检查））/ 故障转移（fallback）/ 流媒体（跟节点选择，可单独指定）；没有 AI 服务与 AI自动，AI 域名、Copilot 与 AI 域名的 DoH 都落节点选择；规则另有 Copilot 域名走节点选择（必须排在 microsoft.com 直连之前）；旧模板的 11 个外部规则集（Lan、Advertising、OpenAI、Claude、Gemini、Copilot、Telegram、YouTube、Netflix、GitHub、China）**不沿用**，规则仍是内联的（理由见下：移动端内核启动下载规则集慢或失败会让 VPN 起不来），Telegram、GitHub 本来就落在兜底的节点选择；守卫 `render/clash_meta_template_test.go`；规则：内网与几条广告域名、AI（OpenAI、Claude、Gemini，走节点选择）与流媒体（Netflix、Disney、HBO、YouTube、Hulu、Spotify）两组上游规则、苹果、微软、国内常用站点直连、`GEOIP,CN`，兜底节点选择。AI 与流媒体两组规则来自 blackmatrix7/ios_rule_script，由 `go run ./tools/clashrulesgen`（上游不通时加 `-src <目录>` 读已下载的文件）生成 `render/clash_meta_rules_data.go`，内联进订阅，上游更新后手动重跑、看 diff 再提交。Claude 显式规则（含下载、浏览器例外）之后、通用 AI 和国内直连之前，仅 Clash Meta 加 `GEOSITE,anthropic,<target>`：有候选走 `Claude`，无候选走 `REJECT`。`events.statsigapi.net` 仍优先走节点选择。`anthropic` 是用户授权的唯一 geosite 例外，不扩展到其他分类或格式，不给 Claude 加关键字或 NTP 规则。Antigravity 另有独立英文组 `Antigravity`：成员与 Claude 组同一批候选（该格式实际写出的真实节点，排除信息节点和国家代码为 HK 的节点；用户 2026-11-29 定排除香港），无候选时规则严格 `REJECT`、不出组；规则含用户给定的 `antigravity` 关键词、6 个 Cloud Code / AI Code 精确域名，以及 `*cloudcode*.googleapis.com` 兜底。兜底只在支持 `DOMAIN-WILDCARD` 的 Clash Meta 与 Surge 输出，sing-box 用等价 `domain_regex`，其余完整格式只输出关键词与精确域名；Google 登录和资源下载不纳入专组。仍不用 `geodata-mode`、`geo-auto-update` 与外部规则集（移动端启动下载慢或失败会让 VPN 起不来）；模板里没有任何注释或备注。以后要托管规则集再放仓库、由我们的订阅域名下发，现在不做）、`defaultClashTemplate`（Premium、Stash 共用的精简版）、`defaultSurfboardTemplate`、`defaultSurgeTemplate`（与 Surfboard 共用 `renderManagedProfile` 骨架，节点写法各自一份）、`defaultLoonTemplate`；Quantumult X 只出节点行（`quantumultx.go`），没有模板；sing-box 不走文本模板，直接 `singboxFrame` 出 JSON（见下一节）
- Clash Meta 有两套 dns 段（2026-11-21）：A 是上面的 redir-host（缺省，`clashMetaDNSCore`），B 是 fake-ip（`clash_meta_fakeip.go`，`Request.ClashFakeIP`，后台订阅附加设置 `clash_fake_ip` 全站一个开关，缺省关）；两套只换 `{{dns_core}}` 这一段，通用选项、sniffer、节点、策略组、规则共用一份，A 的输出与 golden 逐字不变；B 的 `nameserver` 是境外 DoH 经节点选择、`nameserver-policy` 取规则里 DIRECT 域名后缀走国内 DoH，`fake-ip-filter` 放行局域网、时间同步与联网检测域名；只 Clash Meta，其他格式不受开关影响。守卫 `clash_meta_fakeip_test.go`
- 占位是纯文本替换（`fillTemplate`，`render/request.go`）：Clash 系、Surfboard 与 Surge 的 `{{proxies}}`、`{{proxy_groups}}`，Surfboard 与 Surge 的 `{{subscribe_url}}`（订阅链接为空时 `dropLinesWith` 去掉那行；Surge 自动更新时 UA 是 Surge，链接不用带 flag），Loon 只有 `{{proxies}}`

## Surge 与 Quantumult X 的写法（2026-10-29）
- 只按公开文档写（Surge 手册 Proxy Policy 一节、Quantumult X 仓库 `sample.conf` 的 `[server_local]`），文档没有的写法跳过节点、不近似；本机没有真机，未经客户端导入验证，上线前要拿真机导入一次（见下）
- Surge：ss（经典 AEAD）、vmess/trojan（tcp、ws，TLS 带 sni 与 skip-cert-verify，Trojan 不写 tls 开关）、hysteria2（带 salamander 混淆的跳过）、tuic-v5、anytls、socks5/socks5-tls、http/https、ShadowTLS（ss + `shadow-tls-*`，version=3）。vless 按手册 `policies/vless.html`（iOS 6.0.0+、Mac 6.12.0+；订阅不按 Surge 版本区分，老版本没有这种节点）写：tcp（无加密、TLS、REALITY，Vision 只配带 TLS/REALITY 的 tcp）、ws/httpupgrade（无加密、TLS）、grpc（TLS 或 REALITY，显式写 `grpc-authority` 为下发的 Host）、xhttp（无加密、TLS、REALITY，非 auto 才写 `xhttp-mode`）；h2、mkcp、xhttp-h3、REALITY 配 ws、无加密 grpc 跳过。vmess/trojan 仍没有 REALITY、grpc、httpupgrade、xhttp；没有 SS2022（多用户 iPSK:uPSK 写法没有依据）
- Quantumult X：shadowsocks（经典 AEAD）、vmess（`method=chacha20-ietf-poly1305`）、vless、trojan、http、socks5；传输只有 tcp/ws。TLS 写法：tcp 是 `obfs=over-tls`（Trojan 是 `over-tls=true`），ws 是 `obfs=wss`；`tls-verification` 取 `allow_insecure` 取反，`tls-host` 写 SNI（没配 SNI 而 ws Host 是别的域名时写服务器地址，因为 wss 的 SNI 缺省会跟着 `obfs-host`）。IPv6 地址加方括号（`net.JoinHostPort`）
- Quantumult X 的 VLESS 参数 `vless-flow`、`reality-base64-pubkey`、`reality-hex-shortid` 是按社区转换器的写法，不在 `sample.conf` 里，**没经真机确认**；真机连不上就把 REALITY 分支改成跳过。Surge 的 anytls、hysteria2 要较新的 Surge 版本，旧版导入遇到不认识的类型会整份报错
- 过期提示：Surge 与 Surfboard 共用 `renderExpiredSurfboard`；Quantumult X 是一行 shadowsocks 占位节点，提示写在 `tag=`
- 内置 Clash 模板必须与 golden 逐字节一致（`defaultClashTemplate`）

## sing-box 附带模板（用户 2026-10-07）
- 只有 `FormatSingbox` 走 `singbox_template.go`：TUN、DNS 分流、`strategy: ipv4_only` + `default_domain_resolver` 的 `prefer_ipv4`、远程 rule-set
- 规则集下载出口：`singboxDialectFor(ua)` — 认得出 sing-box ≥1.14 用 `http_clients` + `default_http_client`，否则 `download_detour`（`render/singbox_template.go`）
- 引用必须可解析；无节点时出站退回 `direct`（`template_test.go` 的 `assertSingboxReferencesResolve`）

> 从 `subscription-render.md` 拆出，按路径单独加载，文字未改。
