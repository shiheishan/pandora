---
paths:
  - "panel/frontend/dev/mock/portal/**"
  - "panel/frontend/tests/mock-portal*"
---

# 假后端：门户

- 门户场景（`portal/scenario.ts` 的 `SCENARIOS`，`POST /v1/__mock/portal-scenario` 一切换就重建全部状态）：
  - 基础六个：`default` / `empty` / `multi` / `legacy` / `error` / `slow`（说明在 `fixtures.ts` 文件头）
  - `proto-*`（`portal/proto.ts`、名单在 `portal/scenario.ts` 的 `PROTO_SCENARIOS`）：购买流程原型的场景，给首次点击测试用，数据照原型 SCENARIOS、套餐换成原型的三档目录，「今天」换成相对天数
    - `proto-s1`…`proto-s8`（含 `s5a` / `s5b`、`s7b` / `s7c`）照原型；`proto-s7d` 是余额 ¥0.20 加优惠码 `LUCKY99`，续费应付低于最低额下不了单
    - `proto-s9`（10-21）：标准版那份锁定旧用量（`SubFixture.oldUsage` 50G / 2 台，目录 100G / 3 台），卡上写「下期起每期 100G，3 台设备同时用」；另一份是注册试用（`trial`）的基础版。`next_usage` 照 Go `nextUsageOf` 由 `oldUsage` 与目录现算；续费恢复、叠加、换套餐清掉 `oldUsage`（`billing.ts`）
    - 每个场景的起始页在 `proto.ts` 的 `PROTO_START`，加场景要同时登记 `PROTO_SCENARIOS` 与 `PROTO_START`
  - 测试用的两个接口（都只在假后端里，不进 Go）：
    - `GET /v1/__mock/proto?s=<proto-场景>&to=<门户地址>`：匿名可调，切到该场景（重建状态）后 302 跳到 `/#<to>`，不带 `to` 跳场景的起始页；`to` 只收 `/` 开头的门户地址。登录态在浏览器里，切场景不登出，测试员每个任务开一次这个地址就从头来
    - `POST /v1/__mock/expire-orders`：要登录，把本人所有待支付单的付款期限拨到一分钟前（不关单），走「超过付款期限」的两条 409：发起支付回 `order_lapsed`，同款再买回 `order_pending` 带 `fields.lapsed`
    - `POST /v1/__mock/purchase-limits` `{max_subscriptions}`：要登录，设本人的每人份数上限（`PortalState.maxSubscriptions`，缺席或 0 = 不限，缺省不限；切场景复原）；测试里也可直接改 `portalState(userId).maxSubscriptions`
  - 付款方式各带 `min_amount`（`catalog.ts` 的 `PAY_METHODS`：易支付两种与 QQ 钱包 ¥1、BTCPay ¥20）；`MIN_PAYMENT` 是其中最小的（Go `MinAcceptingAmount` 取最小，不是最大），报价的 `min_payment` 与建单按它判；发起支付按所选方式自己的 `min_amount` 判，低于回 409 `below_method_minimum`（原话同 Go）。`proto-s3` 里 ¥15 的基础版选 BTCPay 就能走到这条
  - 每人份数上限照 Go `subscriptionCap` 计数（手里的份：生效的加过期但还能续费的，再加全部待付新购单），`quote.ts` 的 `subscriptionCapRefusal` 一份给三处用：落点新开那项带 `disabled_reason`，报价 `action: 'new'` 与新购建单回 409 `subscription_limit_reached`
  - 后端会原样显示给门户用户的错误原话（同款再买、续费窗口关了、过期换链接等），假后端里的副本跟 Go 逐字同步
  - 发起支付：渠道是 `btcpay` 且这张单还没有它的意图时，第一次 `POST /v1/orders/{id}/pay` 回 409 `payment_in_progress`（模拟真后端 30 秒建单窗口），紧接着再发就建好（`checkout.ts` 的 `creatingByState`，按 PortalState 挂在 WeakMap 上）
  - 新增响应字段时照 Go 有没有 omitempty，决定 `legacy` 场景里它是否缺席
  - 页面读接口要先过 `gate`，`error` / `slow` 场景才对它生效；外框读的余额、佣金也算在内
  - 按用户挂的模块状态放在 `WeakMap<PortalState, …>` 里，才能随切换场景一起重建
- 门户的注册与发信配置在 `portal/signup.ts`（`site-config`、`signup-config`、注册 / 找回 / 邮件登录第 1 步、`GET v1/me/invite` 的 `single_use` 都按它回）：
  - 缺省同 Go：开放注册、不验证邮箱、邀请码永不失效、两个降级开关都没停用；演示环境另外当作已配好发信、开着邮件链接登录（Go 缺省关），好走找回与邮件登录
  - 后台假后端是另一个进程，后台里改注册方式、降级开关、注册设置传不到门户（三项分在 `admin/system.ts`、`admin/security.ts`、`admin/signup-settings.ts`，`node_modules` 又是各 worktree 共用的链接，不做文件共享）；测试与演示用只在假后端里的 `POST /__mock/portal-signup`（匿名，只改给出的键，`reset: true` 先复原，多余键或类型错 422 什么都不改），切门户场景时复原
  - 演示里唯一有效的邀请码是 `PANDORA`（开放注册时选填、填了要有效，同 Go `resolveInviteAtStart`）；要验证邮箱时 `dev_code` 固定 123456

> 从 `frontend-mock.md` 拆出，按路径单独加载，文字未改。
