---
paths:
  - "panel/frontend/dev/mock/admin/users*"
  - "panel/frontend/dev/mock/admin/billing*"
  - "panel/frontend/tests/mock-admin-users*"
  - "panel/frontend/tests/mock-admin-legacy-orders*"
  - "panel/frontend/tests/mock-admin-bulk-ban*"
---

# 假后端：用户、批量运营、旧站订单

- 用户列表的 `filter`（`admin/users-filter.ts`）：解析、校验、422 的 `fields` 键与中文文案照 Go 的 `users_filter.go` / `admin_filter.go`；格式类错误（未知键、类型不对、非法 uuid / 时间）一次标全，取值与矛盾类错误随后（Go 的 handler 先、service 后）。第 3 阶段的订阅与金额条件（`plan_id` `expire_from` `expire_to` `trial` `balance_min` `balance_max`，由 `matchesSubMoney` 判）和排序（`sort` `dir`，`parseUserSort` / `sortUsers`，没有值的排最后、同值按注册时间新的在前）同样照 Go 的 `admin_filter.go` / `admin_sort.go` 写，守卫 `tests/mock-admin-users-sort.test.ts`；假后端没有 20000 人上限（种子只有几十人）。列表行多 `referrer` / `invitee_count` / `admin_note`（种子里第 1、6 位各有下线，第 10、20、30 位带备注）。守卫 `tests/mock-admin-users-filter.test.ts`。不选状态、`q` 又不是 uuid 时列表不含已注销（照 Go `ListUsers`，11-12；假后端只排除 deleted，pending 这类 Go 没有的状态照旧列出），守卫 `tests/mock-admin-users-deleted.test.ts`（单独文件，它会注销一个种子用户）。
- 迁入的旧站订单（`admin/billing.ts` 的 `GET /v1/legacy-orders`）：三条种子挂在用户表第 1 位（`userStore[0]`）名下（详情页「历史订单」页签演示用），带 Go 恒回的 `discount_amount` / `handling_amount` / `balance_amount`；收 `q`、`user_id`（不是 uuid 回 422 `fields.user_id`，同 Go）、`limit` / `offset`。守卫 `tests/mock-admin-legacy-orders.test.ts`。
- 批量运营的假后端（`admin/users-ops.ts`）与用户列表共用同一份匹配：`bulkFilterOf(store, raw)` 用 `parseUsersFilter` 解析、`matchesUserFilter`（`users.ts`，经 `opsRoutes` 的 `matches` 传入）判人；批量独有规则照 Go 的 `bulkQuery`：状态只收 active / suspended / banned（给 deleted 422，文案含「批量运营」）、不给状态默认就是这三态（所以 mock 里非 Go 状态 pending 的用户也圈不到）、封禁至少一个条件。已知差异：校验错误的先后顺序与 Go 略有不同（users-ops.ts 的 `hasCondition` 处有注释）。守卫 `tests/mock-admin-users.test.ts`、`tests/mock-admin-bulk-ban.test.ts`（含「预览人数 = 同 filter 的列表总数」）。
- 假后端的流量与累计付款条件（`users-filter.ts` 的 `matchesTrafficPaid`，键与 Go 一致）：流量看用户当前订阅（`current(u)`）的 `traffic_used` / `traffic_limit`，没订阅不满足，不限量不满足比例条件；累计付款 = 订单表里已付、已履约订单的 `paid_amount` 之和（`users.ts` 的 `paidOf`，与详情 `stats.paid_total` 同口径，没订单是 0）；排序键 `traffic`（没订阅排最后）、`paid`（没订单按 0）。种子里没有不限量的订阅，「不限量不满足」只由 Go 的真库用例守。守卫 `tests/mock-admin-users-sort.test.ts`、`tests/mock-admin-bulk-ban.test.ts`。
- 用户详情「邀请与佣金」的两个接口在 `admin/users-referral.ts`（`GET /v1/users/:id/invitees`、`/commission`）：下线名单取用户表里 referrer 指向他的人；佣金由这些人的已付订单现算（第 1 级、10%、冻结 7 天，早于 7 天的算已解冻，来源邮箱打码），有可提现的人配一笔已打款提现（可提现与已提现对得上）。守卫 `tests/mock-admin-users-referral.test.ts`。

> 从 `frontend-mock.md` 拆出，按路径单独加载，文字未改。
