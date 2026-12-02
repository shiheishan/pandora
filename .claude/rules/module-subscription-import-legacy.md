---
paths:
  - "panel/internal/module/subscription/service/import*"
  - "panel/internal/module/subscription/service/watermark*"
  - "panel/internal/module/subscription/service/legacy*"
  - "panel/internal/module/subscription/render/watermark*"
  - "panel/internal/module/subscription/handler/legacy*"
  - "panel/internal/module/subscription/handler/import_*"
---

# 订阅导入页、水印与旧链接

## 订阅导入页（浏览器打开订阅链接，2026-11-03）
- `GET /:prefix/:token` 在没带 `target`/`flag`/`type` 且是浏览器导航（`Sec-Fetch-Dest: document` + `navigate`，或 `Accept` 含 text/html 且 UA 以 Mozilla/ 开头）、UA 认不出是订阅客户端（`render.UAFamily == "other"`）时，回导入页而不是配置文件（`handler/subscribe.go` 的 `importPage`、判断 `handler/import_page.go` 的 `wantsImportPage`）。订阅客户端、curl、带 `?target=` 的请求照旧拿配置文件。先过 guard 与限流，所以防御中心照样管得到它。
- 认证走同一套 `authenticate`，失败一律伪装 404；**不渲染节点、不占凭据拉取限流额度、不写拉取日志**（混进去会让在线设备、来源数、溯源失真）。过期可救回的也给页面，显示「已到期」与续费入口。内容：站点名、套餐、已用/总量、到期日（站点时区）、按设备（自动判，可切）列 App 的一键导入深链（写法与门户 `clients.ts` 一致，改一边同步另一边）、复制链接。订阅链接用 `subscribeURLFor`（与门户复制到的同域名口径）。
- 短链转换提示（2026-12-02，用户要「导入失败就用这个转换试试」）：订阅附加设置 `subscription.import_shortlink_url`（后台「订阅下发 › 订阅附加设置」输入框，`POST v1/settings/subscription` 的 `import_shortlink_url`；只收 `https://主机[/路径]`，不带账号、`?`、`#`，≤200 字，空为不显示，`settings/service/subscription_shortlink.go`）。填了以后导入页「复制链接」卡下多一句「一键导入失败…先复制，再打开短链转换」，链接 `target=_blank rel="noopener noreferrer"`（订阅链接里有令牌，不带来源）。网站本身不支持参数预填，所以只给入口。**分销导入页不显示**（不露站点口径）。真实网址只在后台填，不进仓库。
- 页面单文件：样式与脚本内联，页内 `<meta>` CSP 按每请求随机 nonce 放行（`default-src 'none'`，`connect-src 'self'` 给上报用，**禁内联 style 属性**，进度条宽度由脚本经 CSSOM 设）；节点内容与名字经 `html/template` 转义，脚本用 `textContent` 建节点。图标（2026-12-02）是页内 `<symbol>` 自绘线条 SVG，经 `<use href="#i-…">` 引用，不用第三方 App 标志、不引外部资源；App 头像是首字母色块（`.av.c0–c7`），守卫 `TestRenderImportPageIconsDefined`。`Cache-Control: no-store`、`Referrer-Policy: no-referrer`。
- 统计（`service/import_stats.go`）：Redis 按天哈希 `sub:import:<站点时区日期>`，字段 `view:<设备>`、`copy`、`open:<app>`，TTL 40 天；`UseImportStats(redis)` 可选端口（不进 MissingPorts，不接就不统计）。打开次数在服务端记；点击由页面 `sendBeacon` 报 `POST /:prefix/:token/e`（正文 `copy` 或 `open:<app>`，只核前缀与令牌长度，不查库，事件名白名单，按 IP 每分钟 30 次，任何情况回 204）。后台读 `GET /v1/subscription-import-stats?days=1..30`（`handler/import_stats.go`）。**订阅域名的 nginx 要放行这条 POST**（`render-nginx.sh` 的 `/e$` location，只放 POST、正文 128 字节）。

## 订阅水印（2026-11-03）
- `render/watermark.go`：Clash 系、Stash、Surge、Surfboard 在第一行之后加一行 `# pdwm-…` 注释（Surge 托管头必须留第一行），sing-box 在 outbounds 里加一个没人引用的 direct、标记当 tag；URI 列表、Loon、Quantumult X、SIP008 不加（要加只能塞假节点，用户看得到）。标记按凭据 id 固定，换链接后变。
- `service/watermark.go`：`UseWatermark`（可选端口，不进 MissingPorts）、`applyWatermark` 在 `Pull` 渲染之后、记日志之前；`MarkOwners(ctx, text)` 提取文本里的标记并查回凭据（含已吊销的，`Revoked`）。

