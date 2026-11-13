---
paths:
  - "panel/internal/module/reseller/**"
---

# 分销模块（分销中心，批 9，2026-11-13）

- 属主表：`reseller_applications`（申请；每人同时至多一条待审，部分唯一索引）、`resellers`（分销商：active / suspended、品牌名、后台备注）。迁移 00147（同时把这两张表加进 `purge_user_data`）。订阅、订单与退款、余额、设置都归各自模块，这里经端口调（`service.Deps`）。
- 设置在 settings 的 `reseller.*` 组（`settings/service/reseller.go`，`GET/POST v1/settings/reseller`，整份写，每次现查）：`enabled` 缺省关、`discount_bp` 缺省 0（0–9000）、`daily_limit` 缺省 200（1–2000）。
- 门户（都要登录）：`GET /me/reseller`（总览：开没开放、最近一条申请、分销商状态、品牌名、折扣、每日上限、余额、各状态份数）、`POST /me/reseller/apply`、`POST /me/reseller/brand`、`GET /me/reseller/subscriptions`（`q`、`state`、分页，最多 500）、`POST /me/reseller/open`、`/renew`、`/subscriptions/:id/destroy`、`/subscriptions/:id/rotate`（后四个挂幂等；开、续、销毁在 service 自己的事务里调 order 并完成幂等认领 `withReply`，提交了就录下了响应）。
- 后台：`GET /reseller/applications`（带待审总数）、`POST /reseller/applications/:id/approve|reject`（驳回原因选填 ≤200 字）、`GET /resellers`、`PATCH /resellers/:id`（status、note）。不分权限、不要重认证。
- 口径：总开关关着不收申请、不开不续；写入口只给 active 的分销商，暂停的只能看（已卖出的订阅照常能用）；开通前 `subs.ResellerReady`（没配分销专用域名组不许开）；每日上限按站点时区今天零点起数；批量续费可按勾选或按链接（认不出的整批 422、只露链接末尾 8 位）。联系方式是个人数据，审计只记有这件事。
- 守卫：`service/service_pg_test.go`（申请、审核、驳回再申请、暂停后只读、开通参数、没配域名不许开、认不出的链接整批拒绝）。
