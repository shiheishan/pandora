---
paths:
  - "panel/frontend/src/core/**"
  - "panel/frontend/src/shell/**"
  - "panel/frontend/src/admin/**"
  - "panel/frontend/src/portal/**"
---

# 面板前端：core 与 shell 底座

- 依赖方向是 core → ui → shell → admin / portal，不许反向
  - core 不 import 组件
  - ui 里依赖 core 的只有 `QueryView`（`core/api` 的 `isApiError`、`core/error-ref` 的 `errorRef`）与工单图片的 `ImageDrafts.tsx`（`isApiError`、`core/authImage` 的 `blobToDataUrl`）
  - 没有守卫测试，靠约定维持
- core 不持有单例：`TokenStore`、`ApiClient`、`QueryClient` 由各入口经 `shell/runtime.tsx` 的 `createAppRuntime` 各建一份
  - 两个网关的令牌互不通用
- 访问令牌只在内存（`core/token.ts` 的 `TokenStore`，10-20 起）：两个入口同源（后台只是一个反代前缀），门户上任何一处 XSS（插槽、人机验证第三方脚本）都能读 localStorage，令牌不许写进任何存储
  - 守卫：`token.test.ts` 的 "never writes the token to storage"
  - refresh 值在 HttpOnly cookie（门户 `pandora_rt`、后台 `pandora_admin_rt`，Path=/v1/auth，SameSite=Strict），前端碰不到
  - localStorage 只存不含秘密的登录标志 `pandora-<app>-session` = `"1"`（`sessionHintKey`，按入口区分，守卫 "keeps admin and portal hints apart on the shared origin"）：`set` 时写、`clear` 时删；存储不可用时只记在内存。`core/theme-boot.js` 首帧前读它决定藏不藏门户首页，两边 `main.tsx` 读它决定要不要预取外框
- 跨标签页：`BroadcastChannel('pandora-<app>-auth')`，消息只有 `{type:'signed-in'}` / `{type:'signed-out'}`，绝不广播令牌；没有 BroadcastChannel 时退回监听登录标志键的 storage 事件
  - 广播集中在 TokenStore：`set` 从无到有广播 signed-in、`clear` 从有到无广播 signed-out；登录各页、改密、退出、401 掉线都不另写广播
  - 收到 signed-out：本页清令牌（走 runtime 清查询缓存的路径），不回广播；收到 signed-in 且本页没有令牌：本页自己调一次 refresh 换自己的 access
- 登录状态四种（`shell/session.ts` 的 `createSessionTracker`，`shell/runtime.tsx` 的 `useSession()`）：`unknown`（开机恢复中）/ `signed-in` / `signed-out` / `unavailable`
  - 开机：有登录标志才调一次 `api.refreshSession()`（单飞、`navigator.locks`）；没有标志直接 signed-out，不调 refresh（匿名访客不耗限速）。refresh 被拒（4xx）删标志、signed-out；429、5xx、断网是 `unavailable`：一句话 + 重试（`shell/SessionGate.tsx` 的 `SessionPending`），不当成未登录、不删标志
  - 首帧前早发（11-08 性能批）：有登录标志、地址不带快捷 / 邮件登录令牌时，`core/theme-boot.js` 在同一把锁（`pandora-<app>-refresh`）下先发 `POST v1/auth/refresh`（同 api.ts 的方法、头、`credentials`、`cache`），只把 `Promise<Response>` 挂在 `window.__pandoraBootRefresh`（不可枚举、不读响应体）；`core/boot-refresh.ts` 的 `takeBootRefresh` 取走一次，经 `createApiClient` 的 `bootRefresh` 交给 `refreshSessionCore`（拿到锁之后取），响应照原口径解析、写内存令牌，之后的 refresh 照常自己发；早发的请求卡住时 15 秒时限照样生效（`untilAborted`）。挂在 window 上的只是还没读的响应：同源脚本本来就能自己调 refresh，不比现状弱。守卫：`tests/theme-boot.test.ts` 的 "early refresh"、`api.test.ts` 的 "uses the refresh theme-boot.js already sent"
  - 后台首屏快照（11-21，`core/snapshot.ts` 随外框分包、`core/snapshot-clear.ts` 在主包）：查询在 `meta.persist: true` 时，成功结果隔 1 秒合并存进 localStorage 的 `pandora-admin-snap`（版本、取回时间、查询键与数据；整份 ≤200K 字符、超过一天丢弃）；冷启动该查询用 `...seedFor(键, schema)` 当 `initialData`（`initialDataUpdatedAt: 0`＝按「很旧」，挂载立刻静默重取，读出来必须过该查询自己的 schema，形状变了就丢）。**只给不含个人信息的汇总查询标 persist**（现在：待办 `tasks`、总览、收入、销售、系统状态、活跃趋势）；列表、详情、用户与订单数据不标。仅后台（门户不存）。令牌清空或会话被拒（`session` 变 signed-out）时 `clearSnapshot()` 整份删除并丢内存副本。守卫：`core/snapshot.test.ts`、`tests/xss-sinks.test.ts`
  - `unknown` 时两边入口画加载占位（与外框加载同一个空白占位），不闪登录页、不闪首页；门户「退出后停在空地址就跳登录页」只在 signed-in → signed-out 时触发，unknown → signed-out 不算
  - 门户地址带快捷 / 邮件登录令牌时 `createAppRuntime('portal', { restoreSession: false })`：不开机恢复旧会话，免得旧会话的 refresh 与这次登录赛跑、最后令牌与 cookie 不是同一个人
  - 守卫：`shell/session.test.ts`；浏览器用例 `tests/browser/portal-session.spec.ts`（S1：登录后刷新仍是登录态）
