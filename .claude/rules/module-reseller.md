---
paths:
  - "panel/internal/module/reseller/**"
  - "panel/frontend/src/admin/screens/reseller/**"
  - "panel/frontend/src/portal/screens/reseller/**"
---

# 分销模块（分销中心，批 9，2026-11-13）

- 属主表：`reseller_applications`（申请；每人同时至多一条待审，部分唯一索引）、`resellers`（分销商：active / suspended、品牌名、后台备注）。迁移 00147（同时把这两张表加进 `purge_user_data`）。订阅、订单与退款、余额、设置都归各自模块，这里经端口调（`service.Deps`）。
- 设置在 settings 的 `reseller.*` 组（`settings/service/reseller.go`，`GET/POST v1/settings/reseller`，整份写，每次现查）：`enabled` 缺省关、`discount_bp` 缺省 0（0–9000）、`daily_limit` 缺省 200（1–2000）。
- 门户（都要登录）：`GET /me/reseller`（总览：开没开放、最近一条申请、分销商状态、品牌名、折扣、每日上限、余额、各状态份数）、`POST /me/reseller/apply`、`POST /me/reseller/brand`、`GET /me/reseller/subscriptions`（`q`、`state`、分页，最多 500）、`POST /me/reseller/open`、`/renew`、`/subscriptions/:id/destroy`、`/subscriptions/:id/rotate`（后四个挂幂等；开、续、销毁在 service 自己的事务里调 order 并完成幂等认领 `withReply`，提交了就录下了响应）。
- 后台：`GET /reseller/applications`（带待审总数）、`POST /reseller/applications/:id/approve|reject`（驳回原因选填 ≤200 字）、`GET /resellers`、`PATCH /resellers/:id`（status、note）。不分权限、不要重认证。
- 口径：总开关关着不收申请、不开不续；写入口只给 active 的分销商，暂停的只能看（已卖出的订阅照常能用）；开通前 `subs.ResellerReady`（没配分销专用域名组不许开）；每日上限按站点时区今天零点起数；批量续费可按勾选或按链接（认不出的整批 422、只露链接末尾 8 位）。联系方式是个人数据，审计只记有这件事。
- 守卫：`service/service_pg_test.go`（申请、审核、驳回再申请、暂停后只读、开通参数、没配域名不许开、认不出的链接整批拒绝）。

## 前端（2026-11-13）
- 后台模块 `reseller`「分销」（经营组，`admin/screens/reseller/`）：申请审核 `/reseller/applications?status=pending|approved|rejected|all`（缺省待审，页头计数是待审数）、分销商 `/reseller/resellers?status=`（暂停 / 恢复要确认，备注弹窗；邮箱链到用户详情，加余额走那里的「调整余额」）、分销设置 `/reseller/settings`（开关、统一折扣按 % 编辑存万分比、每日上限，动钱所以整份点保存；`logic.ts` 的 `settingsBody` 校验文案同 Go）。假后端 `dev/mock/admin/reseller.ts`（守卫 `tests/mock-admin-reseller.test.ts`），审计动作与资源类型 `reseller_application` 进了 `security/logic.ts`。
- 订阅下发页的订阅域名：组带 `is_reseller`，作用范围下拉多「分销专用（新建）」（`domainGroups.ts` 的 `NEW_RESELLER_SCOPE`），分销组显示「分销订阅专用」；整份保存原样带回标记（漏了会把分销组清成普通组）。系统设置「域名分工」卡有分销组时不在那里直接改订阅域名（`simpleSubscription`）。假后端与 Go 同校验（不能是缺省组、不能分给用户组、最多一个）。
- 门户页 `#/reseller`「分销中心」（`portal/screens/reseller/`，宽列）：不是分销商时是申请页（审核中 / 驳回原因 / 申请表）；是分销商时是总览主卡（余额、各状态份数、开一批 / 按链接续费 / 充值）+ 品牌名行 + 列表（按备注搜、状态分段、勾选后续费所选 / 导出所选、每行复制链接 / 续费 / 换链接 / 销毁）。导出在前端做：「导出链接」一行一条的 txt（发卡网批量添加卡密，独角数卡 / 异次元的格式未在真站核对），「导出表格」CSV（`core/download` 的 `toCsv`）。按链接续费从粘贴文字或上传的 txt / csv 里自动找链接（`model.ts` 的 `extractLinks`）。开一批的备注三种：不写 / 前缀 + 序号 / 一行一个（可从文件第一列读），每份最多 16 字。
- 导航入口：`portal/reseller-entry.ts` 的 `useResellerMe`（`GET v1/me/reseller`，外框与页面共用查询键，不放 `queries.ts`：那是登录前的主包）；后台开放了或本人已是分销商才显示（`showResellerEntry`），classic 与左侧栏外框经 `pages.ts` 的 `visibleGroup` 过滤，手机「我的」与七七云「更多」里多一行。门户界面文字照禁用词表（不写「订阅」「剩余价值」等）。假后端 `dev/mock/portal/reseller.ts`（审核在后台进程，门户这边用 `POST /v1/__mock/reseller {status, enabled?, balance?}` 模拟；守卫 `tests/mock-portal-reseller.test.ts`）。

## 站点信息不外露的守卫（2026-11-13）
- `subscription/service/reseller_leak_pg_test.go`：站点名、官网域名、零售订阅域名、备注设成已知值，分销订阅在在用 / 已到期、9 种客户端 UA 下拉取，配置名、正文、续费页都不能出现它们，托管配置里的订阅地址只能是分销专用域名。改拉取、渲染、配置名、订阅地址选择的代码后这条要跑。
- 用户 11-13 定：分销订阅也用独立 DoH 域名（`subscription.doh_base_url` 与备用前缀），不特殊处理。已知：分销商自己用链接试会激活它。
