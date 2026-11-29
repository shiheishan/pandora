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
- 后台模块 `reseller`「分销」（经营组，`admin/screens/reseller/`）：申请审核 `/reseller/applications?status=pending|approved|rejected|all`（缺省待审，页头计数是待审数）、分销商 `/reseller/resellers?status=`（暂停 / 恢复不弹确认（2026-11-29 第 3 批：暂停 Toast 带「撤销」= 改回正常，`Resellers.tsx` 的 `useToggleReseller`），备注弹窗；邮箱链到用户详情，加余额走那里的「调整余额」）、分销设置 `/reseller/settings`（开关、统一折扣按 % 编辑存万分比、每日上限，动钱所以整份点保存；`logic.ts` 的 `settingsBody` 校验文案同 Go）。假后端 `dev/mock/admin/reseller.ts`（守卫 `tests/mock-admin-reseller.test.ts`），审计动作与资源类型 `reseller_application` 进了 `security/logic.ts`。
- 订阅下发页的订阅域名：组带 `is_reseller`，作用范围下拉多「分销专用（新建）」（`domainGroups.ts` 的 `NEW_RESELLER_SCOPE`），分销组显示「分销订阅专用」；整份保存原样带回标记（漏了会把分销组清成普通组）。系统设置「域名分工」卡有分销组时不在那里直接改订阅域名（`simpleSubscription`）。假后端与 Go 同校验（不能是缺省组、不能分给用户组、最多一个）。
- 门户页 `#/reseller`「分销中心」（`portal/screens/reseller/`，宽列）：不是分销商时是申请页（审核中 / 驳回原因 / 申请表）；是分销商时是总览主卡（余额、各状态份数、开一批 / 按链接续费 / 充值）+ 品牌名行 + 列表（按备注搜，也可粘贴整条链接或裸令牌，按令牌哈希只认当前有效链接，与备注是「或」（2026-11-14，分销商要拿客户的链接查是哪一份）；状态分段、勾选后续费所选 / 导出所选、每行复制链接 / 续费 / 换链接 / 销毁）。导出在前端做：「导出链接」一行一条的 txt（发卡网批量添加卡密，独角数卡 / 异次元的格式未在真站核对），「导出表格」CSV（`core/download` 的 `toCsv`）。按链接续费从粘贴文字或上传的 txt / csv 里自动找链接（`model.ts` 的 `extractLinks`）。开一批的备注三种：不写 / 前缀 + 序号 / 一行一个（可从文件第一列读），每份最多 16 字。
- 导航入口：`portal/reseller-entry.ts` 的 `useResellerMe`（`GET v1/me/reseller`，外框与页面共用查询键，不放 `queries.ts`：那是登录前的主包）；后台开放了或本人已是分销商才显示（`showResellerEntry`），classic 与左侧栏外框经 `pages.ts` 的 `visibleGroup` 过滤，手机「我的」与七七云「更多」里多一行。门户界面文字照禁用词表（不写「订阅」「剩余价值」等）。假后端 `dev/mock/portal/reseller.ts`（审核在后台进程，门户这边用 `POST /v1/__mock/reseller {status, enabled?, balance?}` 模拟；守卫 `tests/mock-portal-reseller.test.ts`）。

## 待审申请角标（2026-11-20，用户发现有人申请分销但分销页签没数字）
- `GET /v1/dashboard/tasks` 多一项 `reseller_applications {kind,count}`（report 经 `Resellers` 端口调 `PendingApplicationCount`，与申请列表的待审总数同口径）；前端侧栏「分销」与「申请审核」页签显示这个数（`admin/tasks.ts`）。仪表盘「要处理」卡没加。守卫：report 的 `TestTasksMapping`、`TestShapeTasks`，前端 `admin.test.ts` 的 navBadges / tabBadges。
- 装配：`wire.go` 里分销 service 要在 report 之前建。

## 站点信息不外露的守卫（2026-11-13）
- `subscription/service/reseller_leak_pg_test.go`：站点名、官网域名、零售订阅域名、备注设成已知值，分销订阅在在用 / 已到期、9 种客户端 UA 下拉取，配置名、正文、续费页都不能出现它们，托管配置里的订阅地址只能是分销专用域名。改拉取、渲染、配置名、订阅地址选择的代码后这条要跑。
- 用户 11-13 定：分销订阅也用独立 DoH 域名（`subscription.doh_base_url` 与备用前缀），不特殊处理。分销商自己用链接试会激活它（页面已提示，见下文）。

## 专属折扣（2026-11-13，用户「默认的是八折，我可以给他们手动改到 7 这样」，迁移 00150）
- `resellers.discount_bp`（可空，0–9000，CHECK `resellers_discount_bp_check`）：空 = 跟统一折扣 `reseller.discount_bp`；生效值只有 `service/center.go` 的 `discountOf(分销商, 设置)` 一处算，开通、续费交给 order 的 `DiscountBP` 与门户 `GET /me/reseller` 的 `discount_bp` 都用它（订单审计记的是生效值）。只影响之后的开、续，已付的单不动，销毁退款按当时实付。
- 后台 `PATCH /resellers/:id` 的 `discount_bp` 三态（`handler.go` 的 `updateResellerRequest.discountUpdate`，`json.RawMessage`）：不传不改、`null` 改回统一、整数设专属；越界 422 `fields.discount_bp`「折扣要在 0 到 90% 之间」，不是整数 422；同值不写不审计，改了写 `reseller.discount_changed`（before / after，null 是跟统一）。`GET /resellers` 每行多 `discount_bp`（可空）。
- 前端：分销商列表多「折扣」列（`memberDiscountText`：「打 7 折（专属）」/「打 8 折（统一）」，统一值读分销设置）与「折扣」弹窗（`ownDiscountBody`：按 % 填、留空改回统一，动钱点保存）；手机上折扣并进第一格。门户只读生效值，假后端是另一个进程，门户 mock 仍按统一折扣。
- 守卫：`service/discount_pg_test.go`（专属优先、别人不受影响、改统一折扣不影响专属、同值无审计、越界 422、改回统一、门户会话 403）、`handler/handler_test.go`（三态解码）、前端 `logic.test.ts`、`tests/mock-admin-reseller.test.ts`。

## 申请限流与自测提示（2026-11-13，用户「3 补一下」「5 在页面做好提示就好」）
- `POST /me/reseller/apply` 按账号每小时 5 次（`handler.go` 的 `applyPerHour`，规则名 `reseller_apply`，`ratelimit.PerWindow`，超了 429 `rate_limited`）；handler 经 `New(svc, lim)` 拿 serve 的限流器，nil 不挂（单测）。守卫 `handler/handler_test.go` 的 `TestApplyRateLimit`（11-13 变异验证过）。
- 分销商自己用 App 添加或更新链接也算第一次使用（拉取侧分不出是谁），只在页面提示：分销中心总览主卡下一条警示色提示（`Center.tsx`，`.selfTest`），开完一批的结果弹层里同样一句（`Sheets.tsx`）。代码不改激活口径。