- 401 的处理只在 `api.ts` 一处：先单飞调 `v1/auth/refresh`（`navigator.locks` 跨标签页互斥；拿到锁先看本页令牌是否已被本页别的请求换掉——令牌只在内存，看不到别的标签页的），成功就重放原请求一次；refresh 被拒（429 以外的 4xx）才掉线，refresh 的 429/5xx/断网（`network_error`）原样抛出、不清令牌
  - 两个标签页先后拿同一枚 cookie 去 refresh、或轮换的响应没送到，由服务端 30 秒宽限兜住（上一代 cookie 30 秒内还能换 access，并拿回当前那一枚 cookie；超过 30 秒再用判为重放、吊销整条会话），假后端同口径
  - 一次 refresh（含排队等 `navigator.locks`）限时 15 秒（`refreshTimeoutMs`），超时按 `network_error` 抛：开机进「暂时连不上 + 重试」，不会因别的标签页卡住而一直空白
  - 跨标签页广播（BroadcastChannel）与登录标志只是提示：同源脚本能伪造广播、占锁，所以收到 signed-in 也要自己 refresh 拿令牌，不能据此认定已登录
  - 口令校验接口（`passwordCheck`）也先刷新再重放：重放仍 401 才是口令错，交给表单，不登出
  - 会 Set-Cookie 或凭 cookie 的接口带 `withCookies`（same-origin）：登录（后台、门户）、快捷登录、邮件链接登录、refresh、logout；其余请求 `credentials: 'omit'`。omit 模式下浏览器连响应里的 Set-Cookie 也丢掉，登录不带 cookie 等于 15 分钟后必掉线（10-20 修，守卫 `portal/login-cookies.test.ts`）；logout 同时 `auth: false`，只凭 cookie 吊销，access 过期也能登出
  - 守卫：`api.test.ts` 的 "access token refresh on 401"
- 幂等键约定（契约 1.5）只有 `core/intent.ts` 这一份，后台的 `admin/actions.ts` 与门户的 `screens/common/intent.ts` 都是原样转出
  - 一次用户意图一把键，按意图的 JSON 指纹决定：双击、断网或 5xx 后重试、人机验证重放都复用同一把键
  - 意图变了就换新键，因为同键换请求体后端回 409 `idempotency_key_reuse`；成功后调 `reset`
  - 后端只重放 2xx。所以 4xx 结束意图（`endsIntent`）；断网、5xx、回包解析失败都保留键
- 重试只在 `api.ts` 一处做，同一次调用里才能复用幂等键
  - 网络失败只重发 GET 和带键的请求
  - react-query 层 mutation 不重试，query 只对 5xx 补一次
  - 不要在页面或 query 层另加写请求的重试