## 旧版订阅地址兼容（V-77，2026-11-04，迁入 Xboard 用户用）
- `GET /api/v1/client/subscribe?token=<令牌>`（`handler/legacy.go`，挂在订阅根路由上）：Xboard 的旧订阅链接。迁入的凭据保留原令牌，入口只补上配置的路径前缀（`Service.PathPrefix`）与 `token` 路由参数，之后与 `/:prefix/:token` 完全同一条链（防御中心、限流、拉取、伪装 404）；没有 token 或超过 128 字符回伪装 404。`flag`、`target`、`type` 查询参数照旧当客户端类型。`domainrole.Classify` 把这条路径归为订阅类（订阅域名与官网域名分开时只在订阅域名上有）。用户原来的订阅网关把请求转发到面板的回环地址即可；`render-nginx.sh` 生成的订阅域名块还没放行这条路径（线上面板走共享 nginx 与回环转发，不经它），要用时同批补。迁移结束后连同兼容代码一起删除。
- 迁入订阅的写入（`ImportSubscription`、`Provision.importToken`、`ErrNeedExpiry`）与 `pandora import-xboard`、identity 的 `ImportUser` 在 2026-11-13 删除（批 4.9，用户确认迁入不再重跑）；`issueCredential` 只随机签发。存量迁入订阅照旧：沿用了旧令牌、价格快照 0 元、开通事件 payload 带 `import`（order 换套餐不再认它：迁入订阅没有剩余价值，见 `module-order-proration.md`）。上面的旧订阅地址兼容这次没删。

## 旧链接仍被拉取的归因（V-80，2026-11-05，迁移 00100）
- 拉取日志 `result` 新增 `revoked`：凭据已吊销、过了宽限期的旧链接仍被拉取。`authenticate` 里 `found` 且凭据状态是 `revoked` 的拒绝，调 `recordRevoked`（带凭据与订阅落一行 `revoked`），其余拒绝（前缀不对、令牌不存在、订阅已停用等）仍是匿名 `not_found`。对外响应不变（伪装 404）；`subscription_fetch_log_cred_shape` 不用改（revoked 不是 not_found，必须带凭据与订阅）。
- 采样：每个（凭据，来源）每小时 1 行、全局每小时 ≤500 行（`revoked` 采样器，`revokedSampleWindow` / `revokedSamplesPerWindow`），旧链接被扫描器刷不满日志；窗口内丢的条数只记 Warn。
- 读口不用改：按 `result = 'ok'` 的统计不含它，`result <> 'ok'` 的失败统计与按凭据的明细会带上它（后台访问明细把 `revoked` 显示为「旧链接仍被拉取」）；只看用户画像/拉取记录就能认出「这个人重置过链接，旧链接还在被谁拉」。不给用户本人看。
- 回滚：Down 以 NOT VALID 加回旧 CHECK（已写入的 revoked 行改不掉），回滚代码前别回滚迁移。
- 订阅 `filter` 参数与 Xboard 同口径（2026-11-05）：关键字（`|`、`,`、`｜` 分隔，≤20 字，小写化）命中节点名子串，或等于节点的某个标签（整串相等，按小写比；`render.Node.Tags` 由 node 的 `DeliveryNodeRow.Tags` 带出，只用于过滤，不写进任何订阅格式；`render/request.go` 的 `nodeMatches`）。标签仍只在后台编辑，订阅与门户不显示（用户 10-14 定的口径没变）。守卫：`render/request_test.go` 的 `TestFilterNodesMatchesNameOrTag`。
- 管理员自己的订阅链接（2026-11-05，用户：「管理员直接在后台显示订阅链接」）：`RegisterAdmin` 多挂一条 `GET /v1/me/subscription-links`（与门户同一个 handler，按登录主体取本人名下的订阅，不写查看审计）；后台账号菜单「我的订阅」（`admin/MySubscriptionDialog.tsx`，不缓存）显示并复制；账号名下没有订阅时提示去「用户」里开通一份。管理员订阅拿全部在线节点（含只给管理员用的权限组 boos）。
- 后台复制别人的订阅链接 `POST /v1/subscriptions/:id/reveal`（2026-11-08，用户定）：不要求重新认证（后台已无此机制），原因选填（≤200 字，没填审计记「后台复制订阅链接」），审计 `link_revealed_by_admin` 照写（链接本身不进审计）；换链接 `rotate` 的原因 11-10 起也选填（≤200 字）。

> 从 `module-subscription-doh.md` 拆出，按路径单独加载，文字未改。
