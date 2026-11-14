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

## 私有 DoH（`<订阅链接>/dns-query`，2026-11-03）
- 路由 `GET|POST /:prefix/:token/dns-query`（`handler/handler.go` 的 `RegisterRoot`，处理在 `handler/subscribe.go` 的 `doh`，RFC 8484 的 `?dns=` 与 POST 报文）：令牌就是订阅令牌，不另发密钥，换链接即吊销；认证与拉取共用 `Service.authenticate`（前缀、令牌、凭据、订阅状态、主人账号，失败都 `ErrPullDenied` 并按来源采样记日志），线路共用 `deliverableNodes`。**订阅已过期也不答**（`verdict != pullLive` 回 `ErrPullDenied`）。
- 失败一律回 `httpx.NoRoute`（与别的三段路径落到引擎 NoRoute 的响应同形），**不回订阅的伪装页**：否则探测者能分出这条路径存在。限流 429、分发没装配 503、DNS 报文不合法 400 例外。请求已被客户端取消（ctx 已取消且错误链含 `context.Canceled`）时，这条路径与订阅拉取的失败日志降为 Debug，响应不变；其余失败仍记 ERROR（`handler/subscribe.go`）。
- 只回答这份订阅自己线路对应的伪装域名（`ResolveDoH` 用 `deliverableNodes` 的 `Host` 经伪装域名表反查）：别的套餐的入口地址不会泄露，查别的名字回 NXDOMAIN；只有 A 记录（AAAA 与其它类型回空答案 NOERROR），TTL 600 秒（`dohTTL`，也是改入口 IP 后的生效时间；大于内置模板自动选择的 300 秒测速间隔，测速时解析结果总是热的）；每份凭据每小时默认 1800 次（`sub_doh`，配置 `subscription.doh_limit_per_hour` 可调，1–1000000；多人共用一份凭据时要调大，2026-11-04 七七云共用令牌一小时 1.3 万次被限流），IP 与网段另有 `sub_doh_ip`、`sub_doh_net`。DNS 报文处理是纯函数 `answerCover`（`service/doh_dns.go`，用 `golang.org/x/net/dns/dnsmessage`）。
- 伪装域名表进程内快照 30 秒（`coverCache`，刷新失败沿用旧快照，从没成功过才报错）；拉取时 `dohURLFor` 拼 DoH 地址：配了 `subscription.doh_base_url`（配置文件或 `PANDORA_SUBSCRIPTION_DOH_BASE_URL`，只收 `https://主机[:端口]`）就用它加 `/<前缀>/<令牌>/dns-query`，订阅文件里不出现面板与订阅域名；没配沿用订阅链接的域名（这时订阅域名的 nginx 要放行这条路径，`deploy/render-nginx.sh`）。专用 DoH 域名放在别的机器上时，那台机器的 nginx 只转发这一条路径回面板，并把客户端真实 IP 经 X-Forwarded-For 带回，面板这边的 nginx 对那台机器的地址 `set_real_ip_from`，限流才按真实客户端算。
- 拒绝缓存（2026-11-14，`service/doh_denied.go`）：订阅令牌通道上回不来的拒绝（令牌不存在，或凭据已吊销且过了宽限期，即 `authenticate` 返回的 `gone`）按 sha256(令牌) 进程内缓存 5 分钟（`dohDeniedTTL`，上限 2 万个键，第一次用到才建 LRU），期间同一令牌直接回 `ErrPullDenied`，不查库、不写拉取日志。账号停用、订阅过期或停用能恢复，不进缓存。只用在 DoH：订阅拉取与导入页照常每次认证（旧链接归因要走 `recordRevoked`）。起因：11-08 停用的共用令牌每小时被问几千次。守卫 `service/covers_pg_test.go` 的 `TestResolveDoHDeniedCache`（不写缓存会变红）。
- 测试：`service/covers_pg_test.go`（拉取写伪装域名与 DoH 地址、DoH 回答、认证失败、不泄露别的地址）、`service/doh_dns_test.go`、`handler/doh_test.go`（含「失败与路径不存在同形」）。端到端用 mihomo 真连测过（dns 段原样、DoH 路径与令牌、解析到桩地址）。
- 备用解析（2026-11-09，用户要求沿用七七云旧模板里的四路：当前域名、国内备案域名、德国明文 udp/tcp）：配置 `subscription.doh_backup_base_urls`（备用私有 DoH 的 https 前缀，转发到同一个面板，订阅令牌通用，每份订阅拼成 `<前缀>/<订阅前缀>/<令牌>/dns-query`，`dohBackupURLsFor`）与 `subscription.dns_backup_servers`（`udp://主机:端口`、`tcp://主机:端口`，不认令牌、只答伪装域名的 DNS，`dnsBackupsFor`），都空就和以前逐字节一致。Clash Meta 的伪装域名解析列表是 主 DoH → 备用 DoH → 明文 DNS（mihomo 并发问、先答先用），Stash 的 `proxy-server-nameserver` 只带主 DoH 与备用 DoH（文档只写了 DoH），sing-box 与 Loon 仍只用主 DoH。明文备用没有认证，谁拿到订阅都能问到伪装域名对应的入口 IP，这是旧模板就有的取舍；它的答案要和伪装域名表手动对齐。校验在 `config/validate.go`（`validDNSBackup`）。守卫：`render/clash_cover_test.go` 的 `TestCoverBackupNameservers`、`service/doh_backup_test.go`、`config/dns_backup_test.go`。
- **站点级 DoH 密钥**（2026-11-11，用户定「绑定机场而不是和用户扯关系」「借出去」）：订阅令牌的 DoH 只答该订阅可下发线路的伪装域名，新增线路（如单独做成节点的入口机）不在套餐的权限组里就解析不到，且凭据被吊销或过期整条就断；密钥通道不看订阅、套餐、权限组。
  - 令牌 `pdk-` + `base64.RawURLEncoding(32 随机字节)`，只存 sha256（表 `subscription_doh_keys`，迁移 00137：标签 1–40 字且唯一、`key_hash` 唯一、`key_hint` 末 4 位、`limit_per_hour` 1–1000000 缺省 20000、状态 active/revoked 与 `revoked_at` 互相约束、`last_used_at`），明文只在创建响应里出现一次。链接形状与订阅 DoH 相同（`<DoH 对外地址>/<订阅前缀>/<密钥>/dns-query`，备用前缀也拼一份），所以前缀仍要对（`matchPrefix`），路由、限流（`sub_doh_ip`、`sub_doh_net`）、防御中心、伪装 404 都沿用。
  - `ResolveDoH` 按 `strings.HasPrefix(token, "pdk-")` 分流到 `resolveKeyDoH`（`service/doh_keys.go`）：前缀不对、密钥不存在、已吊销一律 `ErrPullDenied`（伪装 404）；答案取伪装域名表**全表**（A 与 AAAA，`answerCover`），每把密钥各自 `sub_doh_key` 限额（按密钥 id，超限 429）；`last_used_at` 至多每 5 分钟写一次，写失败不影响回答。订阅令牌通道不动。
  - 管理（后台订阅下发页「DoH 密钥」卡）：`GET /v1/doh-keys`、`POST /v1/doh-keys`（201，带一次性 `token`、`url`、`backups`；没配 `doh_base_url` 时 `url` 为空串）、`PATCH /v1/doh-keys/:id`（只改备注与上限，标签不改，已吊销 409）、`POST /v1/doh-keys/:id/revoke`（204，立即生效，重复吊销不报错）。路由只挂 `k.RequireAuth`，不挂幂等（重名由库唯一约束回 409，改限额与吊销同值重发结果一样），没有权限码。审计 `subscription.doh_key_created|updated|revoked`，资源类型 `subscription_doh_key`。
  - 取舍：密钥只能问伪装域名（入口地址本来就写在每份订阅里），拿不到订阅内容与节点名单；借给别人的密钥用标签区分、各自限额，泄露就吊销那一把。
  - 测试：`service/doh_keys_pg_test.go`（`TestDoHKeyLifecycleAndAnswers`：全表 A 与 AAAA、错前缀与错密钥、订阅通道不受影响、改限额与备注、吊销后即 404；`TestDoHKeyDuplicateLabel`；`TestDoHKeyAdminOnly`）。

