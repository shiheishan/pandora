---
paths:
  - "panel/frontend/dev/**"
  - "panel/frontend/tests/mock-*.ts"
  - "panel/frontend/tests/seed-emails.test.ts"
---

# 面板前端：开发期假后端（dev/）

> 按路径拆出的小节（碰到对应源码才加载；改这些假后端前先读对应文件）：
> - 安全与运维、溯源、风控 → `frontend-mock-security.md`（`dev/mock/admin/security*`、`guard*`）
> - 用户列表筛选、批量运营、邀请与佣金、旧站订单 → `frontend-mock-users.md`（`dev/mock/admin/users*`、`billing*`）
> - 节点、服务器、协议 schema、伪装域名 → `frontend-mock-nodes.md`（`dev/mock/admin/nodes*`、`node-*`、`dash.ts`）
> - 门户场景、付款、注册 → `frontend-mock-portal.md`（`dev/mock/portal/**`）

- 假后端只在 `vite serve` 时挂上，永不进产物（守卫：`tests/theme-boot.test.ts` 的 "mounts the dev mock API only while serving…"）
  - 设了 `PANDORA_API` 时 `/v1` 改为代理到真实网关，假后端不挂
- 假后端的价值在于「页面在它上面走通 = 按契约走通」
  - 形状、错误码、`fields` 键名、中文文案都照 `panel/internal/module/*/handler` 的 Go 处理器与 DTO 写
  - 只有 Go 带 omitempty 的字段才可以缺席
  - 不要为了让页面好写而偏离 Go
- 后台不分权限，所有 admin 路由只要登录；要幂等的写接口调用 `types.ts` 的 `idempotent(scope, run)`，scope 照 Go 路由上的幂等 scope 写（后台不再有重新认证，假后端也没有 `requireReauth`）
  - 守卫测试：`tests/mock-api.test.ts` 的 "rejects a write without an idempotency key"、"replays a write with the same idempotency key"
- `idempotent` 与 Go 中间件一致：只重放 2xx，非 2xx 的同键同请求会重新执行。所以 `run` 里先校验，回 4xx 之前不要改任何状态
- 上传类接口读原始请求体用 `ctx.bytes()`（与 `body()` 读同一份）；图片等二进制响应把字节放进 `MockRaw.text`（可以是 `Uint8Array`）。工单图片的公共部分在 `dev/mock/ticket-images.ts`（multipart 取 file、读 PNG / JPEG 尺寸、现画演示 PNG、附件表），门户与后台两个进程各一份内存，门户上传的图后台看不到；守卫 `tests/mock-ticket-images.test.ts`。
- 带 raw 的结果（CSV 等）重放时只回 `Content-Type` 与 `Cache-Control`，与后端一致；只在首次响应里带的头放进 `MockRaw.headers`
- 请求体照 Go 的 `DisallowUnknownFields` 拒绝多余字段，各模块已有现成的 `unknownField` / `readStrict` 辅助，前端字段拼错时能在这里暴露
- 后台的 `admin.writes` 只读门挂在整棵 `/v1` 上、先于认证。豁免表 `ADMIN_WRITE_ALLOWLIST`（`dev/mock-api.ts`）与 Go `panel/internal/module/settings/handler/middleware.go` 的 `adminWriteAllowlist` 逐条相同，守卫是同目录的 `TestAdminWriteAllowlistMatchesMock`
- 路由按 `ADMIN_MODULES` / `PORTAL_MODULES` 的登记顺序、模块内按键的顺序匹配，先匹配先得（`types.ts` 的 `findRoute`）。字面段路由要排在同形的 `:param` 路由之前，例如 `admin/tickets.ts` 的 `POST /v1/tickets/escalate` 在 `:id` 之前
- 跨模块的数据只有一份，各有属主：
  - 属主：用户与订阅归 `admin/users.ts`（`userStore`），订单归 `admin/billing-store.ts`，权限组与出站归 `admin/nodes-infra.ts`
  - 被依赖的一方要反过来取数时，经 `setOrderSource` / `setPoolSource` / `setDanglingSource` / `setProfileSource`（用户画像由 `admin/security.ts` 登记）登记，不要反向 import（会成环），也不要复制种子
  - 页面上「同口径」的数字靠这份共享数据成立：仪表盘的超时未支付 = 订单页待支付筛选（`stalePendingCount`），按池在线数 = 权限组列表（`activeNodesInPool`）
  - 套餐绑池的 `deliverable_nodes` 用 `admin/nodes.ts` 的 `deliverableNodesInPool`，与节点列表「是否下发」共用同一个 `deliverable` 判定（`deliveryOf` 照 Go 的 `DeliveryState` 再 `Refine`）；改其一要两处一起对照 Go 的 `subscription.DeliverableNodeSQL`
