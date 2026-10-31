# 面板待办清单

面板重构时的前后端接口契约（原在 `panel/docs/redesign/`）已删除，以后以代码为准。删除前（2026-10-06）逐条核对过契约里的全部「待补」标记、第 5 节待决与定案（D-x-n）、第 7 节既有缺陷；下面只列核对时仍未实现或只实现了一部分的条目。2026-10-13 换栈（P7）后按新代码复核：原第 1、2 条已修，原第 3、4 条随旧代码删除不再适用（新栈 node 模块没有「换池冻结」这一概念，`PATCH` 改池不另做冻结检查）。

「出处」指原契约的节号或条目，原文可在 git 历史里按契约路径查。

## 前端

1. **设备策略「接近上限」按邮箱找用户**
   - 要做：改为按 `user_id` 直接打开用户抽屉。
   - 现状：后端 `GET v1/devices` 每行已带 `user_id`（`panel/internal/module/node/handler/devices.go` 的 `UserID` 字段），但 `panel/frontend/src/admin/screens/users/DevicePolicy.tsx` 仍用 `find(row.email)` 搜索后再打开。
   - 出处：§8.2「其他发现」（后台-03 用户 · 设备策略）。

2. **续费下单遇 409「所选价格已下架」不切换到改价视图**
   - 要做：续费提交回 409 价格已下架时，重新拉取订阅，进入改价视图：只列当前有效价格，默认选同周期，订单预览显示「原价格已调整」。
   - 现状：下单页在 `panel/frontend/src/portal/screens/checkout/Confirm.tsx` 的提交逻辑里只对 `quote_changed` 重新拉报价，其他 409（包括 catalog 的 `ErrPriceArchived`「该价格已下架」，见 `panel/internal/module/catalog/service/service.go`）经 `refusalOf` 显示后端原话。
   - 出处：§4 门户-03「POST v1/me/subscriptions/{id}/renew」待补·前端。

## 安全

3. **密码登录没有内置人机验证（用户 2026-10-31 提出）**
   - 要做：登录（门户 `POST /v1/auth/login` 与后台 `POST /v1/auth/login`）在提交前完成一次内置验证码校验；沿用现有的一套设置（`signup.captcha_provider` 的 reCAPTCHA v2 / v3 / Turnstile，`identity` 的 `VerifyCaptcha`），新增动作 `login`（v3 时要求 token 里的 action 与它一致）；没开人机验证时直接通过。
   - 现状：注册（`register/start`）、找回密码（`password/reset/start`）、邮件登录（`auth/mail-link/start`）都带 `captcha_token` 并校验；**密码登录不带**——`auth/handler/dto.go` 的 `loginRequest` 只有 `email` / `password`，`auth/service` 的 `Login` 不碰验证码。前端 `portal/Captcha.tsx` 已有现成组件（`getToken(action)`），登录页与后台登录页都没挂。
   - 为什么不只靠限速：现在登录只有按 IP 的每分钟限速与失败次数锁定（`auth/service/login.go` 的 `RateLimited`「登录失败次数过多」），能挡单点爆破，挡不住分布式撞库（每个 IP 分散、每个账号只试少量）。验证码是这一层的补位。
   - 顺序：先在登录响应里保留原有错误语义（验证码失败要能区分出「验证码不对」与「密码不对」，不能把两者混成一句话），后台登录页（`admin/LoginPage.tsx`）与门户登录页（`portal/AuthPage.tsx`）都挂组件；后台登录失败文案不要泄露账号是否存在。
   - 风险：v2 / Turnstile 需要用户点一下，会给后台登录加一次交互；v3 无感但需要 site key 支持。开不开由后台设置决定，缺省仍是关（与注册同口径）。

4. **访问入口的 Cloudflare Turnstile 托管质询（用户 2026-10-31 提出，运维侧）**
   - 要做：在 Cloudflare 上给面板域名开 Turnstile 托管质询（Managed Challenge，用户截图里那张「安全验证 / 由 Cloudflare 提供安全保护」页），在请求到达面板之前拦掉自动化流量；后台登录、注册、订阅拉取等路径可以再单独加一条更严的规则。
   - 现状：面板自己不做这件事，也不应该做——这是边缘/WAF 层的职责，代码里没有对应配置。仓库里能做的只有文档与核对清单。
   - 注意：① 订阅拉取（给客户端的订阅路径）如果被质询，客户端会直接失败，必须加例外或只对交互路径开启；② 节点接入走 gRPC（`:9443`）不经过 CF，不受影响；③ 客户端真实 IP 这条**已经做好了**：`deploy/update-cloudflare-realip.sh` 写 `set_real_ip_from` + `real_ip_header CF-Connecting-IP`，`nginx-pandora.conf` 用 `include` 引它，不在 CF 后面时默认文件不含任何指令（不信任客户端自带的头），守卫是 `cloudflare-realip_mock_test.sh`。开 CF 后只要跑一次这个脚本并 reload 即可，按 IP 的限速与防御不会算到 CF 回源 IP 上。
   - 待做：写进 `panel/deploy/RUNBOOK.md`（新章节：开 Turnstile 托管质询的步骤、订阅路径的例外、`update-cloudflare-realip.sh` 的用法与验证）。
   - 已完成配套（2026-11-01）：面板与门户都识别「被边缘防护拦下的响应」（无错误信封的 403 / 429），弹出「请求被安全验证拦截」，给「刷新页面 / 退出登录 / 稍后再说」三条路；页面区域的读取失败也换成同一口径的提示，不再显示无意义的重试。

5. **「请求被安全验证拦截」弹窗的后续（2026-11-01 已做前端部分）**
   - 已做：`core/api.ts` 把**没有错误信封的 403 / 429**（Cloudflare 托管质询与 WAF、nginx `limit_req` 的 HTML 页，或空正文）标成 `ApiError.intercepted`；`shell/interception.ts` 把这个状态做成可订阅的仓库，`shell/InterceptedDialog.tsx` 由后台与门户两个入口挂上；`QueryView` 在拦截时改成「请求被安全验证拦截 / 请刷新页面完成人机验证后再继续」，不再给只会再被拦一次的重试按钮。假后端 `dev/mock-api.ts` 新增 `POST /__mock/edge-guard` 用来复现（登录与 refresh 放行，否则连演示账号都进不去）。
   - 还没做：① 质询通过后**自动重试被拦下的那次请求**（现在是「刷新页面」，刷新后用户要自己再点一次原来的操作）；如果要做，得在拦截时记住失败请求并用幂等键重放，DELETE / PUT 才有意义。② 502 / 503 / 504 没有归进拦截：那更可能是面板或后端真的挂了，提示「完成人机验证」会误导；如果生产上 CF 的 5xx 拦截页确实常见，需要单独区分（CF 的页面带 `cf-error-details` 或 `server: cloudflare`，可以按响应头认，比正文更可靠）。③ 弹窗里没有「为什么被拦」的诊断（Ray ID、请求路径），排障时要翻浏览器网络面板。