## 订阅导入页（浏览器打开订阅链接，2026-11-03）
- `GET /:prefix/:token` 在没带 `target`/`flag`/`type` 且是浏览器导航（`Sec-Fetch-Dest: document` + `navigate`，或 `Accept` 含 text/html 且 UA 以 Mozilla/ 开头）、UA 认不出是订阅客户端（`render.UAFamily == "other"`）时，回导入页而不是配置文件（`handler/subscribe.go` 的 `importPage`、判断 `handler/import_page.go` 的 `wantsImportPage`）。订阅客户端、curl、带 `?target=` 的请求照旧拿配置文件。先过 guard 与限流，所以防御中心照样管得到它。
- 认证走同一套 `authenticate`，失败一律伪装 404；**不渲染节点、不占凭据拉取限流额度、不写拉取日志**（混进去会让在线设备、来源数、溯源失真）。过期可救回的也给页面，显示「已到期」与续费入口。内容：站点名、套餐、已用/总量、到期日（站点时区）、按设备（自动判，可切）列 App 的一键导入深链（写法与门户 `clients.ts` 一致，改一边同步另一边）、复制链接。订阅链接用 `subscribeURLFor`（与门户复制到的同域名口径）。
- 页面单文件：样式与脚本内联，页内 `<meta>` CSP 按每请求随机 nonce 放行（`default-src 'none'`，`connect-src 'self'` 给上报用，**禁内联 style 属性**，进度条宽度由脚本经 CSSOM 设）；节点内容与名字经 `html/template` 转义，脚本用 `textContent` 建节点。`Cache-Control: no-store`、`Referrer-Policy: no-referrer`。
- 统计（`service/import_stats.go`）：Redis 按天哈希 `sub:import:<站点时区日期>`，字段 `view:<设备>`、`copy`、`open:<app>`，TTL 40 天；`UseImportStats(redis)` 可选端口（不进 MissingPorts，不接就不统计）。打开次数在服务端记；点击由页面 `sendBeacon` 报 `POST /:prefix/:token/e`（正文 `copy` 或 `open:<app>`，只核前缀与令牌长度，不查库，事件名白名单，按 IP 每分钟 30 次，任何情况回 204）。后台读 `GET /v1/subscription-import-stats?days=1..30`（`handler/import_stats.go`）。**订阅域名的 nginx 要放行这条 POST**（`render-nginx.sh` 的 `/e$` location，只放 POST、正文 128 字节）。