- 彻底删除的假后端在 `admin/users-edit.ts`（`GET /v1/users/:id/purge-preview`、`POST /v1/users/:id/purge`）：条数按订阅数粗算，键与 Go 的 `user_purge_counts` 一一对应；提交只校验原因选填 ≤500 字（11-10 起不再要 `confirm_email`），用户变成已注销空壳、订阅清空。后台用户、订阅、订单的各写接口原因都按 Go 改成选填：`users.ts` 的 `optionalReasonOk`、`users-edit.ts` / `users-sub-edit.ts` / `users-ops.ts` 只拦 >500 字（换链接、终止 >200），文案「原因最多 500 个字」；订单取消空原因存 `admin_cancelled`。种子里第 5 位带 `purged_before`。防御与名单的假后端（`admin/guard.ts` 的 `reasonProblem`、`guard-behavior.ts` 的案件停用、`defense.ts` / `defense-rules.ts` / `defense-exempt.ts` 的 `note`）11-10 第五批同样改成只拦超长（200 字；案件 2000 字），空串放行，守卫 `tests/mock-admin-defense*.test.ts`。
- 后台「调整」表单的假后端（`admin/users-adjust.ts` 的 `adjustRoutes`，由 users.ts 展开）：换套餐、每期流量、到期、限速、设备数交给 `users-sub-edit.ts` 的 `subEditSteps`（4.7 起不再注册为路由，同 Go），备注与一次性总量借现有路由（`/note`、`/quota`），校验与文案只写一份，已用流量就地写 `traffic_used`；先 `structuredClone` 属主，任一项失败整个还原（模拟事务），字段错误收成表单键（同 Go `asAdjustField`），成功回 `{applied}`。守卫 `tests/mock-admin-sub-edit.test.ts`（含五条旧路径回 404）。
- 种子都是确定性的（固定 id、按日期生成），`tests/mock-*.test.ts` 直接用种子里的 id 与数值，改种子要同步改测试
- 种子只造库里真有的状态与字段（迁移里的 CHECK）：订阅 active / expired，订单 5 态（不做退款，没有退款态与 refunded_amount），意图 requires_action / succeeded / cancelled / expired，收款只有 succeeded，节点服务状态没有 draining；Go 已删的键不吐。种子里的域名一律用保留域（`example.test`、`example.com`），IP 用文档段
  - 邮箱（含打码的 `k***@…`）只用 RFC 2606 / 6761 保留域：`example.com` / `.net` / `.org` 及其子域、`.example`、`.test`、`.invalid`、`.localhost`；dev/ 与 tests/ 下（含 `dev/prototype` 样稿）以及 src/ 下的单测（`*.test.ts(x)`）一律适用，守卫 `tests/seed-emails.test.ts`（白名单 `RESERVED`；例外表 `EXCEPTIONS` 只有样稿里「禁止 Gmail 别名」的说明示例）。注册邮箱后缀白名单（`signup-settings.ts` 的 `email_suffixes`）是照 Go `defaultSignupEmailSuffixes` 的产品缺省，不是邮箱，不在此列
