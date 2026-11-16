---
paths:
  - "panel/frontend/src/admin/screens/users/UserDetail*"
  - "panel/frontend/src/admin/screens/users/UserSide*"
  - "panel/frontend/src/admin/screens/users/UserMore*"
  - "panel/frontend/src/admin/screens/users/UserEditDialogs*"
  - "panel/frontend/src/admin/screens/users/tabs.tsx"
  - "panel/frontend/src/admin/screens/users/dialogs.tsx"
  - "panel/frontend/src/admin/screens/users/detail*"
  - "panel/frontend/src/admin/screens/users/ProfileTab*"
  - "panel/frontend/src/admin/screens/users/ReferralTab*"
  - "panel/frontend/src/admin/screens/users/RiskTab*"
  - "panel/frontend/src/admin/screens/users/TimelineTab*"
  - "panel/frontend/src/admin/screens/users/TrafficTab*"
  - "panel/frontend/src/admin/screens/users/LegacyOrdersTab*"
  - "panel/frontend/src/admin/screens/users/*Dialog*"
  - "panel/frontend/src/admin/screens/users/BalanceEntries*"
  - "panel/frontend/src/admin/screens/users/adjust*"
  - "panel/frontend/src/admin/screens/users/Adjust*"
  - "panel/frontend/src/admin/screens/users/subEdit*"
  - "panel/frontend/src/admin/screens/users/overrides*"
  - "panel/frontend/src/admin/screens/users/purge*"
  - "panel/frontend/src/admin/screens/users/referral*"
  - "panel/frontend/src/admin/screens/users/timeline*"
  - "panel/frontend/src/admin/screens/users/traffic*"
  - "panel/frontend/src/admin/screens/users/userBanner*"
  - "panel/frontend/src/admin/screens/users/ledger*"
---

# 后台 · 用户：详情页
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 订阅与设备页签、调整、加时长、加流量、重置流量、写操作口径 → `screens-admin-users-detail-subs.md`（`users/tabs.tsx`、`AdjustDialog*`、`adjust*`、`subEdit*`、`overrides*`、`GrantTraffic*`）
> - 余额流水、调整余额、彻底删除、替用户关两步验证 → `screens-admin-users-detail-wallet.md`（`users/BalanceEntries*`、`ledger*`、`Purge*`、`purge*`、`UserEditDialogs*`）
> - 历史订单、操作记录、邀请与佣金、风控、流量页签 → `screens-admin-users-detail-records.md`（`users/LegacyOrdersTab*`、`TimelineTab*`、`ReferralTab*`、`RiskTab*`、`TrafficTab*`）

- 用户详情是整页（kit `DetailPage`，`users:list` 已在外框登记为详情路由），地址 `/users/list/<id>/<页签>`，资料不写进地址；有详情 id 时 `index.tsx` 只渲染详情不渲染列表。页头下面是**账号状态横幅**（2026-11-03，`userBanner.ts` + kit `StatusBanner`，四个页签都在）：已注销 / 账号已停用或封禁（按钮「启用账号」）/ 待验证 / 还没有套餐（按钮「分配订单」）/ 套餐已过期（「开一单」）/ 套餐 N 天后到期（7 天内，「续费这一份」）/ 本期流量已用 N%（≥90%）/ 账号正常（写套餐、到期、流量）；一次只说最要紧的一件，优先级就是这个顺序。页头：头像、邮箱、短 ID + 复制、账号状态圆点，管理员 / 封禁标签；右侧「续费这一份（一次性写「给这份开单」）/ 加流量 / 调整余额」——前两个作用在生效中、到期最晚的那份（`detail.ts` 的 `headerTarget`），没有就灰着写原因；「调整余额」切到「订单与余额」并展开 `BalanceForm`，再有「更多操作 ▾」菜单（与列表行菜单同一份 `rowActions`，见上；`UserMore.tsx` 的 `userMenuEntries`：修改邮箱 / 显示名与备注 / 修改邀请人 / 重置登录密码 ‖ 复制订阅链接 / 重置订阅链接 / 重置流量〔作用在当前订阅，没订阅灰着〕‖ 禁用或启用账号 / 注销账号〔红，管理员不给〕，对话框是原来那些，由 `UserDialogs` 按选中的挂载）。已注销时页头无操作。已注销的说明在顶部横幅里，后台备注是横幅下面的 Callout，四个页签下都在。右栏（`UserSide.tsx`，四个页签都显示）：邮箱（验证 + 修改）、Telegram（没设用户名时后端给空串，写「已绑定（无用户名）」，不写孤零零的「@」，报告 2.3-8）、最近登录（带近 7 天 IP 数）、用户组（调整 → `GroupPicker`）、余额（调整）、注册时间、邀请人（修改）、显示名与备注（修改）、登录密码（重置）、两步验证（「已开启」标签 +「关闭」，或「未开启」，2026-11-13 批 7）、身份。资料页签（`ProfileTab.tsx`）：统计、当前套餐卡（`planMetaLine`）、最近 3 单（「查看全部」切页签）、（账号处置区 2026-11-03 起删了：禁用 / 启用 / 注销挪到页头「更多操作」与顶部横幅）。

> 从 `screens-admin-users.md` 拆出，按路径单独加载，文字未改。