- 后台不再要求重新认证（用户 2026-11-09 定）：没有 `reauth_required` 码、`requestReauth`、`client.reauth`、`ReauthDialog`，新代码不要加回
- 401 会清掉发请求时用的那枚令牌并登出。口令校验接口（后台改密、门户改密）必须传 `passwordCheck: true`，否则口令输错会把人踢回登录页
- 非 JSON 响应（CSV 导出等）走 `api.requestRaw`，不要裸 `fetch`，否则会丢掉 Bearer、幂等键和人机验证重放
  - 幂等重放的响应不带 `Content-Disposition`，文件名用 `core/download.ts` 的 `filenameFromDisposition` 回退
- 需要登录的图片（工单附件）经 `core/authImage.ts` 的 `fetchImageDataUrl`：`requestRaw` 带 Bearer 取回、核对 Content-Type 是图片，转成 data: URL 交给 `<img>`；入口页 CSP 只放 `img-src 'self' data:`，不用 `URL.createObjectURL`（blob: 不在 CSP 里），也不把令牌拼进 `src`。上传用 `api.post(path, schema, { body: formData })`：`api.ts` 对 FormData 原样发、不设 Content-Type（浏览器补 boundary）。
- SSE 只能经 `api.openStream` 用 fetch 流读，不能用 `EventSource`：认证只有 Bearer 头，`EventSource` 带不上
- 每个入口只开一条 SSE（后台在 `admin/Shell.tsx`，门户在三份外框共用的 `portal/shell-common.tsx` 的 `useShellData`，都用 `shell/realtime.ts` 的 `useRealtime`；它不在 `shell/runtime.tsx` 里，免得事件流解析进登录前的主包）
  - 页面要随事件刷新，就在查询的 `meta.topics` 里声明，由 `createRealtimeInvalidator` 失效，不另开连接
- `core/query.ts` 的 `REALTIME_TOPICS` 要与 Go 对齐：`panel/internal/pkg/realtime/realtime.go` 的 `Topic*` 常量（含 `ticket.updated`、`switches.changed`）。Go 新增 topic 时这里同步加，守卫是 `realtime` 包的 `TestRealtimeTopicsMatchFrontend`
- 令牌清空（退出、任一请求 401、其它标签页广播退出）时，`createAppRuntime` 会清空查询缓存，下一个登录的人看不到上一个人的数据。不要绕开 runtime 自建 `QueryClient`
- XSS 注入面清点（2026-10-31，用户真实遇到：工单主题/正文塞 `<img onerror>` 读 `localStorage` 与 `document.cookie` 外带到 webhook.site）：守卫 `tests/xss-sinks.test.ts`。① 全站只许两处 `dangerouslySetInnerHTML`（`portal/AuthPage.tsx` 的登录插槽、`portal/screens/common/Blocks.tsx` 的通用插槽），内容都来自服务端 appearance 的 `SanitizeHTML`（白名单标签/属性、`on*` 与 `style` 一律丢弃、`javascript:`/`data:text/html`/`data:image/svg+xml` 丢弃、`target` 一律补 `rel="noopener noreferrer"`、深度 ≤20，读写各净化一次）；新增第三处会让测试失败，要么改用文本渲染，要么登记理由。② 不许出现 `innerHTML` / `outerHTML` / `insertAdjacentHTML` / `document.write` / `eval` / `new Function`，不许把服务端字符串拼进 `href` / `src` 模板。③ `localStorage` 只出现在 `core/token.ts`（标志值恒为 `"1"`）、`core/theme.ts`、`admin/idle.ts`（时间戳）、`portal/appearance.ts`、`portal/skin.ts`（用户端界面缓存，只存 `SKINS` 里的四个固定值）、`portal/screens/subs/probe.ts`、`ui/usePasswordReveal.ts`、`admin/screens/security/access-presets.ts`（访问日志的筛选预设：名字、分段、IP、账号片段，11-10 第 3 批）；令牌只在内存、`document.cookie` 前端不碰。工单主题与正文在后台（`tickets/Detail.tsx` 的 `.bb`，`white-space: pre-wrap`）与门户（`tickets/Thread.tsx`）都按文本渲染，mock 里有一张带真实载荷的工单（`dev/mock/admin/tickets.ts` 的 `XSS_PAYLOAD`）供真实渲染验证（`fe-env/shot-xss.cjs`：载荷以文字显示、页面里没有真的 `img[onerror]`、`document.cookie` 为空）。