## 订阅水印（2026-11-03）
- `render/watermark.go`：Clash 系、Stash、Surge、Surfboard 在第一行之后加一行 `# pdwm-…` 注释（Surge 托管头必须留第一行），sing-box 在 outbounds 里加一个没人引用的 direct、标记当 tag；URI 列表、Loon、Quantumult X、SIP008 不加（要加只能塞假节点，用户看得到）。标记按凭据 id 固定，换链接后变。
- `service/watermark.go`：`UseWatermark`（可选端口，不进 MissingPorts）、`applyWatermark` 在 `Pull` 渲染之后、记日志之前；`MarkOwners(ctx, text)` 提取文本里的标记并查回凭据（含已吊销的，`Revoked`）。

## 旧版订阅地址兼容（V-77，2026-11-04，迁入 Xboard 用户用）
- `GET /api/v1/client/subscribe?token=<令牌>`（`handler/legacy.go`，挂在订阅根路由上）：Xboard 的旧订阅链接。迁入的凭据保留原令牌，入口只补上配置的路径前缀（`Service.PathPrefix`）与 `token` 路由参数，之后与 `/:prefix/:token` 完全同一条链（防御中心、限流、拉取、伪装 404）；没有 token 或超过 128 字符回伪装 404。`flag`、`target`、`type` 查询参数照旧当客户端类型。`domainrole.Classify` 把这条路径归为订阅类（订阅域名与官网域名分开时只在订阅域名上有）。用户原来的订阅网关把请求转发到面板的回环地址即可；`render-nginx.sh` 生成的订阅域名块还没放行这条路径（线上面板走共享 nginx 与回环转发，不经它），要用时同批补。迁移结束后连同兼容代码一起删除。
- 迁入订阅的写入（`ImportSubscription`、`Provision.importToken`、`ErrNeedExpiry`）与 `pandora import-xboard`、identity 的 `ImportUser` 在 2026-11-13 删除（批 4.9，用户确认迁入不再重跑）；`issueCredential` 只随机签发。存量迁入订阅照旧：沿用了旧令牌、价格快照 0 元、开通事件 payload 带 `import`（order 换套餐按月价估值靠 `ImportedPeriodsBySubscriptions` 认它）。上面的旧订阅地址兼容这次没删。

