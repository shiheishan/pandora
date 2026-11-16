---
paths:
  - "panel/internal/module/identity/service/captcha*"
  - "panel/internal/module/identity/service/signup_policy*"
  - "panel/internal/module/identity/service/registration*"
  - "panel/internal/module/identity/service/invite*"
  - "panel/internal/module/identity/service/referr*"
  - "panel/internal/module/identity/repo/invites*"
  - "panel/internal/module/identity/repo/registration*"
  - "panel/internal/module/identity/repo/referral*"
  - "panel/internal/module/identity/handler/invite*"
  - "panel/internal/module/identity/handler/public*"
  - "panel/internal/module/auth/service/login_captcha*"
---

# 身份（identity）：注册与登录设置、邀请

## 注册与登录设置（settings 的 signup 组，2026-10-14）
- 人机验证（reCAPTCHA v2 / v3、Turnstile）在注册第 1 步、找回密码第 1 步、邮件链接登录第 1 步、口令登录（门户与后台，`POST /v1/auth/login` 带 `captcha_token`）校验（`captcha.go`），没开时不查；第三方校验接口连不上回 422 `fields.captcha`，不放行。服务商回的 `hostname` 必须是 settings `SiteURLAliases` 里某个地址的主机名（当前主域名、改之前的那个、配置的 `public_base_url`：改域名期间旧域名上打开的页面也是本站；一个都取不到时按不可用处理）；v3 的 `action` 必须与入口一致（`register`、`password_reset`、`mail_login`、`login`，前端 `getToken` 传同一个值）。口令登录经 auth 的 `LoginWithCaptcha`（HTTP 入口只调它，不再直接调 `Login`）：先验人机验证、再查账号占失败名额，所以没过验证码的请求不占账号的失败计数（脚本不能不解验证码就把别人账号刷到暂停）、验证码错时对外只有 `captcha` 字段的 422、不暴露账号存不存在、不写登录失败审计；没装配 `UseLoginCaptcha` 时失败关闭。后台管理员被人机验证挡住时用 `pandora admin disable-captcha`（只清服务商，密钥保留，写审计）。注册第 1 步先做 IP 限额再调第三方（少打一次出站请求；代价是共用出口 IP 时不过人机验证的脚本也能耗光这个 IP 的注册额度，影响只限这个 IP）；找回与邮件链接第 1 步先过人机验证，再按邮箱限频（按邮箱的额度不能让没过人机验证的请求占用，否则换 IP 就能锁住别人的找回）。只看设置的拒绝排在这些之前：注册关闭、要验证邮箱而邮件暂停（注册第 1 步），没配 SMTP、邮件暂停（找回第 1 步）都在 IP 限额与人机验证之前直接回，不占额度、不打第三方（site-config 本就公开这些状态）。secret 只经 Sealer 封存，后台只回 `has_captcha_secret`。门户与后台入口页 CSP 的放行来源在 `panel/internal/app/portal_csp.go`。
- 邮箱规则在 `signup_policy.go`：后缀白名单开时域名必须在名单里；Gmail 别名限制只管 gmail.com / googlemail.com 的 `.` 与 `+`。注册第 1 步按 IP 限额（缺省开、10 次 / 1 分钟、可关），路由上的 `reg_start` 只留全局维度。
- 注册试用在 `CompleteRegistration` 的同一事务里调 `TrialGranter`，每人终身一次（`subscription_trials` 主键）；套餐不可用时 subscription 记日志跳过，不挡注册。
- `signup.invite_never_expire` 关时个人邀请码用一次就失效（`ConsumeInvite(id, singleUse)`）；后台发的码不受影响。

## 邀请（2026-10-14）
- 一人可同时持有多个 active 个人码，上限 `signup.invite_max_codes`（缺省 5）；`MyInvite` 懒生成第一个码前先锁用户行，`CreateInviteCode` 在锁内数 active 再插。
- 邀请访问量 `RecordInviteVisit`：同一 IP 对同一码 24 小时只计一次，Redis 键是 IP 与码的 HMAC，不存 IP 原文；任何失败都静默返回（访问量只是参考），路由限流不加 StrictMode。
- referrals 只追加：后台改邀请人写 `referral_changes`（只追加），「当前邀请人」一律读视图 `effective_referrals`（`Referrer`、`ReferralCount`、`Invitees` 都已改读它）。改邀请人先锁全局邀请图（`LockReferralGraph`），沿视图往上查 100 层防环，不能设成自己或自己的下线；只影响以后订单的计佣。

## 迁入的邀请码（V-79，2026-11-05）
- 旧站邀请码迁入时原样写进了 `invite_codes`（所有者、访问量、来源渠道 `xboard`；不限次数、不过期；写入方法 `ImportInvites` 随迁入工具在 2026-11-13 删除），老链接 `/?invite=旧码` 继续能用。旧码是 8 位大小写字母数字，含 0/1/I/L/O，所以 `RecordInviteVisit` 的字符检查放宽到字母数字（新生成的码仍用 31 字符表）。
- 迁入的码是个人码：设置「邀请码永不失效」关闭时，与别的个人码一样用一次即失效。

> 从 `module-identity.md` 拆出，按路径单独加载，文字未改。