## 边缘防护拦截（2026-11-01）
- 我们的接口一定带 `{"error":{code,message}}` 信封；**没有信封的 403 / 429**（HTML 或空正文）只可能来自面板前面的边缘层（Cloudflare 托管质询、WAF、nginx `limit_req`）。`core/api.ts` 的 `isEdgeInterception` 按这个判断把它们标成 `ApiError.intercepted`，并通过 `onIntercepted` 通知入口。
- `ApiError.intercepted` 为真时不要给「重试」按钮：重试只会再被拦一次。页面上用 `QueryView` 的拦截分支（「请求被安全验证拦截」），全局用 `shell/InterceptedDialog.tsx`（刷新页面 / 退出登录 / 稍后再说）。弹窗由两个入口在 `App.tsx` 各挂一次，状态在 `runtime.interception`。
- 没有信封且带 `cf-ray` 响应头的响应，`ApiError.edgeRay` 记下 Ray ID（取 `-` 前的十六进制段，格式不符一律当没有，不往界面塞任意文字）；拦截弹窗显示「排障编号」，让用户抄给管理员去 Cloudflare 安全事件里查是哪条规则拦的。**5xx 永远不算拦截**，哪怕带 `cf-ray` / `server: cloudflare`：Cloudflare 的 502 / 503 / 504 页多半是源站真挂了，提示「完成人机验证」会误导；这类只记 Ray ID，不弹拦截弹窗。
- 5xx 与带信封的 403 不算拦截：前者更像服务真挂了，后者是业务权限错误。改判定前先确认生产上真实的拦截页形状（响应头 `cf-mitigated` / `server: cloudflare` 比正文可靠）。

## 人机验证挑战（2026-11-03）
- 403 `captcha_required`（防御中心要求这个来源先过人机验证）在 `core/api.ts` 里这样处理：先调 `requestChallenge`（`createAppRuntime` 为两个入口都建好，`shell/challenge.ts` 的控制器，并发的请求共用一次弹框），通过就重放原请求一次，取消或第二次仍被要求就把原错误抛出。弹窗 `shell/ChallengeDialog.tsx`（两个入口的 `App.tsx` 各挂一次）取 `GET v1/guard/challenge` 渲染 `ui/Captcha` 的 `useCaptcha`，令牌交给 `POST v1/guard/challenge`（action `guard_challenge`，与后端同值），失败在框内显示并重置部件。CSP 已为所选服务商放行来源（`portal_csp.go` 按是否开了人机验证），前端不改。守卫：`core/api.test.ts` 的 captcha_required、`shell/challenge.test.ts`。

## 排障编号（2026-11-13 批 8.1）
- 错误信封的 `request_id` 解析进 `ApiError.requestId`；界面只露末尾 8 位（`core/error-ref.ts` 的 `errorRef`）：面板是 UUIDv7，前 8 位是毫秒时间戳的高位、一分钟内都一样，末尾才是随机段；也认 nginx 413 / 429 / 502 / 504 信封里的 `$request_id`（32 位十六进制，记在 pandora-access.log）。格式不对、边缘拦截、断网都不显示。维护者拿 8 位在日志里按结尾搜。
- 写失败的提示文字一律经 `failureText(error, 兜底)`：服务端的话，**5xx 时**再接「（排障编号 xxxxxxxx）」；4xx 是业务结论（余额不足、已被改过……）不加。后台经 `useFailure`（`classifyFailure`）统一，门户与少数直接 Toast 的地方各自调；新写「Toast 服务端原话」的地方照这个写，不再写 `isApiError(e) ? e.message : …`。读取失败（`ui/QueryView`）只要有编号就显示，不分 4xx / 5xx。守卫：`core/error-ref.test.ts`、`admin/admin.test.ts` 的 classifyFailure。
