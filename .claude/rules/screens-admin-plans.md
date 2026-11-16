---
paths:
  - "panel/frontend/src/admin/screens/plans/**"
---

# 后台 · 套餐
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 套餐列表：行内开关与菜单、价格列瘦身、状态筛选、行末编辑、手机布局 → `screens-admin-plans-list.md`（`plans/PlanList*`、`listActions*`）
> - 套餐详情与新建：样稿还原、发布流程、用户端预览、用量与流量重置、加油包、价格页签、服务器分组、说明排版 → `screens-admin-plans-detail.md`（`plans/PlanDetail*`、`EditModals*`、`CreateModal*`、`BoostModal*`、`PlanPreview*`、`previewModel*`）

- 独立节点商品（2026-11-06）：具体套餐详情 `/plans/<id>/nodes` 管理所属商品，复用 `nodes/ProductsTab.tsx` 的价格与销售表单；新建带 `plan_id`，只选节点列表已打开 `allow_standalone_sale` 且本套餐未配置的节点。商品自身 `row_version` 管编辑冲突；套餐归属创建后不可改。节点模块不再有商品页签，旧 `/nodes/products` 返回套餐列表。遗留 `plan_id=null` 商品本次不迁移、不停卖。

- 两类套餐的口径见 `redesign-2026-10-16.md`「套餐」。一次性套餐没有「价格」页签，价格与有效天数在概览的「价格与有效期」组里改；销售设置里一次性套餐没有「允许续费」，请求体 `allow_renewal` 恒 false。归档后整个详情只读（不给编辑、发布、开关），文案写明老用户不能续费。
- 后端按块写（`PUT v1/plans/:id/{basic,sales,reset,prices,pools,usage}`、`POST .../versions/:vid/publish`、`POST .../archive`），都带套餐的 `expected_row_version` 与幂等键，成功都回 `{plan: PlanDetail}`：写后先用 `api.ts` 的 `useApplyPlan` 把响应写回详情缓存（下一次写拿到新 row_version），再按前缀失效。详情里的写统一走 `EditModals.tsx` 的 `usePlanWrite`。
- 新建是一步 `POST v1/plans`：订阅只带填了的档（`prices`），一次性只带 `unit_amount` + `validity_days`，另一类型的键不出现；`publish: true` 时发布失败（没有可服务节点、没有在售价）整单不建。422 的 `prices.<i>` 指的是**发出去的第 i 档**，经 `createFieldKey` 映射回表单的 `tier.<周期>`。套餐代码由后端按名称生成，前端 `autoCode` 只做预览，规则与 Go `catalog/service/code.go` 逐条相同，改一边要改另一边（假后端 `dev/mock/admin/plans-store.ts` 也有一份）。

- 写失败走 `failure.ts` 的 `useCatalogFailure`：只有 422 的 `fields` 给表单（没有表单可标的写把 fields 的话 Toast 出来）；409 的 `fields` 是乐观锁现值，Toast 信封原文，并重拉数据。不要直接用通用 `useFailure`。
- 文案、换算、校验、请求体都在 `model.ts`（配 `model.test.ts`），组件只摆放。金额只有人民币；界面的 GB 是 GiB（与后端一致），限速按 Mbps 填、发 kbps（×1000）。
- 别的模块在用：`api.ts` 的 `usePlans`（订单页人工开单）、`planOptionsKey`（用户、内容）、`model.ts` 的 `periodLabel(interval: string, count)`（订单页）、`schemas.ts` 的 `PlanRow` / `PriceRow`（订单页）。改这些先看引用方。

- 权限组（2026-11-03，用户：「套餐默认勾选所有节点，外面没必要展示节点，展示权限组；测试数据不要留」，对照 Xboard 的权限组）：界面与后端文案里「节点池」一律叫**权限组**，套餐里的「线路」也叫权限组（库表、接口键 `pool_ids`、代码名 `pool` 不变；用户组 `user_groups` 仍叫「用户组」，别和权限组混）。（权限组默认全选的做法 2026-11-05 取消，改成必选一个，见上一条「服务器分组」）；套餐列表的权限组列绑着全部时写「全部权限组」，否则写名字（`lineLabel`）；新建弹窗与详情里权限组行不再写「N 个节点」（节点数只在节点与服务器页看），但「选的权限组里没有可下发节点」的警告照旧。
