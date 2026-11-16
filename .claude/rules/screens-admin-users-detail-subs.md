---
paths:
  - "panel/frontend/src/admin/screens/users/tabs.tsx"
  - "panel/frontend/src/admin/screens/users/dialogs.tsx"
  - "panel/frontend/src/admin/screens/users/AdjustDialog*"
  - "panel/frontend/src/admin/screens/users/Adjust*"
  - "panel/frontend/src/admin/screens/users/adjust*"
  - "panel/frontend/src/admin/screens/users/subEdit*"
  - "panel/frontend/src/admin/screens/users/SubEdit*"
  - "panel/frontend/src/admin/screens/users/overrides*"
  - "panel/frontend/src/admin/screens/users/GrantTraffic*"
---

# 后台 · 用户详情：订阅与设备页签与订阅调整

- 加时长口径（与 `subscriptionExtendable` / `extendSubscriptionTx` 一致，`model.ts` 的 `extendableSubscriptions`）：可选生效中、过期不满 30 天（`RENEWAL_WINDOW_DAYS`，按周期末推算）且有到期时间的订阅；永久的一次性不给加时长、改到期。救回（已过期，`isRescue`）要二次确认「已过期 N 天，延长后旧链接恢复可用」。
- 订阅与设备页签（`tabs.tsx` 的 `SubscriptionsTab`）：每份订阅一行（当前订阅排第一）：备注名优先 + 版本、类型与到期、流量与设备（在线台数 / 生效上限）、状态、「操作」。用 kit `RowList` 装进带框盒子而不是 ui `Table`——`Table` 的横向滚动容器会裁掉行内的弹出菜单。每行「操作」菜单（ui `Menu`）的项与灰着的原因来自 `detail.ts` 的 `subActions`：第一项「调整」（2026-11-11，`AdjustDialog.tsx`、纯函数 `adjust.ts`、样式 `Adjust.module.css`，`POST v1/subscriptions/{id}/adjust`：一屏改套餐〔候选同换套餐〕、流量〔订阅套餐是每期覆盖：跟随套餐 / 填具体值 / 不限；一次性是总量：填具体值 / 不限〕、已用、到期〔`datetime-local`，只对生效中、非永久的，`periodEditable`〕、限速、设备数、这位用户的后台备注；不填原因、不弹认证。`adjustDiff` 按解析后的值比，只把改了的项放进请求体，本地校验不过的标在字段下；没改动时「预览改动」灰着，预览页列「项目 / 改前 / 改后」再「确认提交」，后端字段错误回到编辑页标在对应项；成功 Toast「已调整…：各项」。已过期满 30 天灰着。工单里的用户抽屉复用同一个 `SubscriptionsTab`，所以抽屉里也有这一项）、加时长、改到期、加流量、重置流量、改流量上限、终止订阅（2026-11-08，`dialogs.tsx` 的 `TerminateDialog`，`POST v1/subscriptions/{id}/terminate`：一个红按钮确认、不填原因（11-10 起，body `{}`），立即到期、关续费窗口、吊销链接，订阅行与账本保留、不退款；已过期满 30 天灰着，已终止的后端回 409；用户账号不动，账号注销是另一回事）、改设备上限、换套餐（候选是 `detail.ts` 的 `changePlanCandidates`——已发布、同类型、同流量重置方式、不是现在这个，来自 `usePlanOptions`（`planOptionsSchema` 因此带 `kind` / `traffic_reset`）；已过期满 30 天灰着；后端口径见 module-subscription「后台换套餐」）、续费这一份（一次性写「给这份开单」，跳 `#/billing/orders?new=<用户 id>&sub=<订阅 id>`，要同步 `billing/OrdersTab.tsx`）、复制订阅地址（`RevealDialog`，永远可点，菜单里用分隔线与前面的编辑类项隔开）、换发订阅链接；改设备上限之后是改每期流量（一次性套餐灰着写「一次性套餐用「改流量上限」」，没有流量配额灰着）与改限速；共十四项（「调整」打头，`detail.test.ts` 守顺序）。**换套餐、改到期、改每期流量、改限速、改设备上限是「调整」的快捷方式**（4.7，用户 2026-11-12 定「先收 5 个」）：菜单名与灰着的条件不变，点了打开「调整」（`adjust.ts` 的 `ADJUST_SHORTCUTS` 映射到表单键，`tabs.tsx` 把它作 `focus` 传给 `AdjustDialog`），初始焦点落在那一项（`data-autofocus`，ui `Select` 因此收这个属性），那一项底色标出（`Adjust.module.css` 的 `.focus`），提交走同一个 `adjust`；原来的五个单项弹窗与后端五条单项接口已删，输入口径只剩 `overrides.ts` 的 `parseTrafficGiB` / `parseSpeedKbps`。加时长、加流量、重置流量、改流量上限照旧是单独的弹窗与接口。已注销用户没有操作列。设计稿的逐 IP 在线设备表后端没有，不做。注册试用发的那一份（`is_trial`，P13，用户 10-21 定；后端由 subscription 的 `AdminSubs` 按 `subscription_trials` 整页一次批量查）在标题的版本后标「试用」（ui `Tag` outline，与订单的「人工」同样式；后台 kit 没有 Chip），列表套餐列同样标，手机并进用户格写「套餐名（试用）」。
- 加流量（`GrantTrafficDialog.tsx`，`POST v1/subscriptions/{id}/traffic-pack`，路径沿用旧名，reauth + 幂等）：只对还在用的这一份；送的量订阅套餐加到本周期上限、周期结束作废，一次性加到总量上；按 GB 整数填、提交字节（上限 10240 GB）；回执 `bonus_bytes` 是这一份本期送的量合计。没有流量包、没有「未分配」余量。
- 重置流量（`SubEditDialogs.tsx` 的 `ResetTrafficDialog`，`POST v1/subscriptions/{id}/traffic-reset`，幂等）：只重置点的这一份，一个确认、不填原因（11-10 起，body `{}`）。

- 写操作：改邮箱（body `{email}`）、改邀请人（按邮箱精确找人，留空清除，body `{referrer_id}`）、加时长（`{days}`）、加流量（`{bytes}`）、改上限（`{metric, period, limit_bytes}`）、换链接与终止（`{}`）11-10 起都不带原因（后端选填，审计照写）；弹窗正文加一句「这次操作会写进审计」。原因必填只剩调整余额（`BalanceForm`，≥5 字、用户能看到，`model.ts` 的 `REASON_MIN`）；批量封禁与批量生成的原因选填（≤500 字，`optionalReasonProblem`）。「改上限」只对生效中的那一份（`SubEditDialogs.tsx`、`subEdit.ts`，上限按 GiB 填、提交字节、留空为不限，最多 10 TiB）；到期在「调整」里改（`periodEditable`，校验仍用 `subEdit.ts` 的 `periodEndProblem`）。

> 从 `screens-admin-users-detail.md` 拆出，按路径单独加载，文字未改。