## 旧链接仍被拉取的归因（V-80，2026-11-05，迁移 00100）
- 拉取日志 `result` 新增 `revoked`：凭据已吊销、过了宽限期的旧链接仍被拉取。`authenticate` 里 `found` 且凭据状态是 `revoked` 的拒绝，调 `recordRevoked`（带凭据与订阅落一行 `revoked`），其余拒绝（前缀不对、令牌不存在、订阅已停用等）仍是匿名 `not_found`。对外响应不变（伪装 404）；`subscription_fetch_log_cred_shape` 不用改（revoked 不是 not_found，必须带凭据与订阅）。
- 采样：每个（凭据，来源）每小时 1 行、全局每小时 ≤500 行（`revoked` 采样器，`revokedSampleWindow` / `revokedSamplesPerWindow`），旧链接被扫描器刷不满日志；窗口内丢的条数只记 Warn。
- 读口不用改：按 `result = 'ok'` 的统计不含它，`result <> 'ok'` 的失败统计与按凭据的明细会带上它（后台访问明细把 `revoked` 显示为「旧链接仍被拉取」）；只看用户画像/拉取记录就能认出「这个人重置过链接，旧链接还在被谁拉」。不给用户本人看。
- 回滚：Down 以 NOT VALID 加回旧 CHECK（已写入的 revoked 行改不掉），回滚代码前别回滚迁移。
- 订阅 `filter` 参数与 Xboard 同口径（2026-11-05）：关键字（`|`、`,`、`｜` 分隔，≤20 字，小写化）命中节点名子串，或等于节点的某个标签（整串相等，按小写比；`render.Node.Tags` 由 node 的 `DeliveryNodeRow.Tags` 带出，只用于过滤，不写进任何订阅格式；`render/request.go` 的 `nodeMatches`）。标签仍只在后台编辑，订阅与门户不显示（用户 10-14 定的口径没变）。守卫：`render/request_test.go` 的 `TestFilterNodesMatchesNameOrTag`。
- 管理员自己的订阅链接（2026-11-05，用户：「管理员直接在后台显示订阅链接」）：`RegisterAdmin` 多挂一条 `GET /v1/me/subscription-links`（与门户同一个 handler，按登录主体取本人名下的订阅，不写查看审计）；后台账号菜单「我的订阅」（`admin/MySubscriptionDialog.tsx`，不缓存）显示并复制；账号名下没有订阅时提示去「用户」里开通一份。管理员订阅拿全部在线节点（含只给管理员用的权限组 boos）。
- 后台复制别人的订阅链接 `POST /v1/subscriptions/:id/reveal`（2026-11-08，用户定）：不要求重新认证（后台已无此机制），原因选填（≤200 字，没填审计记「后台复制订阅链接」），审计 `link_revealed_by_admin` 照写（链接本身不进审计）；换链接 `rotate` 的原因 11-10 起也选填（≤200 字）。
