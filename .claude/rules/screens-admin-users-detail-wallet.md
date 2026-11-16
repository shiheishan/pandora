---
paths:
  - "panel/frontend/src/admin/screens/users/BalanceEntries*"
  - "panel/frontend/src/admin/screens/users/ledger*"
  - "panel/frontend/src/admin/screens/users/PurgeDialog*"
  - "panel/frontend/src/admin/screens/users/purge*"
  - "panel/frontend/src/admin/screens/users/UserEditDialogs*"
---

# 后台 · 用户详情：余额、彻底删除与两步验证

- 调整余额（`dialogs.tsx` 的 `BalanceForm`，在「订单与余额」页签里展开）：「增加 / 扣减」单选 + 正金额（`balanceCents`），提交前确认框，原因必填，标签「原因（用户能看到）」（原样显示在用户钱包「人工调整」流水里，用户 10-21 定不拆字段）；请求体只有 `{ amount, reason }`（只有人民币）。
- 余额流水（`BalanceEntries.tsx`，用户 10-21 定做、只读，推翻 10-16「不做」）：「订单与余额」页签里余额区（含 `BalanceForm`）与订单区之间，`GET v1/users/{id}/balance-entries`（ledger，只要登录，不要 reauth；每页 `BALANCE_ENTRIES_PAGE` = 20，表尾 `Pager`），与用户端钱包是同一个科目的同一批分录。列：时间、类型、金额（正负，入账绿色）、变动后余额、原因 / 订单（有 `order_id` 链到 `#/billing/orders/<id>`，订单号取 `recent_orders` 里的，找不到写「查看订单」；memo 经 `ledger.ts` 的 `balanceEntryNote`：订单取消退回（`balance_release`）的 memo 是取消原因码，经订单页 `cancelReasonLabel` 翻成中文，认不出的英文码一律不显示；其余类型的原因原话照写（管理员调余额写的 refund1 之类英文也照写，与用户端钱包一致）；放单独文件是因为 billing/model 依赖 users/model）。组件按用户 id 作 key，换用户时回到第一页。顺序与变动后余额的口径见 module-order「后台余额流水」（按分录 id，与用户端钱包同序）。类型中文名 `model.ts` 的 `balanceKindLabel` 与用户端 `portal/screens/wallet/model.ts` 的 `LEDGER` 逐条一致（守卫 `model.test.ts`「余额流水叫法」），改一边同步另一边。调余额成功后 `useInvalidateUsers` 连流水一起刷新；订单变动跟 `orders.changed`。
- 彻底删除（2026-11-08，`PurgeDialog.tsx`、`purge.ts`，行菜单与详情「更多操作」的红字项，`rowActions.ts` 的 `purge`，已注销账号也可点）：弹窗先读 `GET v1/users/:id/purge-preview` 列「将物理删除 / 将保留」条数，有拦截原因时不能提交；11-10 起不填原因、不抄邮箱，预览到了且没有拦截就能点红按钮（`canDelete`），提交 `POST v1/users/:id/purge`（body `{}`）。同邮箱再次注册的新号，详情顶部有 Callout「该邮箱曾于 … 被彻底删除」（`purged_before`）。审计动作 `user.purged` / `user.reregistered` 在 `security/logic.ts` 的 `ACTION_NAMES`。

- 替用户关闭两步验证（2026-11-13 批 7，用户定：手机和恢复码都丢了由后台管理员关）：右栏「两步验证」开着时才有「关闭」，弹 `UserEditDialogs.tsx` 的 `TwoFactorResetDialog`（ActionModal danger，写明关后只要密码、原来的验证器和恢复码都失效、本人可再开，只在确认是本人时关；不填原因，body `{}`），发 `POST v1/users/{id}/two-factor/reset`，成功 Toast「已关闭 X 的两步验证」并刷新详情；详情 schema 多 `two_factor`（必填布尔）。管理员自己丢了走本机命令 `pandora admin reset-2fa`。

> 从 `screens-admin-users-detail.md` 拆出，按路径单独加载，文字未改。
