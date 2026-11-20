---
paths:
  - "panel/internal/module/subscription/service/doh*"
  - "panel/internal/module/subscription/service/import*"
  - "panel/internal/module/subscription/service/watermark*"
  - "panel/internal/module/subscription/service/legacy*"
  - "panel/internal/module/subscription/render/watermark*"
  - "panel/internal/module/subscription/handler/legacy*"
  - "panel/internal/module/subscription/handler/import_*"
  - "panel/internal/module/subscription/handler/doh*"
---

# 订阅 DoH、导入页、水印与旧链接

> 从 `module-subscription.md` 拆出的小节，文字未改。其余规则在 `module-subscription.md`；完整原文见 `docs/rules-history/`。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 站点级 DoH 密钥 → `module-subscription-doh-keys.md`（`subscription/service/doh_keys*`）
> - 订阅导入页、水印、旧版订阅地址兼容、旧链接仍被拉取的归因、订阅 `filter`、管理员订阅链接 → `module-subscription-import-legacy.md`（`service/import*`、`watermark*`、`legacy*`、`render/watermark*`、`handler/legacy*`、`import_*`）

## 私有 DoH（`<订阅链接>/dns-query`，2026-11-03）
- 路由 `GET|POST /:prefix/:token/dns-query`（`handler/handler.go` 的 `RegisterRoot`，处理在 `handler/subscribe.go` 的 `doh`，RFC 8484 的 `?dns=` 与 POST 报文）：令牌就是订阅令牌，不另发密钥，换链接即吊销；认证与拉取共用 `Service.authenticate`（前缀、令牌、凭据、订阅状态、主人账号，失败都 `ErrPullDenied` 并按来源采样记日志），线路共用 `deliverableNodes`。**订阅已过期也不答**（`verdict != pullLive` 回 `ErrPullDenied`）。
- 失败一律回 `httpx.NoRoute`（与别的三段路径落到引擎 NoRoute 的响应同形），**不回订阅的伪装页**：否则探测者能分出这条路径存在。限流 429、分发没装配 503、DNS 报文不合法 400 例外。请求已被客户端取消（ctx 已取消且错误链含 `context.Canceled`）时，这条路径与订阅拉取的失败日志降为 Debug，响应不变；其余失败仍记 ERROR（`handler/subscribe.go`）。
- 只回答这份订阅自己线路对应的伪装域名（`ResolveDoH` 用 `deliverableNodes` 的 `Host` 经伪装域名表反查）：别的套餐的入口地址不会泄露，查别的名字回 NXDOMAIN；只有 A 记录（AAAA 与其它类型回空答案 NOERROR），TTL 600 秒（`dohTTL`，也是改入口 IP 后的生效时间；大于内置模板自动选择的 300 秒测速间隔，测速时解析结果总是热的）；每份凭据每小时默认 1800 次（`sub_doh`，配置 `subscription.doh_limit_per_hour` 可调，1–1000000；多人共用一份凭据时要调大，2026-11-04 七七云共用令牌一小时 1.3 万次被限流），IP 与网段另有 `sub_doh_ip`、`sub_doh_net`。DNS 报文处理是纯函数 `answerCover`（`service/doh_dns.go`，用 `golang.org/x/net/dns/dnsmessage`）。
- 伪装域名表进程内快照 30 秒（`coverCache`，刷新失败沿用旧快照，从没成功过才报错）；拉取时 `dohURLFor` 拼 DoH 地址：配了 `subscription.doh_base_url`（配置文件或 `PANDORA_SUBSCRIPTION_DOH_BASE_URL`，只收 `https://主机[:端口]`）就用它加 `/<前缀>/<令牌>/dns-query`，订阅文件里不出现面板与订阅域名；没配沿用订阅链接的域名（这时订阅域名的 nginx 要放行这条路径，`deploy/render-nginx.sh`）。专用 DoH 域名放在别的机器上时，那台机器的 nginx 只转发这一条路径回面板，并把客户端真实 IP 经 X-Forwarded-For 带回，面板这边的 nginx 对那台机器的地址 `set_real_ip_from`，限流才按真实客户端算。
- 域名条目（2026-11-20，迁移 00160）：伪装域名表的地址写成域名（自家 DDNS）时，`coverAnswers`（`service/doh_resolve.go`）经 `hostResolver` 现解析：懒触发、同一域名至多每秒查一次系统解析器（`coverResolveTTL`）、查询上限 2 秒、有人在刷新时直接用旧结果、解析失败沿用上次结果（从没解析成功时名字仍存在，答空 NOERROR 而非 NXDOMAIN）；这类伪装域名的答案 TTL 取 `dohTTLDomain`（30 秒），其余仍是 `dohTTL`。订阅令牌通道与站点级密钥通道共用 `coverAnswers`。守卫 `service/doh_resolve_test.go`。
- 拒绝缓存（2026-11-14，`service/doh_denied.go`）：订阅令牌通道上回不来的拒绝（令牌不存在，或凭据已吊销且过了宽限期，即 `authenticate` 返回的 `gone`）按 sha256(令牌) 进程内缓存 5 分钟（`dohDeniedTTL`，上限 2 万个键，第一次用到才建 LRU），期间同一令牌直接回 `ErrPullDenied`，不查库、不写拉取日志。账号停用、订阅过期或停用能恢复，不进缓存。只用在 DoH：订阅拉取与导入页照常每次认证（旧链接归因要走 `recordRevoked`）。起因：11-08 停用的共用令牌每小时被问几千次。守卫 `service/covers_pg_test.go` 的 `TestResolveDoHDeniedCache`（不写缓存会变红）。
- 测试：`service/covers_pg_test.go`（拉取写伪装域名与 DoH 地址、DoH 回答、认证失败、不泄露别的地址）、`service/doh_dns_test.go`、`handler/doh_test.go`（含「失败与路径不存在同形」）。端到端用 mihomo 真连测过（dns 段原样、DoH 路径与令牌、解析到桩地址）。
- 备用解析（2026-11-09，用户要求沿用七七云旧模板里的四路：当前域名、国内备案域名、德国明文 udp/tcp）：配置 `subscription.doh_backup_base_urls`（备用私有 DoH 的 https 前缀，转发到同一个面板，订阅令牌通用，每份订阅拼成 `<前缀>/<订阅前缀>/<令牌>/dns-query`，`dohBackupURLsFor`）与 `subscription.dns_backup_servers`（`udp://主机:端口`、`tcp://主机:端口`，不认令牌、只答伪装域名的 DNS，`dnsBackupsFor`），都空就和以前逐字节一致。Clash Meta 的伪装域名解析列表是 主 DoH → 备用 DoH → 明文 DNS（mihomo 并发问、先答先用），Stash 的 `proxy-server-nameserver` 只带主 DoH 与备用 DoH（文档只写了 DoH），sing-box 与 Loon 仍只用主 DoH。明文备用没有认证，谁拿到订阅都能问到伪装域名对应的入口 IP，这是旧模板就有的取舍；它的答案要和伪装域名表手动对齐。校验在 `config/validate.go`（`validDNSBackup`）。守卫：`render/clash_cover_test.go` 的 `TestCoverBackupNameservers`、`service/doh_backup_test.go`、`config/dns_backup_test.go`。