- `dev:admin` 与 `dev:portal` 是两个 vite 进程，生效主题经 `appearance-share.ts` 写到 `node_modules/.cache/pandora-mock/appearance.json` 互通；后台「客户端下载」的列表同理写到同目录的 `downloads.json`（`shareDownloads` / `readSharedDownloads`，缺省列表 `DEFAULT_DOWNLOADS` 两边共用），门户假后端 `portal/downloads.ts` 的匿名接口 `GET v1/client-downloads` 读它。测试文件并行时共享文件会被别的文件改写，门户侧用例只断言形状
- 内容与外观（`admin/content.ts`、`portal/help.ts`）照 Go：插槽目录 `SLOT_CATALOG` 与 `SlotCatalog` 逐字一致（5 个）；branding 只收标语；知识库没有语言、平台、客户端版本与反馈（10-21 删）。种子主题的深色品牌色系用 `src/styles/brand-palette.ts` 的 `darkBrandTokens` 推，不手写
- 外框顶栏读的余额、订阅、佣金、未读数按契约归各页面，所以住在对应页面的模块文件里（`wallet` / `subs` / `referral` / `messages`）；页面扩充这些接口时外框直接沿用
- SSE（`dev/mock-api.ts` 的 `stream`）：后台每 15 秒推一条表变更，载荷照 Go 的 `{ table, op, id }`，由 `dev/mock/admin/events.ts` 的 `pickAdminEvent` 从订单、工单、节点、订阅、套餐的种子里挑真有的行（只发 INSERT / UPDATE）。UPDATE 任挑；INSERT 只挑看起来刚建的行：最新的待支付单、最新生效的订阅、草稿套餐、没人接手（open）的工单（`tickets.ts` 的 `freshTicketIds`），各按时间取前 3。节点模块只导出 id、看不出新旧，只发 UPDATE。后台点事件能打开那一条；弹层按表 + id 调订单、工单、节点（`GET /v1/nodes?id=`）、服务器、套餐的单条读接口显示可读内容，这几个接口的形状照 Go 写。守卫 `tests/mock-admin-events.test.ts`
- 状态都在内存里，vite 重启即复原
  - refresh 照 Go 记每条会话的当前、上一枚 cookie、更早各代（`retired`）与轮换时间（`RefreshFamily`）：上一枚 30 秒宽限内还能换 access，并把当前那一枚原样再发一遍（不改状态）；超过宽限再用上一枚、或用更早的一代判为重放、删整条；对不上或被拒的 401 清 cookie（没带 cookie 的 401 不清）。`POST /__mock/expire-refresh-grace` 把所有会话的轮换时间拨到宽限之外，用来测重放（守卫 `tests/mock-api.test.ts` 的 refresh cookie 那组）
  - 演示账号见 `dev/mock-api.ts` 的 `MOCK_ACCOUNTS`；另有门户停用账号 `MOCK_DISABLED_ACCOUNT`（`disabled@example.test`，不在用户表里）：口令对登录回 403「账号已停用」、口令错 401，与 Go 一致
- 登录页人机验证的假后端开关（`dev/mock-api.ts`）：`POST /__mock/captcha` 传 `{provider, site_key}` 打开、`{off:true}` 关闭；打开后 `portal` 的 `GET v1/signup-config`、`admin` 的 `GET v1/login-config`（后台登录前读，同 Go 的 `loginConfig`）回这份设置，口令登录没带 `captcha_token` 时先回 422 `fields.captcha`（在查账号之前，同 Go 的 `LoginWithCaptcha`）。演示环境不连服务商校验令牌；截图用 Cloudflare 公开的 Turnstile 测试 site key（`1x00000000000000000000AA` 恒通过、`2x00000000000000000000AB` 恒失败），部件的 iframe 在影子 DOM 里，用 `page.frames()` 判断而不是 `document.querySelector('iframe')`。
- 两步验证（2026-11-13 批 7，`dev/mock/two-factor.ts`）：RFC 6238 TOTP 自写（base32 + HMAC-SHA1，`totpAt(secret, step)` 测试也用它算码），前后各容一个时间片、同一时间片不能用第二次；恢复码 10 个、`xxxxx-xxxxx`；凭证 5 分钟、试满 5 次作废、不跨入口（状态按 userId 存在模块级 Map 里，测试里两个入口同一进程，靠 app 字段区分）。演示账号 `MOCK_TWO_FACTOR_ACCOUNT`（`totp@example.test`，两个入口各一份、种子已开启，密钥是公开的低熵示例值）；口令登录与邮件链接登录对开了 2FA 的账号回凭证，`POST /v1/auth/login/second-factor` 照 Go 的形状与文案；`/v1/me/two-factor*` 由 `meTwoFactor` 处理，两个入口共用；后台 `POST /v1/users/:id/two-factor/reset` 在 `admin/users-edit.ts`，种子第 1、3 位用户开着。守卫 `tests/mock-two-factor.test.ts`。
- 错误信封的 `request_id` 与 Go 同形：完整 UUID（`mock-api.ts` 的 `fail`、`portal/billing.ts` 的 `BillingError`；原来只给 8 位，排障编号认不出）。
- 实时事件流开关（2026-11-13 批 8.2，只在假后端）：`POST /__mock/events {mode}`，`up` 正常；`down` 掐断已开的流、之后 `/v1/events` 回 503（前端一直重连，满 15 秒出「连接中断」提示）；`stop` 掐断并回 403（前端停下，立刻出「已停止」）。守卫 `tests/mock-events.test.ts`。
